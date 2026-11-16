package fabric_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/cmdb"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/fabric"
	"keel/services/api/internal/flows"
	fl "keel/services/api/internal/flowsclient"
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

// Only execution transport is substituted here; HTTP, authorization, original
// CI/period/observation persistence and progress reads use real PostgreSQL.
type collectedJobs struct {
	pool          *pgxpool.Pool
	user, project uuid.UUID
	at            time.Time
}

func (j *collectedJobs) TaskBinding(ctx context.Context, p iam.Principal, key string, parameters map[string]any) (fl.AutoJobDefinition, fl.FlowBinding, error) {
	return fl.AutoJobDefinition{Domain: "fabric", InputSchemaVersion: "fabric.collection.input.v1", TargetTypes: []string{"switch", "router"}}, fl.FlowBinding{FlowId: "fixture_readonly", FlowRevision: 1, BindingRevision: 1}, nil
}
func (j *collectedJobs) LaunchAutoJob(ctx context.Context, p iam.Principal, key string, in fl.AutoJobLaunch) (fl.KeelExecution, error) {
	id := uuid.New()
	_, err := j.pool.Exec(ctx, `INSERT INTO flows.execution(keel_execution_id,project_id,initiated_by,task_key,namespace,flow_id,flow_revision,binding_revision,idempotency_key,request_hash,request,status)VALUES($1,$2,$3,$4,'fixture','fixture_readonly',1,1,$5,'fixture',$6,'success')`, id, j.project, j.user, in.TaskKey, key, in)
	if err != nil {
		return fl.KeelExecution{}, err
	}
	devices := []any{}
	for _, asset := range in.TargetAssets {
		devices = append(devices, map[string]any{"asset_id": asset, "status": "success", "observed_at": j.at, "hostname": "collected-name", "manufacturer": nil, "model": nil, "serial_number": nil, "nos_name": "Cumulus Linux", "nos_version": "5.16.0", "interfaces": []any{map[string]any{"name": "qa-eth1", "kind": "ethernet", "physical_port": true, "mac_address": "02:00:00:00:00:01", "oper_state": "up", "oper_speed_bps": 100000000000, "supported_speed_bps": []int64{100000000000}}, map[string]any{"name": "lo", "kind": "loopback", "physical_port": false, "mac_address": nil, "oper_state": "unknown", "oper_speed_bps": nil, "supported_speed_bps": []int64{}}}, "neighbors": []any{}, "warnings": []string{}, "error": nil})
	}
	outputs := map[string]any{"schema_version": "fabric.collection.output.v1", "targets": devices}
	valid := true
	_, err = j.pool.Exec(ctx, `UPDATE flows.execution SET outputs=$2,result_valid=true WHERE keel_execution_id=$1`, id, outputs)
	return fl.KeelExecution{KeelExecutionId: id, Status: "success", NativeState: "SUCCESS", ResultValid: &valid, Outputs: &outputs}, err
}
func (j *collectedJobs) ReadExecution(ctx context.Context, p iam.Principal, id uuid.UUID) (out fl.KeelExecution, err error) {
	var raw []byte
	err = j.pool.QueryRow(ctx, `SELECT to_jsonb(e) FROM flows.execution e WHERE keel_execution_id=$1 AND project_id=$2`, id, j.project).Scan(&raw)
	if err == nil {
		err = json.Unmarshal(raw, &out)
	}
	return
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
	exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id,project_id) SELECT $1,$2,role_id,$3,$4 FROM iam.role WHERE protected AND name='NE'`, uuid.New(), user, tenant, p)
	flowService := &flows.Service{IAM: identity, Projects: projects}
	if e := flowService.Bootstrap(ctx); e != nil {
		t.Fatal(e)
	}
	module := &fabric.Service{Files: scriptFiles{}, IAM: identity, Projects: projects, CMDB: facts, Releases: ingest, Receipts: ingest, Gateway: gateway}
	facts.FabricDelivery = module.DeliveryProgress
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
	t.Run("discovery_original_CI_progress_and_history", func(t *testing.T) {
		original := call("GET", "/cmdb/assets/"+ids[0].(string), nil, 200, "")["data"].(map[string]any)
		module.Jobs = &collectedJobs{pool: pool, user: user, project: p, at: time.Now().UTC().Add(-time.Second)}
		target := ids[0].(string)
		parameters := map[string]any{"ssh_private_key_secret": "existing-secret-name", "targets": []any{map[string]any{"asset_id": target, "host": "192.0.2.10", "port": 22, "username": "cumulus"}}}
		task := call("POST", "/fabric/tasks", map[string]any{"task_key": "fabric.switch_collect.v1", "input_schema_version": "fabric.collection.input.v1", "workspace_revision": workspace["revision"], "plan_revision": 1, "target_assets": []any{target}, "parameters": parameters, "batch_size": 20}, 200, "preview-discovery")
		taskID := task["task_id"].(string)
		asset := uuid.MustParse(target)
		principal := iam.Principal{UserID: user, TenantID: &tenant, ProjectID: &p}
		progress := call("GET", "/cmdb/projects/"+p.String()+"/delivery-progress?asset_ids="+target, nil, 200, "")
		if progress["network_implementing"] != float64(0) {
			t.Fatal("preview changed progress", progress)
		}
		call("POST", "/fabric/tasks/"+taskID+"/launch", map[string]any{"expected_state": "preview"}, 200, "")
		if e := module.ReconcileTask(ctx, principal, uuid.MustParse(taskID)); e != nil {
			t.Fatal(e)
		}
		done := call("GET", "/fabric/tasks/"+taskID, nil, 200, "")
		if done["state"] != "reconciled" {
			t.Fatal("not reconciled", done)
		}
		after := call("GET", "/cmdb/assets/"+target, nil, 200, "")["data"].(map[string]any)
		if after["ci_id"] != target || after["lifecycle_state"] != original["lifecycle_state"] || after["fact_state"] != original["fact_state"] {
			t.Fatal("discovery changed original identity/lifecycle/planning", after)
		}
		if after["delivery_progress"].(map[string]any)["state"] != "network_implementing" {
			t.Fatal("progress not visible", after)
		}
		overview := call("GET", "/cmdb/assets/"+target+"/overview", nil, 200, "")
		if overview["asset"].(map[string]any)["delivery_progress"].(map[string]any)["state"] != "network_implementing" {
			t.Fatal("360 differs")
		}
		var count int
		if e := pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.network_port_period WHERE ci_id=$1 AND fact_state IN('planned','observed') AND recorded_to IS NULL`, portIDs[0]).Scan(&count); e != nil || count != 2 {
			t.Fatal("planned/observed stable endpoint mismatch", count, e)
		}
		for _, layer := range []string{"", "planned", "observed"} {
			suffix := ""
			if layer != "" {
				suffix = "?fact_state=" + layer
			}
			page := call("GET", "/cmdb/assets/"+target+"/ports"+suffix, nil, 200, "")
			items := page["items"].([]any)
			if len(items) != 1 || items[0].(map[string]any)["ci_id"] != portIDs[0] {
				t.Fatal("stable endpoint listing duplicated/lost identity", layer, page)
			}
		}
		if e := pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.fact_observation WHERE ci_id=$1 AND status='accepted' AND field_path='network.interface_state'`, asset).Scan(&count); e != nil || count != 2 {
			t.Fatal("multiple interfaces lost", count, e)
		}
		if e := module.ReconcileTask(ctx, principal, uuid.MustParse(taskID)); e != nil {
			t.Fatal(e)
		}
		summary := call("GET", "/cmdb/projects/"+p.String()+"/delivery-progress?asset_ids="+target, nil, 200, "")
		if summary["network_implementing"] != float64(1) || summary["network_complete"] != float64(0) {
			t.Fatal("Flow success incorrectly completed device", summary)
		}
		var snapshots int
		if e := pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.revision_member WHERE revision_id=$1 AND section='ports'`, revision).Scan(&snapshots); e != nil || snapshots != 2 {
			t.Fatal("old snapshot changed", snapshots, e)
		}
		// Subsequent observed values retain temporal history instead of rewriting planned facts.
		second := cmdb.NetworkDiscovery{AssetID: asset, ExecutionID: uuid.New(), ObservedAt: time.Now().UTC().Add(-500 * time.Millisecond), CollectorVersion: "cumulus-readonly.v1", NOSVersion: "5.16.1", Endpoints: []cmdb.NetworkDiscoveredEndpoint{{Interface: cm.CmdbInterfaceRecord{Name: "qa-eth1", InterfaceKind: "ethernet", NetworkPurpose: "unknown"}, OperState: "down"}}}
		if _, e := facts.ApplyNetworkDiscovery(ctx, principal, "second-observation", second); e != nil {
			t.Fatal(e)
		}
		if _, e := facts.ApplyNetworkDiscovery(ctx, principal, "second-observation", second); e != nil {
			t.Fatal("replay", e)
		}
		var mac *string
		if e := pool.QueryRow(ctx, `SELECT mac_address::text FROM cmdb.network_interface_period WHERE tenant_id=$1 AND owner_asset_id=$2 AND name='qa-eth1' AND fact_state='observed' AND recorded_to IS NULL AND valid_to IS NULL`, tenant, asset).Scan(&mac); e != nil || mac == nil || *mac != "02:00:00:00:00:01" {
			t.Fatal("missing collection cleared confirmed MAC", mac, e)
		}
		if e := pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.network_software_period WHERE asset_id=$1 AND recorded_to IS NULL`, asset).Scan(&count); e != nil || count != 2 {
			t.Fatal("software valid history lost", count, e)
		}
	})

	checkZTP(t, mux, call, ids[1].(string), workspace)
}

type scriptFiles struct{}

func (scriptFiles) ReadNamespaceFile(_ context.Context, _ iam.Principal, ref string) (fl.WorkbenchNamespaceFile, []byte, error) {
	script := []byte("#!/bin/sh\n# CUMULUS-AUTOPROVISIONING\nexit 0\n")
	sha := fmt.Sprintf("%x", sha256.Sum256(script))
	rev := 1
	return fl.WorkbenchNamespaceFile{Path: "ztp/test.sh", Revision: &rev, Sha256: &sha, FileRef: &ref}, script, nil
}
func checkZTP(t *testing.T, mux *http.ServeMux, call func(string, string, any, int, string) map[string]any, asset string, workspace map[string]any) {
	t.Helper()
	t.Setenv("KEEL_SECRET_MASTER_KEY", "isolated-fabric-ztp-integration-key")
	profile := call("POST", "/fabric/ztp/profiles", map[string]any{"name": "Cumulus bootstrap", "file_ref": "fixture-fixed-file", "change_note": "Explicit integration script", "expected_revision": 0}, 200, "")
	input := map[string]any{"profile_id": profile["profile_id"], "profile_revision": 1, "workspace_revision": workspace["revision"], "bootstrap_base_url": "https://device-facing.example", "targets": []any{map[string]any{"asset_id": asset, "management_mac": "02:00:00:00:10:01", "expected_serial": "ZTP-TEST-01"}}}
	batch := call("POST", "/fabric/ztp/batches", input, 200, "ztp-batch")
	replay := call("POST", "/fabric/ztp/batches", input, 200, "ztp-batch")
	if replay["batch_id"] != batch["batch_id"] {
		t.Fatal("ZTP replay duplicated")
	}
	id := batch["batch_id"].(string)
	target := batch["targets"].([]any)[0].(map[string]any)
	download := target["bootstrap_url"].(string)
	if batch["dhcp_published"] != false {
		t.Fatal("Generated manifest falsely marked DHCP published")
	}
	call("POST", "/fabric/ztp/batches/"+id+"/dhcp-publication", map[string]any{"provider": "external", "evidence_note": "DHCP fixture published"}, 200, "")
	u, e := url.Parse(download)
	if e != nil {
		t.Fatal(e)
	}
	get := func(mac string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "http://internal.test"+u.Path, nil)
		r.Header.Set("CUMULUS-MGMT-MAC", mac)
		r.Header.Set("CUMULUS-SERIAL", "ZTP-TEST-01")
		r.Header.Set("CUMULUS-MANUFACTURER", "NVIDIA")
		r.Header.Set("CUMULUS-VERSION", "5.16.0")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	if w := get("02:00:00:00:10:02"); w.Code != 403 {
		t.Fatalf("wrong device authorized: %d", w.Code)
	}
	w := get("02:00:00:00:10:01")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "https://device-facing.example/api/v1/fabric/bootstrap/") {
		t.Fatalf("fixed bootstrap: %d %s", w.Code, w.Body.String())
	}
	at := time.Now().UTC().Add(-time.Second)
	callback := map[string]any{"serial_number": "ZTP-TEST-01", "management_mac": "02:00:00:00:10:01", "nos_version": "5.16.0", "exit_code": 0, "observed_at": at}
	post := func(body any, want int) {
		b, _ := json.Marshal(body)
		r := httptest.NewRequest("POST", "http://device.test"+u.Path+"/callback", bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("callback %d expected %d: %s", w.Code, want, w.Body.String())
		}
	}
	post(callback, 200)
	post(callback, 200)
	detail := call("GET", "/fabric/ztp/batches/"+id, nil, 200, "")
	state := detail["targets"].([]any)[0].(map[string]any)["status"]
	if state != "reconciled" {
		t.Fatalf("ZTP facts not reconciled: %v", detail)
	}
	callback["exit_code"] = 1
	post(callback, 409)
	root := call("GET", "/cmdb/assets/"+asset, nil, 200, "")["data"].(map[string]any)
	if root["fact_state"] != "planned" {
		t.Fatal("ZTP overwrote Planning asset")
	}
}
