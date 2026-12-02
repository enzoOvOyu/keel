package fabric_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/cmdb"
	"keel/services/api/internal/fabric"
	fl "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff"
	k "keel/services/api/internal/kickoffclient"
	"keel/services/api/internal/project"
)

func TestFabricSpareSupplement(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("isolated PostgreSQL required")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	tenant, user, projectID := uuid.New(), uuid.New(), uuid.New()
	source, batch, chunk := uuid.New(), uuid.New(), uuid.New()
	token := iam.Random()
	exec(`INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1,'Fabric spare QA',$2)`, tenant, tenant.String())
	exec(`INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1,$2,'Fabric spare QA','')`, user, user.String())
	exec(`INSERT INTO iam.membership(tenant_id,user_id) VALUES($1,$2)`, tenant, user)
	exec(`INSERT INTO project.project(project_id,tenant_id,code,name,owner_user_id) VALUES($1,$2,'spare-qa','Fabric spare QA',$3)`, projectID, tenant, user)
	exec(`INSERT INTO project.member(member_id,project_id,user_id,invited_by) VALUES(gen_random_uuid(),$1,$2,$2)`, projectID, user)
	exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id,project_id)
SELECT gen_random_uuid(),$1,role_id,$2,$3 FROM iam.role WHERE protected AND name IN ('DL','NE')`, user, tenant, projectID)
	exec(`INSERT INTO iam.session(session_id,user_id,token_hash,csrf_token,tenant_id,expires_at) VALUES(gen_random_uuid(),$1,$2,'test',$3,now()+interval '1 hour')`, user, iam.Digest(token), tenant)
	exec(`INSERT INTO kickoff.project_mode(project_id,mode,selected_by) VALUES($1,'source_import',$2)`, projectID, user)
	exec(`INSERT INTO kickoff.source_document(source_document_id,tenant_id,project_id,created_by,filename,mime_type,size_bytes,checksum,object_key) VALUES($1::uuid,$2,$3,$4,'spare.csv','text/csv',1,'fixture',$1::text)`, source, tenant, projectID, user)
	exec(`INSERT INTO kickoff.import_job(import_id,tenant_id,project_id,created_by,display_name,mode,state,versions) VALUES($1,$2,$3,$4,'spare supplement','initial','completed','{}')`, batch, tenant, projectID, user)
	exec(`INSERT INTO kickoff.chunk_run(chunk_id,import_id,source_document_id,stage,state,normalization_revision,row_start,row_count) VALUES($1,$2,$3,'normalize','succeeded','test',0,4)`, chunk, batch, source)

	identity := &iam.Service{Pool: pool}
	projects := &project.Service{IAM: identity}
	facts := &cmdb.Service{IAM: identity, Projects: projects}
	ingest := &kickoff.Service{IAM: identity, Projects: projects, CMDB: facts}
	facts.FabricRelease = ingest.VerifyFabricRelease
	engineering := &engineeringFixture{pool: pool, requests: map[uuid.UUID]fl.ScriptBatchSubmit{}}
	module := &fabric.Service{IAM: identity, Projects: projects, CMDB: facts, Releases: ingest, Receipts: ingest, Engineering: engineering}
	var profileRevision uuid.UUID
	ingest.NetworkProfiles = func(ctx context.Context, actor iam.Principal, project uuid.UUID, dep *uuid.UUID, revision uuid.UUID) ([]k.KickoffRoceSetting, error) {
		profileRevision = revision
		return module.KickoffNetworkProfiles(ctx, actor, project, dep, revision)
	}
	identity.RegisterExtra = func(m *http.ServeMux) { facts.Register(m); ingest.Register(m); module.Register(m) }
	mux := http.NewServeMux()
	identity.Register(mux)
	call := func(method, path string, body any, status int, key, match string) map[string]any {
		t.Helper()
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "http://keel.test/api/v1"+path, bytes.NewReader(raw))
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: token})
		r.Header.Set("X-Project-ID", projectID.String())
		r.Header.Set("X-CSRF-Token", "test")
		if key == "" {
			key = uuid.NewString()
		}
		r.Header.Set("Idempotency-Key", key)
		r.Header.Set("If-Match", match)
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
	asset := func(name, kind, role string) string {
		t.Helper()
		now := time.Now().UTC()
		body := map[string]any{"display_name": name, "asset_type": kind, "fact_state": "planned", "provenance": []any{map[string]any{
			"source_system": "manual", "source_revision_id": "spare-qa", "evidence_ref": "qa/spares",
			"observed_at": now, "received_at": now, "authority_policy_revision": "14ec8826-7a61-5f34-8d75-d6847ed5d260",
		}}}
		row := call("POST", "/cmdb/assets", body, 201, "", "")["data"].(map[string]any)
		id := row["ci_id"].(string)
		if role != "" {
			exec(`UPDATE cmdb.asset SET attributes=jsonb_build_object('device_role',$2::text) WHERE ci_id=$1`, id, role)
		}
		call("POST", "/cmdb/ci/"+id+"/project-assignments", map[string]any{"project_id": projectID, "valid_from": now}, 201, "", "")
		return id
	}
	port := func(id, name, purpose string) string {
		t.Helper()
		path := "/cmdb/assets/" + id
		revision := func() string {
			return fmt.Sprint(call("GET", path, nil, 200, "", "")["data"].(map[string]any)["revision"])
		}
		info := map[string]any{"name": name, "port_kind": "ethernet", "supported_speed_bps": []int64{1000000000}, "fact_state": "planned", "valid_from": time.Now().UTC(), "evidence_ref": "qa/spares"}
		termination := call("POST", path+"/ports", info, 201, "", revision())["data"].(map[string]any)["ci_id"].(string)
		if purpose != "" {
			call("POST", path+"/interfaces", map[string]any{
				"interface_kind": "ethernet", "network_purpose": purpose, "port_id": termination,
				"name": name, "fact_state": "planned", "valid_from": time.Now().UTC(), "evidence_ref": "qa/spares",
			}, 201, "", revision())
		}
		return termination
	}
	link := func(a, b string) {
		t.Helper()
		call("POST", "/cmdb/connections", map[string]any{"connection_type": "physical", "a_termination_point_ci_id": a, "z_termination_point_ci_id": b, "fact_state": "planned", "valid_from": time.Now().UTC(), "source_ref": "qa/spares"}, 201, "", "")
	}
	active := asset("Active Leaf", "switch", "leaf")
	spare := asset("Provisionally unused Leaf", "switch", "leaf")
	oob := asset("OOB access", "switch", "oob-switch")
	host := asset("Compute host", "server", "")
	link(port(active, "swp1", ""), port(host, "eth1", ""))
	link(port(spare, "eth0", "oob"), port(oob, "swp1", ""))
	link(port(host, "bmc1", ""), port(oob, "swp2", ""))
	exec(`INSERT INTO kickoff.candidate(candidate_id,import_id,source_document_id,chunk_id,review_state,issue_type,content,result_ci_id,committed_at)
