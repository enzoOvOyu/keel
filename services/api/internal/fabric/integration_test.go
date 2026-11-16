package fabric_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/cmdb"
	"keel/services/api/internal/fabric"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff"
	"keel/services/api/internal/platform/aigateway"
	"keel/services/api/internal/project"
)

type advice struct {
	called  bool
	request aigateway.Request
}

func (g *advice) GenerateStructured(_ context.Context, r aigateway.Request) (aigateway.Response, error) {
	g.called = true
	g.request = r
	return aigateway.Response{JSON: json.RawMessage(`{"summary":"Review compute and management separation","recommendations":[],"missing_information":[]}`), ProviderID: uuid.New(), ModelID: uuid.New()}, nil
}
func TestNetworkInputWorkspaceAndAdvice(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("isolated PostgreSQL required")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := pool.Exec(ctx, q, args...); e != nil {
			t.Fatal(e)
		}
	}
	tenant, user, p, other := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	token := iam.Random()
	exec(`INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1,'Fabric QA',$2)`, tenant, tenant.String())
	exec(`INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1,$2,'Fabric QA','')`, user, user.String())
	exec(`INSERT INTO iam.membership(tenant_id,user_id) VALUES($1,$2)`, tenant, user)
	for _, id := range []uuid.UUID{p, other} {
		exec(`INSERT INTO project.project(project_id,tenant_id,code,name,owner_user_id) VALUES($1,$2,$3,'Fabric integration fixture',$4)`, id, tenant, "fabric-"+id.String()[:8], user)
		exec(`INSERT INTO project.member(member_id,project_id,user_id,invited_by) VALUES($1,$2,$3,$3)`, uuid.New(), id, user)
		exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id,project_id) SELECT $1,$2,role_id,$3,$4 FROM iam.role WHERE protected AND name='DL'`, uuid.New(), user, tenant, id)
	}
	exec(`INSERT INTO iam.session(session_id,user_id,token_hash,csrf_token,tenant_id,expires_at) VALUES($1,$2,$3,'test',$4,now()+interval '1 hour')`, uuid.New(), user, iam.Digest(token), tenant)
	identity := &iam.Service{Pool: pool}
	projects := &project.Service{IAM: identity}
	facts := &cmdb.Service{IAM: identity, Projects: projects}
	ingest := &kickoff.Service{IAM: identity, Projects: projects, CMDB: facts}
	gateway := &advice{}
	facts.TopologyRelease = ingest.VerifyTopologyRelease
	facts.FabricRelease = ingest.VerifyFabricRelease
	module := &fabric.Service{IAM: identity, Projects: projects, CMDB: facts, Releases: ingest, Receipts: ingest, Gateway: gateway}
	identity.RegisterExtra = func(m *http.ServeMux) { facts.Register(m); ingest.Register(m); module.Register(m) }
	mux := http.NewServeMux()
	identity.Register(mux)
	requestProject := p
	match := ""
	call := func(method, path string, body any, status int, key string) map[string]any {
		t.Helper()
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "http://keel.test/api/v1"+path, bytes.NewReader(b))
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: token})
		r.Header.Set("X-CSRF-Token", "test")
		r.Header.Set("X-Project-ID", requestProject.String())
		if match != "" {
			r.Header.Set("If-Match", match)
		}
		if key == "" {
			key = uuid.NewString()
		}
		r.Header.Set("Idempotency-Key", key)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: %d expected %d: %s", method, path, w.Code, status, w.Body.String())
		}
		var out map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	call("GET", "/fabric/workspace", nil, 404, "")
	// Use the CMDB owner command, not direct asset inserts.
	ids := []any{}
	for _, name := range []string{"fixture-leaf-a", "fixture-leaf-b", "fixture-server"} {
		kind := "switch"
		if name == "fixture-server" {
			kind = "server"
		}
		body := map[string]any{"display_name": name, "asset_type": kind, "fact_state": "planned", "provenance": []any{map[string]any{"source_system": "manual", "source_revision_id": "fabric-qa-v1", "evidence_ref": "qa/fabric/bootstrap", "observed_at": time.Now().UTC(), "received_at": time.Now().UTC(), "authority_policy_revision": "14ec8826-7a61-5f34-8d75-d6847ed5d260"}}}
		a := call("POST", "/cmdb/assets", body, 201, "")
		id := a["data"].(map[string]any)["ci_id"]
		ids = append(ids, id)
		call("POST", "/cmdb/assets/project-assignments/bulk", map[string]any{"project_id": p, "deployment_id": nil, "valid_from": time.Now().UTC(), "reason": "Fabric fixture", "items": []any{map[string]any{"asset_id": id, "revision": a["data"].(map[string]any)["revision"]}}}, 200, "")
	}

	portIDs := []any{}
	for index := 0; index < 2; index++ {
		owner := ids[index].(string)
		root := call("GET", "/cmdb/assets/"+owner, nil, 200, "")
		match = fmt.Sprint(root["data"].(map[string]any)["revision"])
		endpoint := call("POST", "/cmdb/assets/"+owner+"/ports", map[string]any{"name": "qa-eth1", "port_kind": "ethernet", "supported_speed_bps": []int64{100000000000}, "fact_state": "planned", "valid_from": time.Now().UTC(), "evidence_ref": "qa/fabric/explicit-port-fixture"}, 201, "")
		match = ""
		portIDs = append(portIDs, endpoint["data"].(map[string]any)["ci_id"])
	}
	connection := call("POST", "/cmdb/connections", map[string]any{"connection_type": "physical", "a_termination_point_ci_id": portIDs[0], "z_termination_point_ci_id": portIDs[1], "fact_state": "planned", "valid_from": time.Now().UTC(), "source_ref": "qa/fabric/explicit-connection-fixture"}, 201, "")["data"].(map[string]any)["connection_id"]
	revision := call("POST", "/cmdb/revisions", map[string]any{"project_id": p, "valid_at": time.Now().UTC(), "source_revision_ids": []string{"fabric-qa-v1"}}, 201, "")["data"].(map[string]any)["cmdb_revision"].(map[string]any)["revision_id"].(string)
	path := "/kickoff/scenarios/fabric?project_id=" + p.String()
	draft := call("GET", path, nil, 200, "")
	check := call("POST", "/kickoff/scenarios/fabric/validate?project_id="+p.String(), map[string]any{"expected_revision": draft["revision"], "cmdb_revision_id": revision}, 200, "validate")
	pub := map[string]any{"expected_revision": draft["revision"], "readiness_id": check["readiness_id"], "scenario_revision_id": check["scenario_revision_id"], "cmdb_revision_id": revision, "ip_plan_revision_id": nil, "acknowledged_warning_ids": []any{}, "reason": "Fabric integration"}
	release := call("POST", "/kickoff/scenarios/fabric/releases?project_id="+p.String(), pub, 201, "publish")
	repeat := call("POST", "/kickoff/scenarios/fabric/releases?project_id="+p.String(), pub, 201, "publish")
	if repeat["release_id"] != release["release_id"] {
		t.Fatal("release replay duplicated")
	}
	rid := release["release_id"].(string)
	call("GET", "/kickoff/releases/"+rid, nil, 200, "")
	input := map[string]any{"kickoff_release_id": rid, "cmdb_revision_id": revision, "ip_plan_revision_id": nil, "expected_revision": 0}
	workspace := call("PUT", "/fabric/workspace", input, 200, "")
	replay := call("PUT", "/fabric/workspace", input, 200, "")
	if workspace["workspace_id"] != replay["workspace_id"] {
		t.Fatal("workspace duplicated")
	}
	endpoint := "/cmdb/projects/" + p.String() + "/fabric-input?kickoff_release_id=" + rid + "&cmdb_revision_id=" + revision + "&section=devices&limit=2"
	page := call("GET", endpoint, nil, 200, "")
	if page["total"] != float64(3) || page["has_more"] != true {
		t.Fatal("membership/count incomplete", page)
	}
	cursor := page["next_cursor"].(string)
	next := call("GET", endpoint+"&cursor="+cursor, nil, 200, "")
	if len(next["items"].([]any)) != 1 {
		t.Fatal("paging lost members", next)
	}
	call("GET", strings.Replace(endpoint, "section=devices", "section=ports", 1)+"&cursor="+cursor, nil, 409, "")
	requestProject = other
	call("GET", endpoint, nil, 403, "")
	requestProject = p
	plane := uuid.New()
	intent := map[string]any{"workspace_revision": workspace["revision"], "expected_revision": 0, "planes": []any{map[string]any{"plane_id": plane, "name": "Compute", "purpose": "compute", "technology": "ethernet"}}, "devices": []any{map[string]any{"asset_id": ids[0], "plane_id": plane, "role": "leaf", "tier": nil}}, "change_note": "Initial network intent"}
	call("PUT", "/fabric/plan", intent, 200, "")
	call("PUT", "/fabric/plan", intent, 409, "")
	for _, section := range []string{"ports", "interfaces", "connections", "model_revisions"} {
		sectionPage := call("GET", strings.Replace(endpoint, "section=devices", "section="+section, 1), nil, 200, "")
		if section == "ports" && len(sectionPage["items"].([]any)) != 2 {
			t.Fatal("captured ports omitted", sectionPage)
		}
		if section == "connections" {
			members := sectionPage["items"].([]any)
			if len(members) != 1 || members[0].(map[string]any)["connection_id"] != connection {
				t.Fatal("precise connection members lost", sectionPage)
			}
		}
	}
	call("POST", "/fabric/assistant", map[string]any{"mode": "planning", "prompt": "Review network design", "asset_ids": []any{ids[0]}, "execution_id": nil}, 200, "")
	if !gateway.called || gateway.request.Task != "fabric.planning" || gateway.request.ImportID != uuid.Nil {
		t.Fatal("AI used wrong routing or fake import")
	}
	// No discovery was executed. Nothing may promote asset lifecycle or create observed facts.
	var observed int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.fact_observation WHERE tenant_id=$1`, tenant).Scan(&observed); err != nil || observed != 0 {
		t.Fatal("advice wrote engineering facts", observed, err)
	}
}