VALUES(gen_random_uuid(),$1,$2,$3,'accepted','test','{"entity_type":"device"}',$4,now())`, batch, source, chunk, spare)

	query := "?project_id=" + projectID.String()
	scenario := "/kickoff/scenarios/fabric"
	gaps := call("POST", scenario+"/gaps"+query, map[string]any{"import_id": batch}, 200, "", "")
	previous := gaps["cmdb_revision_id"].(string)
	candidates := gaps["spare_candidates"].([]any)
	if len(candidates) != 1 || candidates[0].(map[string]any)["asset_id"] != spare || candidates[0].(map[string]any)["management_connections"] != float64(1) {
		t.Fatalf("unexpected spare candidates: %v", candidates)
	}
	publish := func(revision string, previousWorkspace int) string {
		draft := call("GET", scenario+query, nil, 200, "", "")
		check := call("POST", scenario+"/validate"+query, map[string]any{"expected_revision": draft["revision"], "cmdb_revision_id": revision}, 200, "", "")
		release := call("POST", scenario+"/releases"+query, map[string]any{
			"expected_revision": draft["revision"], "cmdb_revision_id": revision,
			"scenario_revision_id": check["scenario_revision_id"], "readiness_id": check["readiness_id"],
			"acknowledged_warning_ids": []any{}, "reason": "spare handoff test",
		}, 201, "", "")["release_id"].(string)
		call("PUT", "/fabric/workspace", map[string]any{"cmdb_revision_id": revision, "kickoff_release_id": release, "expected_revision": previousWorkspace}, 200, "", "")
		return release
	}
	originalRelease := publish(previous, 0)
	principal := iam.Principal{UserID: user, TenantID: &tenant, ProjectID: &projectID}
	for _, id := range []string{active, oob} {
		_, err := facts.ApplyNetworkDiscovery(ctx, principal, "spare-qa-discovery:"+id, cmdb.NetworkDiscovery{
			AssetID: uuid.MustParse(id), ExecutionID: uuid.New(), ObservedAt: time.Now().UTC(),
			CollectorVersion: "fixture", Manufacturer: "NVIDIA", Serial: id, NOSVersion: "5.16.0",
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	profile := call("POST", "/fabric/configuration/profiles", map[string]any{
		"name": "Spare QA baseline", "domain": "baseline", "adapter": "cumulus-nvue-5.16.v1", "nos_version_prefix": "5.16",
		"model_revision_ids": []string{}, "roles": []string{}, "target": map[string]any{"baseline": map[string]any{"hostname": "fixture-applied"}},
		"change_note": "Fixture baseline", "expected_revision": 0,
	}, 200, "", "")
	profileID := profile["profile_id"].(string)
	call("POST", "/fabric/configuration/profiles/"+profileID+"/publish", map[string]any{"expected_revision": 1}, 200, "", "")
	targets := []map[string]any{}
	for _, id := range []string{active, spare, oob} {
		targets = append(targets, map[string]any{"asset_id": id, "host": id + ".invalid", "port": 22, "username": "fixture"})
	}
	change := call("POST", "/fabric/configuration/changesets", map[string]any{
		"profile_id": profileID, "profile_revision": 1, "workspace_revision": 1, "plan_revision": 0,
		"ssh_private_key_secret": "QA_REFERENCE_ONLY", "targets": targets,
	}, 200, "", "")
	changeID := change["changeset_id"].(string)
	changePath := "/fabric/configuration/changesets/" + changeID
	// 已采集 NOS 的设备会失去备件资格。仅补齐历史工件中备件目标的就绪数据，保留真实的备件确认前置条件。
	exec(`UPDATE fabric.configuration_target SET status='ready',message=NULL,eligible=true,expected_serial=$2::uuid::text WHERE changeset_id=$1 AND asset_id=$2`, changeID, spare)
	saved := call("PUT", changePath+"/commands", map[string]any{"expected_revision": 0, "use_generated": true}, 200, "", "")
	if len(saved["target_asset_ids"].([]any)) != len(targets) {
		t.Fatalf("commands must be saved for all three targets: %v", saved)
	}
	launch := func(ids []string, status int, code string) map[string]any {
		t.Helper()
		body := map[string]any{"expected_state": "preview", "command_revision": saved["revision"], "command_digest": saved["digest"]}
		if ids != nil {
			body["target_asset_ids"] = ids
		}
		out := call("POST", changePath+"/launch", body, status, "", "")
		if code != "" && out["code"] != code {
			t.Fatalf("launch with %v: expected code %s, got %v", ids, code, out)
		}
		return out
	}
	assertDispatchCount := func(want int) {
		t.Helper()
		var count int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM fabric.engineering_dispatch WHERE changeset_id=$1`, changeID).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != want {
			t.Fatalf("expected %d queued dispatches, got %d", want, count)
		}
	}
	confirmation := map[string]any{"import_id": batch, "cmdb_revision_id": previous, "asset_ids": []string{active}}
	call("POST", scenario+"/spares"+query, confirmation, 422, "", "")
	confirmation["asset_ids"] = []string{spare}
	next := call("POST", scenario+"/spares"+query, confirmation, 200, "choose-spare", "")
	revision := next["cmdb_revision_id"].(string)
	replay := call("POST", scenario+"/spares"+query, confirmation, 200, "choose-spare", "")
	if revision == previous || replay["cmdb_revision_id"] != revision || next["confirmed_spare_count"] != float64(1) {
		t.Fatalf("invalid spare revision or replay: %v", next)
	}
	stored := call("POST", "/kickoff/scenario-input"+query, map[string]any{"import_id": batch}, 200, "", "")
	if stored["cmdb_revision_id"] != previous || stored["fabric_gap_report"].(map[string]any)["cmdb_revision_id"] != revision {
		t.Fatal("original commit or supplemental version changed unexpectedly")
	}
	list := call("GET", "/cmdb/assets"+query+"&assignment_role=spare", nil, 200, "", "")["items"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["ci_id"] != spare || list[0].(map[string]any)["lifecycle_state"] != "planned" {
		t.Fatalf("unexpected spare inventory: %v", list)
	}
	launch([]string{active, spare, oob}, 409, "FABRIC_EXECUTION_TARGETS_CHANGED")
	if preview := call("GET", changePath, nil, 200, "", ""); preview["state"] != "preview" {
		t.Fatalf("rejected launch must leave the changeset in preview: %v", preview)
	}
	assertDispatchCount(0)
	receipt := launch([]string{active, oob}, 200, "")
	submitted := receipt["submitted_asset_ids"].([]any)
	if receipt["state"] != "submitted" || len(submitted) != 2 || !slices.Contains(submitted, any(active)) || !slices.Contains(submitted, any(oob)) {
		t.Fatalf("expected a receipt for the two non-spare targets: %v", receipt)
	}
	if replay := launch([]string{oob, active}, 200, ""); !reflect.DeepEqual(replay, receipt) {
		t.Fatalf("reordered retry changed the receipt: %v", replay)
	}
	launch([]string{active}, 409, "CONFIGURATION_SUBMISSION_MISMATCH")
	launch(nil, 409, "CONFIGURATION_SUBMISSION_MISMATCH")
	assertDispatchCount(1)

	currentRelease := publish(revision, 1)
	for _, selected := range []string{previous, revision} {
		profileRevision = uuid.Nil
		params := call("GET", "/kickoff/implementation-parameters"+query+"&cmdb_revision_id="+selected, nil, 200, "", "")
		if params["cmdb_revision_id"] != previous || profileRevision.String() != revision {
			t.Fatalf("selected %s: host input %v, Fabric profile input %v", selected, params["cmdb_revision_id"], profileRevision)
		}
	}
	devices := call("GET", "/fabric/devices", nil, 200, "", "")["items"].([]any)
	if len(devices) != 2 {
		t.Fatalf("expected the active Leaf and OOB access, found %d", len(devices))
	}
	connections := func(revision, release string) int {
		path := "/cmdb/projects/" + projectID.String() + "/fabric-input?section=connections&cmdb_revision_id=" + revision + "&kickoff_release_id=" + release
		return len(call("GET", path, nil, 200, "", "")["items"].([]any))
	}
	if connections(previous, originalRelease) != 3 || connections(revision, currentRelease) != 2 {
		t.Fatal("spare's management link must be excluded from the new input and preserved in the original")
	}
}
