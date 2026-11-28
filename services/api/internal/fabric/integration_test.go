package fabric_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xuri/excelize/v2"
	"golang.org/x/crypto/ssh"
	"keel/services/api/internal/cmdb"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/fabric"
	"keel/services/api/internal/flows"
	fl "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/platform/aigateway"
	"keel/services/api/internal/platform/database"
	"keel/services/api/internal/platform/secretstore"
	"keel/services/api/internal/project"
)

type workbookScanner struct{}

func (workbookScanner) Scan(_ context.Context, _ io.Reader) error { return nil }

type advice struct {
	called  bool
	badPlan bool
	request aigateway.Request
}

func (g *advice) GenerateStructured(_ context.Context, r aigateway.Request) (aigateway.Response, error) {
	g.called = true
	g.request = r
	if r.SkillVersion == "fabric-preparation.v1" {
		return aigateway.Response{JSON: json.RawMessage(`{"summary":"已核查当前工程输入","advice":[]}`), ProviderID: uuid.New(), ModelID: uuid.New()}, nil
	}
	if r.SkillVersion == "fabric-network-plan.v1" {
		if g.badPlan {
			return aigateway.Response{JSON: json.RawMessage(`{"summary":"invalid reference","decisions":[{"decision_key":"outside-scope","profile_id":null,"profile_revision":null,"recommendation":"wrong","knowledge_chunk_ids":[]}]}`)}, nil
		}
		return aigateway.Response{JSON: json.RawMessage(`{"summary":"Use compatible confirmed profiles","decisions":[]}`), ProviderID: uuid.New(), ModelID: uuid.New()}, nil
	}
	return aigateway.Response{JSON: json.RawMessage(`{"summary":"Review compute and management separation","recommendations":[],"missing_information":[]}`), ProviderID: uuid.New(), ModelID: uuid.New()}, nil
}

// Only execution transport is substituted here; HTTP, authorization, original
// CI/period/observation persistence and progress reads use real PostgreSQL.
type collectedJobs struct {
	pool          *pgxpool.Pool
	user, project uuid.UUID
	at            time.Time
	validator     func(context.Context, iam.Principal, string, uuid.UUID, string, fl.AutoJobLaunch) error
}

func (j *collectedJobs) TaskBinding(ctx context.Context, p iam.Principal, key string, parameters map[string]any) (fl.AutoJobDefinition, fl.FlowBinding, error) {
	if key == "fabric.switch_configure.v1" || key == "fabric.switch_commands.v1" {
		return fl.AutoJobDefinition{Domain: "fabric", InputSchemaVersion: "fabric.configuration.input.v1", TargetTypes: []string{"switch", "router"}}, fl.FlowBinding{FlowId: "fixture_configure", FlowRevision: 1, BindingRevision: 1}, nil
	}
	return fl.AutoJobDefinition{Domain: "fabric", InputSchemaVersion: "fabric.collection.input.v1", TargetTypes: []string{"switch", "router"}}, fl.FlowBinding{FlowId: "fixture_readonly", FlowRevision: 1, BindingRevision: 1}, nil
}
func (j *collectedJobs) LaunchAutoJob(ctx context.Context, p iam.Principal, key string, in fl.AutoJobLaunch) (fl.KeelExecution, error) {
	if in.TaskKey == "fabric.switch_configure.v1" || in.TaskKey == "fabric.switch_commands.v1" {
		return j.launchConfiguration(ctx, p, key, in)
	}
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
	return fl.KeelExecution{KeelExecutionId: id, TaskKey: in.TaskKey, Status: "success", NativeState: "SUCCESS", ResultValid: &valid, Outputs: &outputs}, err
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
	engineering := &engineeringFixture{pool: pool, requests: map[uuid.UUID]fl.ScriptBatchSubmit{}}
	liveHost := os.Getenv("KEEL_FABRIC_ENGINEERING_QA_HOST")
	livePeer := os.Getenv("KEEL_FABRIC_ENGINEERING_QA_PEER")
	if liveHost != "" {
		var profiles []map[string]any
		if err := json.Unmarshal([]byte(os.Getenv("KEEL_FLOWS_SCRIPT_SSH_PROFILES")), &profiles); err != nil || len(profiles) != 1 {
			t.Fatal("live engineering test needs one fixture execution profile", err)
		}
		profiles[0]["project_ids"] = []string{p.String()}
		profiles[0]["credential_ref"] = "QA_REFERENCE_ONLY"
		raw, _ := json.Marshal(profiles)
		t.Setenv("KEEL_FLOWS_SCRIPT_SSH_PROFILES", string(raw))
		engineering.live = &flows.Service{IAM: identity, Projects: projects, ValidateTargets: facts.ValidateExecutionTargets,
			Adapter: &flows.Adapter{BaseURL: os.Getenv("KESTRA_URL"), Username: os.Getenv("KESTRA_ADMIN_USERNAME"), Password: os.Getenv("KESTRA_ADMIN_PASSWORD")}}
	}
	module := &fabric.Service{Scanner: workbookScanner{}, Files: scriptFiles{}, IAM: identity, Projects: projects, CMDB: facts, Releases: ingest, Receipts: ingest, Gateway: gateway, Engineering: engineering}
	worker := &jobs.Worker{Pool: pool, Concurrency: 1, Lease: 30 * time.Second, Handlers: map[string]jobs.Handler{"fabric": module.HandleBackgroundTask}}
	module.Worker = worker
	facts.FabricDelivery = module.DeliveryProgress
	facts.FabricTopologyDelivery = module.ReadTopologyDelivery
	identity.RegisterExtra = func(m *http.ServeMux) {
		facts.Register(m)
		ingest.Register(m)
		module.Register(m)
		if engineering.live != nil {
			engineering.live.Register(m)
		}
	}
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

	t.Run("preparation-reuses-fixed-input-and-excel", func(t *testing.T) {
		devices := call("GET", "/fabric/devices?limit=50", nil, 200, "")
		if devices["total"] != float64(2) || len(devices["preparation"].([]any)) != 2 {
			t.Fatal("preparation should consume network devices only", devices)
		}
		call("GET", "/fabric/devices?asset_ids="+ids[2].(string), nil, 200, "")
		page := call("GET", "/fabric/devices?name_order=asc&limit=1", nil, 200, "")
		second := call("GET", "/fabric/devices?name_order=asc&limit=1&cursor="+page["next_cursor"].(string), nil, 200, "")
		firstName := page["items"].([]any)[0].(map[string]any)["display_name"].(string)
		secondName := second["items"].([]any)[0].(map[string]any)["display_name"].(string)
		if strings.ToLower(firstName) >= strings.ToLower(secondName) {
			t.Fatal("pinned name ordering did not survive paging", firstName, secondName)
		}
		call("GET", "/fabric/devices?name_order=desc&limit=1&cursor="+page["next_cursor"].(string), nil, 409, "")
		call("GET", "/fabric/devices/"+ids[2].(string)+"/history", nil, 404, "")
		review := call("POST", "/fabric/assistant", map[string]any{"mode": "preparation", "asset_ids": []any{}, "execution_id": nil, "expected_workspace_revision": workspace["revision"]}, 200, "")
		if review["preparation_review"].(map[string]any)["device_count"] != float64(2) || gateway.request.SkillVersion != "fabric-preparation.v1" {
			t.Fatal("automatic project scope/skill missing", review)
		}
		var context map[string]any
		json.Unmarshal(gateway.request.Context, &context)
		if context["cmdb_revision_id"] != revision || context["kickoff_release_id"] != rid {
			t.Fatal("AI lost exact accepted version")
		}
		call("POST", "/fabric/assistant", map[string]any{"mode": "preparation", "asset_ids": []any{}, "execution_id": nil, "expected_workspace_revision": 999}, 409, "")
		request := func(method, path string, body io.Reader, contentType string) *httptest.ResponseRecorder {
			r := httptest.NewRequest(method, "http://keel.test/api/v1"+path, body)
			r.AddCookie(&http.Cookie{Name: "keel_session", Value: token})
			r.Header.Set("X-CSRF-Token", "test")
			r.Header.Set("X-Project-ID", p.String())
			r.Header.Set("Content-Type", contentType)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			return w
		}
		beforeAsset := call("GET", "/cmdb/assets/"+ids[0].(string), nil, 200, "")
		exported := request("GET", "/fabric/devices/preparation/export", nil, "")
		if exported.Code != 200 {
			t.Fatal(exported.Code, exported.Body.String())
		}
		book, e := excelize.OpenReader(bytes.NewReader(exported.Body.Bytes()))
		if e != nil {
			t.Fatal(e)
		}
		defer book.Close()
		target, _ := book.GetCellValue("实施设备", "A2")
		if target == "" {
			t.Fatal("stable CI absent")
		}
		book.SetCellValue("实施设备", "G2", "192.0.2.91")
		book.SetCellValue("实施设备", "H2", "operator")
		book.SetCellValue("实施设备", "I2", 2222)
		binary, e := book.WriteToBuffer()
		if e != nil {
			t.Fatal(e)
		}
		var upload bytes.Buffer
		form := multipart.NewWriter(&upload)
		part, e := form.CreateFormFile("file", "preparation.xlsx")
		if e != nil {
			t.Fatal(e)
		}
		part.Write(binary.Bytes())
		form.Close()
		preview := request("POST", "/fabric/devices/preparation/import", &upload, form.FormDataContentType())
		if preview.Code != 200 {
			t.Fatal(preview.Code, preview.Body.String())
		}
		var parsed map[string]any
		json.Unmarshal(preview.Body.Bytes(), &parsed)
		call("PUT", "/fabric/devices/preparation", map[string]any{"workspace_revision": workspace["revision"], "items": parsed["items"]}, 200, "")
		call("PUT", "/fabric/devices/preparation", map[string]any{"workspace_revision": workspace["revision"], "items": parsed["items"]}, 409, "")
		read := call("GET", "/fabric/devices?asset_ids="+target, nil, 200, "")
		prepared := read["preparation"].([]any)[0].(map[string]any)
		if prepared["management_host"] != "192.0.2.91" || prepared["ssh_username"] != "operator" || prepared["ssh_port"] != float64(2222) {
			t.Fatal("Excel did not fill execution parameters", prepared)
		}
		canonical := call("GET", "/cmdb/assets/"+ids[0].(string), nil, 200, "")
		if canonical["data"].(map[string]any)["revision"] != beforeAsset["data"].(map[string]any)["revision"] {
			t.Fatal("preparation wrote canonical assets")
		}
	})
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
	selectedConnections := call("GET", strings.Replace(endpoint, "section=devices", "section=connections", 1)+"&asset_id="+ids[0].(string), nil, 200, "")["items"].([]any)
	if len(selectedConnections) != 1 || selectedConnections[0].(map[string]any)["connection_id"] != connection || selectedConnections[0].(map[string]any)["asset_a_name"] == nil || selectedConnections[0].(map[string]any)["endpoint_a_name"] == nil {
		t.Fatal("single-device connection incidence or fixed names omitted", selectedConnections)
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
		historyPath := "/fabric/devices/" + target + "/history"
		history := call("GET", historyPath+"?kind=discovery&limit=1", nil, 200, "")
		items := history["items"].([]any)
		if len(items) != 1 || items[0].(map[string]any)["reference_id"] != taskID ||
			items[0].(map[string]any)["status"] != "collected" || items[0].(map[string]any)["observed_at"] == nil {
			t.Fatal("device discovery history lost exact scoped receipt", history)
		}
		observation := call("GET", "/fabric/devices?asset_ids="+target+"&include_observed_details=true", nil, 200, "")
		records := observation["observed_devices"].([]any)
		if len(records) != 1 || records[0].(map[string]any)["neighbor_collection"] != "collected" {
			t.Fatal("legacy completed discovery lost neighbor coverage", observation)
		}
		requestProject = other
		call("GET", historyPath, nil, 404, "")
		requestProject = p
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

	checkZTP(t, mux, call, ids[1].(string), workspace, module)

	t.Run("unsupported_device_does_not_block_valid_peer", func(t *testing.T) {
		module.Jobs = &collectedJobs{pool: pool, user: user, project: p, at: time.Now().UTC()}
		parameters := map[string]any{"ssh_private_key_secret": "fixture-reference", "targets": []any{map[string]any{"asset_id": ids[0], "host": "explicit-fixture", "port": 22, "username": "fixture"}}}
		task := call("POST", "/fabric/tasks", map[string]any{"task_key": "fabric.switch_collect.v1", "input_schema_version": "fabric.collection.input.v1", "workspace_revision": workspace["revision"], "plan_revision": 1, "target_assets": []any{ids[0], ids[2]}, "parameters": parameters, "batch_size": 20}, 200, "")
		id := task["task_id"].(string)
		call("POST", "/fabric/tasks/"+id+"/launch", map[string]any{"expected_state": "preview"}, 200, "")
		if e := module.ReconcileTask(ctx, iam.Principal{UserID: user, TenantID: &tenant, ProjectID: &p}, uuid.MustParse(id)); e != nil {
			t.Fatal(e)
		}
		result := call("GET", "/fabric/tasks/"+id, nil, 200, "")
		statuses := map[string]string{}
		for _, v := range result["targets"].([]any) {
			item := v.(map[string]any)
			statuses[item["asset_id"].(string)] = item["status"].(string)
		}
		if statuses[ids[0].(string)] != "collected" || statuses[ids[2].(string)] != "unsupported" {
			t.Fatal("Unsupported context must not block an applicable device", statuses)
		}
	})

	t.Run("configuration_approval_actual_facts_and_replay", func(t *testing.T) {
		job := &collectedJobs{pool: pool, user: user, project: p, at: time.Now().UTC().Add(-time.Second), validator: module.ValidateConfigurationArtifact}
		module.Jobs = job
		profile := call("POST", "/fabric/configuration/profiles", map[string]any{"name": "Fixture baseline", "domain": "baseline", "adapter": "cumulus-nvue-5.16.v1", "nos_version_prefix": "5.16", "model_revision_ids": []any{}, "roles": []any{}, "target": map[string]any{"baseline": map[string]any{"hostname": "fixture-applied"}}, "change_note": "Explicit fixture baseline", "expected_revision": 0}, 200, "")
		call("POST", "/fabric/configuration/profiles/"+profile["profile_id"].(string)+"/publish", map[string]any{"expected_revision": 1}, 200, "")
		host, username := "explicit-fixture", "fixture"
		if liveHost != "" {
			host, username = liveHost, "keeltest"
		}
		targets := []any{map[string]any{"asset_id": ids[1], "host": host, "port": 22, "username": username}}
		review := []any{map[string]any{"asset_id": ids[1], "script": "nv set system hostname fixture-applied\nnv config apply --assume-yes"}}
		principal := iam.Principal{UserID: user, TenantID: &tenant, ProjectID: &p}
		if livePeer != "" {
			// The first switch's identity was registered by the ZTP fixture above.
			// Register the peer's independent Docker identity on its original CI.
			_, err := facts.ApplyNetworkDiscovery(ctx, principal, "fabric-flows-peer", cmdb.NetworkDiscovery{
				AssetID: uuid.MustParse(ids[0].(string)), ExecutionID: uuid.New(), ObservedAt: time.Now().UTC(),
				CollectorVersion: "fixture", Manufacturer: "NVIDIA", Serial: "KEEL-STATEFUL-02", NOSVersion: "5.16.0",
			})
			if err != nil {
				t.Fatal(err)
			}
			targets = append(targets, map[string]any{"asset_id": ids[0], "host": livePeer, "port": 22, "username": username})
			review = append(review, map[string]any{"asset_id": ids[0], "script": "nv set system hostname fixture-applied\nnv config apply --assume-yes\nnv show system"})
		}
		change := call("POST", "/fabric/configuration/changesets", map[string]any{"profile_id": profile["profile_id"], "profile_revision": 1, "workspace_revision": workspace["revision"], "plan_revision": call("GET", "/fabric/plan", nil, 200, "")["revision"], "ssh_private_key_secret": "QA_REFERENCE_ONLY", "targets": targets}, 200, "")
		cid := change["changeset_id"].(string)
		for _, raw := range change["targets"].([]any) {
			if raw.(map[string]any)["status"] != "ready" {
				t.Fatal("Applicable configuration unexpectedly gated", change)
			}
		}
		call("POST", "/fabric/configuration/changesets/"+cid+"/approve", map[string]any{"expected_state": "preview"}, 422, "")
		call("POST", "/fabric/configuration/changesets/"+cid+"/launch", map[string]any{"expected_state": "preview"}, 422, "")
		saved := call("PUT", "/fabric/configuration/changesets/"+cid+"/commands", map[string]any{"expected_revision": 0, "targets": review}, 200, "")
		call("PUT", "/fabric/configuration/changesets/"+cid+"/commands", map[string]any{"expected_revision": 0, "targets": []any{map[string]any{"asset_id": ids[1], "script": "nv show system"}}}, 409, "")
		summary := call("GET", "/fabric/configuration/changesets/"+cid+"?include_targets=false", nil, 200, "")
		if len(summary["targets"].([]any)) != 0 || summary["target_count"].(float64) != float64(len(targets)) {
			t.Fatal("Summary must not materialize device payloads", summary)
		}
		page := call("GET", "/fabric/configuration/changesets/"+cid+"/targets?limit=1", nil, 200, "")
		if len(page["items"].([]any)) != 1 {
			t.Fatal("Missing paged configuration target", page)
		}
		history := call("GET", "/fabric/devices/"+ids[1].(string)+"/history?kind=configuration", nil, 200, "")
		if history["latest_changeset_id"] != cid || len(history["items"].([]any)) == 0 || history["latest_configuration_readback"] != nil {
			t.Fatal("current device ChangeSet was not selected by exact target", history)
		}
		executed := call("GET", "/fabric/configuration/changesets?status=executed", nil, 200, "")
		if len(executed["items"].([]any)) != 0 {
			t.Fatal("A preview must not appear as an execution", executed)
		}
		exact := call("GET", "/fabric/configuration/changesets/"+cid+"/targets?limit=1&asset_id="+ids[1].(string), nil, 200, "")
		if len(exact["items"].([]any)) != 1 || exact["items"].([]any)[0].(map[string]any)["asset_id"] != ids[1] {
			t.Fatal("exact target lookup returned another device", exact)
		}

		approver := uuid.New()
		exec(`INSERT INTO iam.app_user(user_id,username,display_name,email)VALUES($1,$2,'Fabric approval fixture','')`, approver, approver.String())
		exec(`INSERT INTO iam.membership(tenant_id,user_id)VALUES($1,$2)`, tenant, approver)
		exec(`INSERT INTO project.member(member_id,project_id,user_id,invited_by)VALUES($1,$2,$3,$4)`, uuid.New(), p, approver, user)
		exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id,project_id)SELECT $1,$2,role_id,$3,$4 FROM iam.role WHERE protected AND name='DL'`, uuid.New(), approver, tenant, p)
		originalToken := token
		approvalToken := iam.Random()
		token = approvalToken
		exec(`INSERT INTO iam.session(session_id,user_id,token_hash,csrf_token,tenant_id,expires_at)VALUES($1,$2,$3,'test',$4,now()+interval '1 hour')`, uuid.New(), approver, iam.Digest(token), tenant)
		call("POST", "/fabric/configuration/changesets/"+cid+"/approve", map[string]any{"expected_state": "preview", "command_revision": saved["revision"], "command_digest": saved["digest"]}, 200, "")
		token = originalToken
		call("POST", "/fabric/configuration/changesets/"+cid+"/launch", map[string]any{"expected_state": "approved", "command_revision": saved["revision"], "command_digest": saved["digest"]}, 200, "")
		id := uuid.MustParse(cid)
		var done map[string]any
		for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(time.Second) {
			if e := module.ReconcileConfiguration(ctx, principal, id); e != nil {
				t.Fatal(e)
			}
			done = call("GET", "/fabric/configuration/changesets/"+cid, nil, 200, "")
			if done["state"] != "submitted" {
				break
			}
		}
		if e := module.ReconcileConfiguration(ctx, principal, id); e != nil {
			t.Fatal(e)
		}
		if done["state"] != "verified" {
			t.Fatal("Configuration did not reconcile", done)
		}
		history = call("GET", "/fabric/devices/"+ids[1].(string)+"/history?kind=ztp&limit=1", nil, 200, "")
		readback, ok := history["latest_configuration_readback"].(map[string]any)
		if !ok || readback["changeset_id"] != cid || readback["observed_at"] == nil {
			t.Fatal("Successful configuration readback must be independent of the history filter", history)
		}
		executed = call("GET", "/fabric/configuration/changesets?status=executed&limit=1", nil, 200, "")
		if items := executed["items"].([]any); len(items) != 1 || items[0].(map[string]any)["changeset_id"] != cid {
			t.Fatal("Submitted configuration must be available from results", executed)
		}
		current, e := facts.ReadNetworkConfiguration(ctx, principal, uuid.MustParse(ids[1].(string)), nil, "default")
		if e != nil || current.Configuration.Baseline == nil || current.Configuration.Baseline.Hostname == nil || *current.Configuration.Baseline.Hostname != "fixture-applied" {
			t.Fatal("Typed actual baseline missing", current, e)
		}
		var count int
		if e = pool.QueryRow(ctx, `SELECT count(*) FROM flows.script_batch WHERE project_id=$1 AND business_ref=$2`, p, "fabric:configuration:"+cid).Scan(&count); e != nil || count != 1 {
			t.Fatal("Configuration command was resubmitted", count, e)
		}
		linked := done["flows_batch_ids"].([]any)
		if len(linked) != 1 {
			t.Fatal("Expected a single engineering task", linked)
		}
		submitted := done["submitted_asset_ids"].([]any)
		if len(submitted) != len(targets) {
			t.Fatal("Submitted CI scope differs from the reviewed selection", submitted)
		}
		execution := done["command_execution"].(map[string]any)
		if execution["submitted"] != float64(len(targets)) || execution["succeeded"] != float64(len(targets)) || execution["ended_at"] == nil {
			t.Fatal("Execution summary must count the submitted set and retain the engine end", execution)
		}
		for _, raw := range done["targets"].([]any) {
			target := raw.(map[string]any)
			if target["flows_batch_id"] != linked[0] {
				t.Fatal("Device result is not linked to its engineering task", target["asset_id"])
			}
			receipt := target["command_execution"].(map[string]any)
			if receipt["status"] != "success" || receipt["ended_at"] == nil || receipt["command_count"].(float64) < 2 {
				t.Fatal("Missing actual node timing or frozen command count", receipt)
			}
		}
		req := engineering.requests[uuid.MustParse(linked[0].(string))]
		if len(req.Targets) != len(targets) {
			t.Fatal("Engineering task dropped a reviewed node")
		}
		for _, node := range req.Targets {
			commands := fmt.Sprint((*node.Input)["commands"])
			isPeer := node.AssetId.String() == ids[0]
			if !strings.Contains(commands, "fixture-applied") || isPeer != strings.Contains(commands, "show system") {
				t.Fatal("Reviewed commands were assigned to the wrong node", node.AssetId)
			}
			if engineering.live != nil {
				path := "/flows/script-batches/" + linked[0].(string) + "/record?unit_id=" + node.AssetId.String()
				record := call("GET", path, nil, 200, "")
				input := record["input"].(map[string]any)
				unit := record["unit"].(map[string]any)
				output, _ := unit["script_output"].(map[string]any)
				frozen := fmt.Sprint(input["input"].(map[string]any)["commands"])
				if input["asset_id"] != node.AssetId.String() || frozen != commands ||
					unit["status"] != "success" || unit["task_run_id"] == nil ||
					output["schema_version"] != "fabric.configuration.output.v1" {
					t.Fatal("Flows record is missing the exact device's frozen input, output or log reference", node.AssetId)
				}
				requestProject = other
				call("GET", path, nil, 404, "")
				requestProject = p
			}
		}
		progress := call("GET", "/cmdb/projects/"+p.String()+"/delivery-progress?asset_ids="+ids[1].(string), nil, 200, "")
		if progress["network_complete"] != float64(0) {
			t.Fatal("Configuration job bypassed final delivery", progress)
		}
		currentPlan := call("GET", "/fabric/plan", nil, 200, "")
		request := map[string]any{"workspace_revision": workspace["revision"], "plan_revision": currentPlan["revision"], "asset_ids": []any{ids[1]}, "changeset_ids": []any{cid}, "reason": "Applicable baseline checked and canonical writeback complete"}
		delivery := call("POST", "/fabric/deliveries", request, 200, "delivery-same-key")
		repeated := call("POST", "/fabric/deliveries", request, 200, "delivery-same-key")
		if delivery["delivery_id"] != repeated["delivery_id"] {
			t.Fatal("Completion duplicated on replay")
		}
		actualRevision := delivery["cmdb_revision"].(map[string]any)["revision_id"].(string)
		deliveryID := delivery["delivery_id"].(string)
		actualFilter := "/engineering?section=network_baselines&limit=1&fabric_delivery_id=" + deliveryID
		pinned := call("GET", "/cmdb/revisions/"+actualRevision+actualFilter+"&asset_id="+ids[1].(string), nil, 200, "")
		if records := pinned["items"].([]any); len(records) != 1 || records[0].(map[string]any)["asset_id"] != ids[1] {
			t.Fatal("Actual configuration not pinned", pinned)
		}
		call("GET", "/cmdb/revisions/"+actualRevision+actualFilter+"&asset_id="+ids[0].(string), nil, 404, "")
		call("GET", "/cmdb/revisions/"+revision+actualFilter, nil, 422, "")
		context := call("GET", "/topology/context?scope_type=project&project_id="+p.String()+"&cmdb_revision_id="+actualRevision+"&stage=network_implementation&fabric_delivery_id="+deliveryID, nil, 200, "")
		if context["delivery_state"] != "network_implementation" {
			t.Fatal("Qualified actual delivery unavailable", context)
		}
		call("GET", "/topology/context?scope_type=project&project_id="+p.String()+"&cmdb_revision_id="+actualRevision+"&stage=network_implementation&fabric_delivery_id="+uuid.NewString(), nil, 404, "")
		progress = call("GET", "/cmdb/projects/"+p.String()+"/delivery-progress", nil, 200, "")
		if progress["network_complete"] != float64(1) {
			t.Fatal("Completion affected the wrong scope", progress)
		}

		signatures, e := facts.FabricTargetInputSignatures(ctx, principal, uuid.MustParse(revision), []uuid.UUID{uuid.MustParse(ids[1].(string))})
		if e != nil || signatures[uuid.MustParse(ids[1].(string))] == "" {
			t.Fatal("Owning fixed-input signature unavailable", e)
		}
		devices := currentPlan["devices"].([]any)
		changed := false
		for _, item := range devices {
			d := item.(map[string]any)
			if d["asset_id"] == ids[1] {
				if d["role"] == "leaf" {
					d["role"] = "spine"
				} else {
					d["role"] = "leaf"
				}
				changed = true
			}
		}
		if !changed {
			devices = append(devices, map[string]any{"asset_id": ids[1], "plane_id": currentPlan["planes"].([]any)[0].(map[string]any)["plane_id"], "role": "leaf", "tier": nil})
		}
		call("PUT", "/fabric/plan", map[string]any{"workspace_revision": workspace["revision"], "expected_revision": currentPlan["revision"], "planes": currentPlan["planes"], "devices": devices, "change_note": "Target-specific intent change after completion"}, 200, "")
		notice := call("GET", "/fabric/configuration/changesets/"+cid, nil, 200, "")
		var target map[string]any
		for _, row := range notice["targets"].([]any) {
			item := row.(map[string]any)
			if item["asset_id"] == ids[1] {
				target = item
				break
			}
		}
		if target["message"] == nil || !strings.Contains(target["message"].(string), "工程输入已变化") || target["status"] != "applied" {
			t.Fatal("Target change must notify without erasing completed history", target)
		}

		if livePeer != "" {
			// Point only the peer at the wrong device. The original CI identity
			// check must fail that unit while the other unit completes normally.
			targets[1].(map[string]any)["host"] = liveHost
			activePlan := call("GET", "/fabric/plan", nil, 200, "")
			mixed := call("POST", "/fabric/configuration/changesets", map[string]any{"profile_id": profile["profile_id"], "profile_revision": 1, "workspace_revision": workspace["revision"], "plan_revision": activePlan["revision"], "ssh_private_key_secret": "QA_REFERENCE_ONLY", "targets": targets}, 200, "")
			mixedID := mixed["changeset_id"].(string)
			mixedPath := "/fabric/configuration/changesets/" + mixedID
			mixedReview := call("PUT", mixedPath+"/commands", map[string]any{"expected_revision": 0, "targets": review}, 200, "")
			token = approvalToken
			call("POST", mixedPath+"/approve", map[string]any{"expected_state": "preview", "command_revision": mixedReview["revision"], "command_digest": mixedReview["digest"]}, 200, "")
			token = originalToken
			launch := map[string]any{"expected_state": "approved", "command_revision": mixedReview["revision"], "command_digest": mixedReview["digest"], "target_asset_ids": []any{ids[0], ids[1]}, "credential_ref": "QA_REFERENCE_ONLY"}
			call("POST", mixedPath+"/launch", launch, 200, "")
			call("POST", mixedPath+"/launch", launch, 200, "")
			for deadline := time.Now().Add(40 * time.Second); time.Now().Before(deadline); time.Sleep(time.Second) {
				if err := module.ReconcileConfiguration(ctx, principal, uuid.MustParse(mixedID)); err != nil {
					t.Fatal(err)
				}
				mixed = call("GET", mixedPath, nil, 200, "")
				if mixed["state"] != "submitted" {
					break
				}
			}
			batches := mixed["flows_batch_ids"].([]any)
			statusByAsset := map[any]any{}
			for _, raw := range mixed["targets"].([]any) {
				row := raw.(map[string]any)
				statusByAsset[row["asset_id"]] = row["status"]
			}
			if mixed["state"] != "needs_attention" || len(batches) != 1 ||
				statusByAsset[ids[0]] != "conflict" || statusByAsset[ids[1]] != "applied" {
				t.Fatal("Fabric did not preserve independent success and identity conflict", mixed)
			}
			record := call("GET", "/flows/script-batches/"+batches[0].(string)+"/record?unit_id="+ids[0].(string), nil, 200, "")
			unit := record["unit"].(map[string]any)
			if unit["status"] != "failed" || !strings.Contains(fmt.Sprint(unit["error"]), "IDENTITY_CONFLICT") {
				t.Fatal("Flows did not surface the failed device and its actual error", unit)
			}
		}
	})
	t.Run("typed_configuration_partial_enrichment_and_temporal_children", func(t *testing.T) {
		principal := iam.Principal{UserID: user, TenantID: &tenant, ProjectID: &p}
		asset := uuid.MustParse(ids[1].(string))
		execution := func() uuid.UUID {
			id := uuid.New()
			exec(`INSERT INTO flows.execution(keel_execution_id,project_id,initiated_by,task_key,namespace,flow_id,flow_revision,binding_revision,idempotency_key,request_hash,request,status)VALUES($1,$2,$3,'fabric.switch_configure.v1','fixture','typed_history',1,1,$4,'fixture','{}','success')`, id, p, user, id.String())
			return id
		}
		at := time.Now().UTC()
		_, e := facts.ApplyNetworkDiscovery(ctx, principal, "typed-actual-port", cmdb.NetworkDiscovery{AssetID: asset, ExecutionID: execution(), ObservedAt: at, CollectorVersion: "cumulus-readonly.v1", Endpoints: []cmdb.NetworkDiscoveredEndpoint{{Interface: cm.CmdbInterfaceRecord{Name: "swp1", InterfaceKind: "ethernet", NetworkPurpose: "compute"}, PhysicalPort: &cm.CmdbPortRecord{Name: "swp1", PortKind: "ethernet", SupportedSpeedBps: []int{1000000000, 100000000000}}, OperState: "up"}}})
		if e != nil {
			t.Fatal(e)
		}
		var port uuid.UUID
		if e = pool.QueryRow(ctx, `SELECT ci_id FROM cmdb.network_port_period WHERE owner_asset_id=$1 AND name='swp1' AND fact_state='observed' AND recorded_to IS NULL AND valid_to IS NULL`, asset).Scan(&port); e != nil {
			t.Fatal(e)
		}
		raw := fmt.Sprintf(`{"ports":[{"port_id":%q,"admin_state":"up","speed":"1G","mtu":9000,"switchport":{"mode":"trunk","bridge_name":"br_default","native_vlan":100,"allowed_vlans":[120,130]}}],"routing":{"vrf":"default","local_asn":65001,"router_id":"192.0.2.1","ipv4_unicast_enabled":true,"ipv6_unicast_enabled":true,"advertised_ipv4_prefixes":["192.0.2.0/24"],"advertised_ipv6_prefixes":["2001:db8::/48"],"peers":[{"peer":"192.0.2.2","remote_asn":65002,"bfd":true,"bfd_profile":"explicit_bfd"}],"bfd_profiles":[{"name":"explicit_bfd","detect_multiplier":3,"min_tx_interval_ms":300,"min_rx_interval_ms":300}]},"roce":{"mode":"lossless","pfc_priorities":[3],"ecn_enabled":true,"traffic_mapping":[{"priority":3,"traffic_class":3}],"buffer_pools":[{"name":"roce-pool","allocation_unit":"percent","allocation_value":50,"switch_priorities":[3]}]}}`, port)
		var config cm.CmdbNetworkConfiguration
		if e = json.Unmarshal([]byte(raw), &config); e != nil {
			t.Fatal(e)
		}
		apply := func(key string, at time.Time, value cm.CmdbNetworkConfiguration) cmdb.NetworkDiscoveryResult {
			ex := execution()
			collector := "fabric.switch_configure.v1"
			version := "cumulus-nvue-5.16.v1"
			source := cm.CmdbProvenanceRef{SourceSystem: "fabric", SourceRevisionId: ex.String(), CollectorId: &collector, CollectorVersion: &version, EvidenceRef: "keel://flows/executions/" + ex.String(), ObservedAt: at}
			out, e := facts.ApplyNetworkDiscovery(ctx, principal, key, cmdb.NetworkDiscovery{AssetID: asset, ExecutionID: ex, ObservedAt: at, CollectorVersion: version, Configuration: &value, Source: &source})
			if e != nil {
				t.Fatal(e)
			}
			return out
		}
		first := time.Now().UTC()
		apply("typed-configuration-first", first, config)
		current, e := facts.ReadNetworkConfiguration(ctx, principal, asset, []uuid.UUID{port}, "default")
		if e != nil || current.Configuration.Routing == nil || len(current.Configuration.Routing.Peers) != 1 || current.Configuration.Routing.BfdProfiles == nil || current.Configuration.Roce == nil || current.Configuration.Roce.BufferPools == nil {
			t.Fatal("Typed configuration missing", current, e)
		}
		if v := current.Configuration.Ports; v == nil || len(*v) != 1 || (*v)[0].Speed == nil || *(*v)[0].Speed != "1G" {
			t.Fatal("1G authoritative readback missing", v)
		}
		stageRevision := call("POST", "/cmdb/revisions", map[string]any{"project_id": p, "valid_at": time.Now().UTC(), "source_revision_ids": []string{"fabric-switchport-readback"}}, 201, "")["data"].(map[string]any)["cmdb_revision"].(map[string]any)["revision_id"].(string)
		pinned := call("GET", "/cmdb/revisions/"+stageRevision+"/engineering?section=network_port_configurations&asset_id="+asset.String(), nil, 200, "")
		found := false
		for _, raw := range pinned["items"].([]any) {
			row := raw.(map[string]any)
			if row["port_id"] != port.String() {
				continue
			}
			cfg := row["configuration"].(map[string]any)["ports"].([]any)[0].(map[string]any)
			vlan, ok := cfg["switchport"].(map[string]any)
			if !ok || vlan["mode"] != "trunk" || vlan["bridge_name"] != "br_default" || vlan["native_vlan"] != float64(100) || fmt.Sprint(vlan["allowed_vlans"]) != "[120 130]" || row["port_name"] != "swp1" {
				t.Fatal("Pinned configuration lost normalized switchport values", row)
			}
			found = true
		}
		if !found {
			t.Fatal("Pinned configuration missing exact port", pinned)
		}
		routingFacts := call("GET", "/cmdb/revisions/"+stageRevision+"/engineering?section=network_routing&asset_id="+asset.String(), nil, 200, "")
		routing := routingFacts["items"].([]any)[0].(map[string]any)["configuration"].(map[string]any)["routing"].(map[string]any)
		if routing["ipv4_unicast_enabled"] != true || routing["ipv6_unicast_enabled"] != true ||
			fmt.Sprint(routing["advertised_ipv4_prefixes"]) != "[192.0.2.0/24]" || fmt.Sprint(routing["advertised_ipv6_prefixes"]) != "[2001:db8::/48]" {
			t.Fatal("Pinned routing configuration lost address family or prefixes", routing)
		}
		second := time.Now().UTC()
		partial := config
		copiedRouting := *partial.Routing
		copiedRouting.Ipv6UnicastEnabled, copiedRouting.AdvertisedIpv6Prefixes = nil, nil
		partial.Routing = &copiedRouting
		apply("typed-configuration-second", second, partial)
		current, e = facts.ReadNetworkConfiguration(ctx, principal, asset, []uuid.UUID{port}, "default")
		if e != nil || current.Configuration.Routing == nil || current.Configuration.Routing.AdvertisedIpv6Prefixes == nil ||
			fmt.Sprint(*current.Configuration.Routing.AdvertisedIpv6Prefixes) != "[2001:db8::/48]" {
			t.Fatal("Readback omission dropped the previously collected IPv6 prefix", current, e)
		}
		var peers, mapping, pools, bfd int
		if e = pool.QueryRow(ctx, `SELECT (SELECT count(*)FROM cmdb.network_routing_configuration_period r JOIN cmdb.network_bgp_peer_configuration p ON p.routing_period_id=r.period_id WHERE r.asset_id=$1 AND r.recorded_to IS NULL),(SELECT count(*)FROM cmdb.network_roce_configuration_period r JOIN cmdb.network_roce_traffic_mapping p ON p.roce_period_id=r.period_id WHERE r.asset_id=$1 AND r.recorded_to IS NULL),(SELECT count(*)FROM cmdb.network_roce_configuration_period r JOIN cmdb.network_roce_buffer_pool p ON p.roce_period_id=r.period_id WHERE r.asset_id=$1 AND r.recorded_to IS NULL),(SELECT count(*)FROM cmdb.network_routing_configuration_period r JOIN cmdb.network_bfd_profile_configuration p ON p.routing_period_id=r.period_id WHERE r.asset_id=$1 AND r.recorded_to IS NULL)`, asset).Scan(&peers, &mapping, &pools, &bfd); e != nil || peers != 2 || mapping != 2 || pools != 2 || bfd != 2 {
			t.Fatal("Closed valid periods lost typed child facts", peers, mapping, pools, bfd, e)
		}
		older := apply("typed-configuration-older", first.Add(time.Microsecond), config)
		if !older.Historical {
			t.Fatal("Older configuration replaced current facts")
		}
	})

	t.Run("network-plan-candidate-pinned-profile-and-ai-fallback", func(t *testing.T) {
		current := call("GET", "/fabric/plan", nil, 200, "")
		target := map[string]any{"baseline": map[string]any{"dns_servers": []string{"192.0.2.53"}, "ntp_servers": []string{"ntp.example.test"}}}
		input := map[string]any{"name": "Planning reusable baseline", "domain": "baseline", "adapter": "cumulus-nvue-5.16.v1", "model_revision_ids": []any{}, "nos_version_prefix": "5.16", "roles": []any{}, "target": target, "change_note": "Explicit fixed policy", "expected_revision": 0}
		profile := call("POST", "/fabric/configuration/profiles", input, 200, "")
		profileID := profile["profile_id"].(string)
		call("POST", "/fabric/configuration/profiles/"+profileID+"/publish", map[string]any{"expected_revision": 1}, 200, "")
		generation := map[string]any{"workspace_revision": workspace["revision"], "expected_plan_revision": current["revision"], "target_asset_ids": []any{ids[0]}, "domains": []string{"baseline", "routing"}, "choices": []any{}, "use_ai": false, "language": "zh-CN"}
		candidate := call("POST", "/fabric/plan/generate", generation, 200, "")
		if candidate["device_count"] != float64(1) || call("GET", "/fabric/plan", nil, 200, "")["revision"] != current["revision"] {
			t.Fatal("generation changed saved state")
		}
		draftReview := call("POST", "/fabric/plan/review", candidate["plan"], 200, "")
		if draftReview["cmdb_revision_id"] != revision || draftReview["kickoff_release_id"] != rid ||
			draftReview["network_groups"] == nil || call("GET", "/fabric/plan", nil, 200, "")["revision"] != current["revision"] {
			t.Fatal("draft review changed fixed context or saved state", draftReview)
		}
		key := ""
		for _, raw := range candidate["decisions"].([]any) {
			d := raw.(map[string]any)
			if d["domain"] == "baseline" {
				key = d["decision_key"].(string)
			}
		}
		generation["choices"] = []any{map[string]any{"decision_key": key, "profile_id": profileID, "profile_revision": 1}}
		gateway.badPlan = true
		generation["use_ai"] = true
		candidate = call("POST", "/fabric/plan/generate", generation, 200, "")
		implementation := candidate["plan"].(map[string]any)["implementation"].(map[string]any)
		if implementation["ai_status"] != "unavailable" || len(implementation["assignments"].([]any)) != 1 {
			t.Fatal("AI failure blocked or destroyed deterministic plan", implementation)
		}
		gateway.badPlan = false
		confirmed := call("PUT", "/fabric/plan", candidate["plan"], 200, "")
		stored := confirmed["implementation"].(map[string]any)
		assignment := stored["assignments"].([]any)[0].(map[string]any)
		if assignment["profile_id"] != profileID || assignment["profile_revision"] != float64(1) || assignment["asset_ids"].([]any)[0] != ids[0] {
			t.Fatal("fixed profile/scope changed", assignment)
		}
		call("POST", "/fabric/plan/generate", generation, 409, "")
		call("POST", "/fabric/plan/review", candidate["plan"], 409, "")
		input["expected_revision"] = 1
		input["change_note"] = "Newer published policy"
		input["target"] = map[string]any{"baseline": map[string]any{"dns_servers": []string{"192.0.2.54"}}}
		call("PUT", "/fabric/configuration/profiles/"+profileID, input, 200, "")
		call("POST", "/fabric/configuration/profiles/"+profileID+"/publish", map[string]any{"expected_revision": 2}, 200, "")
		old := call("GET", "/fabric/configuration/profiles/"+profileID+"?revision=1", nil, 200, "")
		if old["revision"] != float64(1) {
			t.Fatal("exact profile read followed latest")
		}

		generation["expected_plan_revision"] = confirmed["revision"]
		generation["use_ai"] = false
		generation["choices"] = []any{}
		regenerated := call("POST", "/fabric/plan/generate", generation, 200, "")
		regeneratedImpl := regenerated["plan"].(map[string]any)["implementation"].(map[string]any)
		if regeneratedImpl["assignments"].([]any)[0].(map[string]any)["profile_revision"] != float64(1) || regeneratedImpl["network_context"] == nil {
			t.Fatal("regeneration replaced confirmed settings with latest or lost context", regeneratedImpl)
		}
		candidate["plan"].(map[string]any)["implementation"].(map[string]any)["assignments"].([]any)[0].(map[string]any)["profile_id"] = uuid.NewString()
		candidate["plan"].(map[string]any)["expected_revision"] = confirmed["revision"]
		call("PUT", "/fabric/plan", candidate["plan"], 404, "")
	})

	t.Run("persistent-background-calculation-and-unified-history", func(t *testing.T) {
		current := call("GET", "/fabric/plan", nil, 200, "")
		input := map[string]any{"kind": "plan_generation", "request_id": uuid.NewString(), "planning": map[string]any{"workspace_revision": workspace["revision"], "expected_plan_revision": current["revision"], "target_asset_ids": []any{ids[0]}, "domains": []string{"baseline"}, "use_ai": false, "choices": []any{}, "language": "zh-CN"}}
		queued := call("POST", "/fabric/background-tasks", input, 202, "")
		id := queued["task_id"].(string)
		if queued["state"] != "queued" || call("POST", "/fabric/background-tasks", input, 202, "")["task_id"] != id {
			t.Fatal("queue/idempotency", queued)
		}
		// The submitting HTTP request is over before any worker starts. A new worker
		// instance must recover the persisted job and result without that request.
		runCtx, cancel := context.WithCancel(ctx)
		done := make(chan error, 1)
		go func() { done <- worker.Run(runCtx) }()
		wait := func(id string, state string) map[string]any {
			t.Helper()
			deadline := time.Now().Add(12 * time.Second)
			for time.Now().Before(deadline) {
				v := call("GET", "/fabric/background-tasks/"+id, nil, 200, "")
				if v["state"] == state {
					return v
				}
				if v["state"] == "failed" {
					t.Fatal("unexpected failure", v)
				}
				time.Sleep(100 * time.Millisecond)
			}
			t.Fatal("background task not completed")
			return nil
		}
		result := wait(id, "succeeded")
		cancel()
		<-done
		if result["planning_result"].(map[string]any)["device_count"] != float64(1) || call("GET", "/fabric/plan", nil, 200, "")["revision"] != current["revision"] {
			t.Fatal("candidate scope/save changed", result)
		}
		seen := map[string]bool{}
		kinds := map[string]bool{}
		cursor := ""
		for page := 0; page < 30; page++ {
			path := "/fabric/task-records?limit=2"
			if cursor != "" {
				path += "&cursor=" + url.QueryEscape(cursor)
			}
			v := call("GET", path, nil, 200, "")
			for _, raw := range v["items"].([]any) {
				item := raw.(map[string]any)
				key := item["kind"].(string) + ":" + item["task_id"].(string)
				if seen[key] {
					t.Fatal("repeated history item", key)
				}
				seen[key] = true
				kinds[item["kind"].(string)] = true
			}
			if !v["has_more"].(bool) {
				break
			}
			cursor = v["next_cursor"].(string)
		}
		if !seen["plan_generation:"+id] || !kinds["discovery"] || !kinds["configuration_execution"] {
			t.Fatal("history omits task families", kinds)
		}
		if cursor != "" {
			call("GET", "/fabric/task-records?kind=plan_generation&limit=2&cursor="+url.QueryEscape(cursor), nil, 409, "")
		}
		requestProject = other
		call("GET", "/fabric/background-tasks/"+id, nil, 404, "")
		requestProject = p
	})

	t.Run("network-scopes-confirm-independently-and-keep-explicit-vlans", func(t *testing.T) {
		current := call("GET", "/fabric/plan", nil, 200, "")
		oob := uuid.NewString()
		planes := append(current["planes"].([]any), map[string]any{
			"plane_id": oob, "name": "Management access", "purpose": "out_of_band_management", "technology": "ethernet",
		})
		devices := append(current["devices"].([]any), map[string]any{
			"asset_id": ids[1], "plane_id": oob, "role": "oob_switch", "tier": nil,
		})
		current = call("PUT", "/fabric/plan", map[string]any{
			"expected_revision": current["revision"], "workspace_revision": workspace["revision"],
			"planes": planes, "devices": devices, "change_note": "Set project network scope",
			"port_intents": []any{map[string]any{
				"port_id": portIDs[1], "asset_id": ids[1], "plane_id": oob, "purpose": "management", "description": nil,
			}},
		}, 200, "")
		portProfile := call("POST", "/fabric/configuration/profiles", map[string]any{
			"name": "Management access port policy", "domain": "port", "adapter": "cumulus-nvue-5.16.v1",
			"nos_version_prefix": "5.16", "model_revision_ids": []any{}, "roles": []string{"oob_switch"},
			"target": map[string]any{}, "port_defaults": map[string]any{"admin_state": "up"},
			"change_note": "Set the admin state for confirmed management ports", "expected_revision": 0,
		}, 200, "")
		call("POST", "/fabric/configuration/profiles/"+portProfile["profile_id"].(string)+"/publish", map[string]any{"expected_revision": 1}, 200, "")

		scopes := call("POST", "/fabric/plan/scopes", map[string]any{
			"expected_plan_revision": current["revision"], "workspace_revision": workspace["revision"],
		}, 200, "")
		byPurpose := map[string]map[string]any{}
		for _, raw := range scopes["scopes"].([]any) {
			scope := raw.(map[string]any)
			byPurpose[scope["purpose"].(string)] = scope
		}
		computeScope, oobScope := byPurpose["gpu_compute"], byPurpose["oob"]
		if computeScope == nil || oobScope == nil || scopes["cmdb_revision_id"] != revision {
			t.Fatal("compiled scope directory lost recorded network purposes", scopes)
		}
		generate := func(scope map[string]any, modules []string) map[string]any {
			generated := call("POST", "/fabric/plan/generate", map[string]any{
				"workspace_revision": workspace["revision"], "expected_plan_revision": current["revision"],
				"scope_key": scope["scope_key"], "target_asset_ids": scope["asset_ids"], "domains": modules,
				"choices": []any{}, "use_ai": false, "language": "zh-CN",
			}, 200, "")
			return generated["plan"].(map[string]any)
		}
		compute := generate(computeScope, []string{"baseline"})
		current = call("PUT", "/fabric/plan", compute, 200, "")
		firstPlanRevision := current["revision"]
		management := generate(oobScope, []string{"baseline", "port", "routing", "roce"})
		implementation := management["implementation"].(map[string]any)
		if scopes := implementation["domain_scopes"].(map[string]any); len(scopes["routing"].([]any)) != 0 || len(scopes["roce"].([]any)) != 0 {
			t.Fatal("independent OOB scope inherited compute policy", scopes)
		}
		found := false
		for _, raw := range implementation["assignments"].([]any) {
			assignment := raw.(map[string]any)
			if assignment["domain"] != "port" {
				continue
			}
			found = true
			assignment["device_targets"] = []any{map[string]any{
				"asset_id": ids[1], "port_ids": []any{portIDs[1]},
				"configuration": map[string]any{"ports": []any{map[string]any{
					"port_id": portIDs[1], "switchport": map[string]any{"mode": "access", "access_vlan": 312},
				}}},
			}}
		}
		if !found {
			t.Fatal("the authorized management group lost its port policy", implementation)
		}
		call("POST", "/fabric/plan/review", management, 200, "")
		current = call("PUT", "/fabric/plan", management, 200, "")
		branches := map[string]map[string]any{}
		for _, item := range current["scope_plans"].([]any) {
			branch := item.(map[string]any)
			branches[branch["scope_key"].(string)] = branch
		}
		computeKey, oobKey := computeScope["scope_key"].(string), oobScope["scope_key"].(string)
		savedVLAN, _ := json.Marshal(branches[oobKey])
		if len(branches) != 2 || branches[computeKey]["plan_revision"] != firstPlanRevision ||
			branches[oobKey]["plan_revision"] != current["revision"] ||
			len(current["implementation"].(map[string]any)["target_asset_ids"].([]any)) != 2 ||
			!bytes.Contains(savedVLAN, []byte(`"access_vlan":312`)) {
			t.Fatal("confirmation replaced a sibling or discarded authorized VLAN intent", current)
		}
		task := call("POST", "/fabric/background-tasks", map[string]any{
			"kind": "plan_generation", "request_id": uuid.NewString(), "planning": map[string]any{
				"workspace_revision": workspace["revision"], "expected_plan_revision": current["revision"],
				"scope_key": oobScope["scope_key"], "target_asset_ids": oobScope["asset_ids"], "domains": []string{"port"},
				"use_ai": false, "choices": []any{}, "language": "zh-CN",
			},
		}, 202, "")
		history := call("GET", "/fabric/task-records?kind=plan_generation&scope_key="+oobKey, nil, 200, "")
		if len(history["items"].([]any)) != 1 || history["items"].([]any)[0].(map[string]any)["task_id"] != task["task_id"] {
			t.Fatal("history consumed a different network scope", history)
		}
		queued := call("POST", "/fabric/background-tasks", map[string]any{
			"kind": "configuration_preview", "request_id": uuid.NewString(), "configuration_plan": map[string]any{
				"workspace_revision": workspace["revision"], "plan_revision": current["revision"],
				"scope_key": oobKey, "domains": []string{"baseline", "port", "routing", "roce"},
			},
		}, 202, "")
		runCtx, stop := context.WithCancel(ctx)
		workerDone := make(chan error, 1)
		go func() { workerDone <- worker.Run(runCtx) }()
		defer func() { stop(); <-workerDone }()
		taskPath := "/fabric/background-tasks/" + queued["task_id"].(string)
		for until := time.Now().Add(10 * time.Second); time.Now().Before(until); time.Sleep(100 * time.Millisecond) {
			job := call("GET", taskPath, nil, 200, "")
			if job["state"] == "failed" {
				t.Fatal("scoped command preview failed", job)
			}
			if job["state"] != "succeeded" {
				continue
			}
			result := job["configuration_result"].(map[string]any)
			artifact := call("GET", "/fabric/configuration/changesets/"+result["changeset_id"].(string), nil, 200, "")
			targets := artifact["targets"].([]any)
			if result["target_count"] != float64(1) || len(targets) != 1 || targets[0].(map[string]any)["asset_id"] != ids[1] {
				t.Fatal("a scoped preview selected devices outside the approved scope", result)
			}
			return
		}
		t.Fatal("scoped command preview did not finish")
	})
}

type scriptFiles struct{}

func (scriptFiles) ReadNamespaceFile(_ context.Context, _ iam.Principal, ref string) (fl.WorkbenchNamespaceFile, []byte, error) {
	script := []byte("#!/bin/sh\n# CUMULUS-AUTOPROVISIONING\nexit 0\n")
	sha := fmt.Sprintf("%x", sha256.Sum256(script))
	rev := 1
	return fl.WorkbenchNamespaceFile{Path: "ztp/test.sh", Revision: &rev, Sha256: &sha, FileRef: &ref}, script, nil
}
func checkZTP(t *testing.T, mux *http.ServeMux, call func(string, string, any, int, string) map[string]any, asset string, workspace map[string]any, module *fabric.Service) {
	t.Helper()
	t.Setenv("KEEL_SECRET_MASTER_KEY", "isolated-fabric-ztp-integration-key")
	ctx := context.Background()
	keys, err := secretstore.New(database.New(module.IAM.Pool), "v1", map[string]string{"v1": strings.Repeat("11", 32)})
	if err != nil {
		t.Fatal(err)
	}
	module.ZTPKeys = keys
	defer func() { module.ZTPKeys = nil }()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	port := listener.Addr().(*net.TCPAddr).Port
	if _, err = module.IAM.Pool.Exec(ctx, `INSERT INTO fabric.device_preparation(workspace_id,workspace_revision,asset_id,ssh_username,ssh_port,updated_by)
	  SELECT w.workspace_id,$2,$3,'cumulus',$4,p.owner_user_id FROM fabric.workspace w JOIN project.project p USING(project_id) WHERE w.workspace_id=$1
	  ON CONFLICT(workspace_id,workspace_revision,asset_id) DO UPDATE SET ssh_username='cumulus',ssh_port=$4`, workspace["workspace_id"], workspace["revision"], asset, port); err != nil {
		t.Fatal(err)
	}
	native := call("POST", "/fabric/ztp/profiles", map[string]any{"name": "Native Cumulus 5.16", "boot_version": map[string]any{"mode": "cumulus", "nos_version": "5.16"}, "change_note": "Reusable native installer version", "expected_revision": 0}, 200, "")
	if native["source_kind"] != "builtin" || native["boot_version"].(map[string]any)["nos_version"] != "5.16" {
		t.Fatal("Native ZTP version is not persisted", native)
	}
	profile := call("POST", "/fabric/ztp/profiles", map[string]any{"name": "Cumulus bootstrap", "file_ref": "fixture-fixed-file", "boot_version": map[string]any{"mode": "cumulus", "nos_version": "5.16.0"}, "change_note": "Explicit integration script", "expected_revision": 0}, 200, "")
	input := map[string]any{"profile_id": profile["profile_id"], "profile_revision": 1, "workspace_revision": workspace["revision"], "bootstrap_base_url": "https://device-facing.example", "targets": []any{map[string]any{"asset_id": asset, "management_mac": "02:00:00:00:10:01", "expected_serial": "ZTP-TEST-01"}}}
	batch := call("POST", "/fabric/ztp/batches", input, 200, "ztp-batch")
	replay := call("POST", "/fabric/ztp/batches", input, 200, "ztp-batch")
	if replay["batch_id"] != batch["batch_id"] {
		t.Fatal("ZTP replay duplicated")
	}
	if batch["boot_mode"] != "cumulus" || batch["environment"].(map[string]any)["nos_version"] != "5.16.0" {
		t.Fatal("ZTP batch lost the fixed installation version", batch)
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
	var projectID uuid.UUID
	if err := module.IAM.Pool.QueryRow(ctx, `SELECT project_id FROM fabric.ztp_batch WHERE batch_id=$1`, id).Scan(&projectID); err != nil {
		t.Fatal(err)
	}
	keyIdentity := secretstore.Identity{Purpose: "fabric_ztp_ssh", Scope: "project", Owner: projectID.String()}
	ref, err := keys.Bootstrap(ctx, keyIdentity, nil)
	if err != nil {
		t.Fatal(err)
	}
	rawKey, err := keys.Get(ctx, ref, keyIdentity)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.ParsePrivateKey(rawKey)
	clear(rawKey)
	if err != nil {
		t.Fatal(err)
	}
	_, hostKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	hostSigner, err := ssh.NewSignerFromKey(hostKey)
	if err != nil {
		t.Fatal(err)
	}
	sshConfig := &ssh.ServerConfig{PublicKeyCallback: func(m ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
		if m.User() != "cumulus" || !bytes.Equal(signer.PublicKey().Marshal(), key.Marshal()) {
			return nil, fmt.Errorf("wrong project key")
		}
		return nil, nil
	}}
	sshConfig.AddHostKey(hostSigner)
	connected := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err == nil {
			defer conn.Close()
			_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
			c, _, _, e := ssh.NewServerConn(conn, sshConfig)
			err = e
			if c != nil {
				_ = c.Close()
			}
		}
		connected <- err
	}()
	at := time.Now().UTC().Add(-time.Second)
	callback := map[string]any{"serial_number": "ZTP-TEST-01", "management_mac": "02:00:00:00:10:01", "nos_version": "5.16.0", "exit_code": 0, "observed_at": at, "management_address": "127.0.0.1", "ssh_host_key": strings.TrimSpace(string(ssh.MarshalAuthorizedKey(hostSigner.PublicKey())))}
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
	workerCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stopped := make(chan struct{})
	go func() { defer close(stopped); module.Run(workerCtx) }()
	select {
	case err := <-connected:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(8 * time.Second):
		t.Fatal("Fabric did not authenticate to the provisioned account")
	}
	var managedTarget map[string]any
	for until := time.Now().Add(3 * time.Second); time.Now().Before(until); time.Sleep(100 * time.Millisecond) {
		batch := call("GET", "/fabric/ztp/batches/"+id, nil, 200, "")
		managedTarget = batch["targets"].([]any)[0].(map[string]any)
		if managedTarget["managed_at"] != nil {
			break
		}
	}
	cancel()
	<-stopped
	check, _ := managedTarget["management_check"].(map[string]any)
	if managedTarget["managed_at"] == nil || managedTarget["nos_version"] != "5.16.0" || managedTarget["ssh_host_key_fingerprint"] != ssh.FingerprintSHA256(hostSigner.PublicKey()) || check["ssh_verified"] != true {
		t.Fatal("Automatic management result missing", managedTarget)
	}
	callback["exit_code"] = 1
	post(callback, 409)
	root := call("GET", "/cmdb/assets/"+asset, nil, 200, "")["data"].(map[string]any)
	if root["fact_state"] != "planned" {
		t.Fatal("ZTP overwrote Planning asset")
	}
}

type engineeringFixture struct {
	pool     *pgxpool.Pool
	requests map[uuid.UUID]fl.ScriptBatchSubmit
	live     *flows.Service
}

func (x *engineeringFixture) ResolveScriptCredential(ctx context.Context, p iam.Principal, ref string) (string, error) {
	if x.live != nil {
		return x.live.ResolveScriptCredential(ctx, p, ref)
	}
	return "test-profile", nil
}

func (x *engineeringFixture) SubmitScriptBatch(ctx context.Context, p iam.Principal, module, key string, request fl.ScriptBatchSubmit) (fl.ScriptBatchSummary, error) {
	if x.live != nil {
		receipt, err := x.live.SubmitScriptBatch(ctx, p, module, key, request)
		if err == nil {
			x.requests[receipt.BatchId] = request
		}
		return receipt, err
	}
	id := uuid.NewSHA1(*p.ProjectID, []byte(key))
	_, err := x.pool.Exec(ctx, `INSERT INTO flows.workbench_command(request_id,project_id,initiated_by,idempotency_key,request_hash,flow_id,flow_revision,dispatch_state)
	    VALUES($1,$2,$3,$4,'fixture','fixture',1,'dispatched') ON CONFLICT DO NOTHING`, id, p.ProjectID, p.UserID, key)
	if err == nil {
		_, err = x.pool.Exec(ctx, `INSERT INTO flows.script_batch(batch_id,project_id,name,caller_module,business_ref,language,script_sha256,target_count,metadata)
		    VALUES($1,$2,$3,$4,$5,'python','fixture',$6,'{}') ON CONFLICT DO NOTHING`, id, p.ProjectID, request.Name, module, request.BusinessRef, len(request.Targets))
	}
	if err == nil {
		x.requests[id] = request
	}
	return fl.ScriptBatchSummary{BatchId: id, DispatchState: "dispatched"}, err
}

func (x *engineeringFixture) ReadScriptBatch(ctx context.Context, p iam.Principal, id uuid.UUID, cursor string, limit int) (fl.ScriptBatchDetail, error) {
	if x.live != nil {
		return x.live.ReadScriptBatch(ctx, p, id, cursor, limit)
	}
	request, ok := x.requests[id]
	if !ok {
		return fl.ScriptBatchDetail{}, iam.Missing
	}
	end := time.Now().UTC()
	detail := fl.ScriptBatchDetail{Summary: fl.ScriptBatchSummary{DispatchState: "dispatched"},
		Execution: &fl.WorkbenchExecutionSummary{NativeState: "SUCCESS", EndedAt: &end}, Progress: &fl.WorkbenchBatchPage{}}
	detail.Progress.Counts.Completed = len(request.Targets)
	for _, node := range request.Targets {
		input := *node.Input
		data := map[string]any{"asset_id": node.AssetId.String()}
		if *request.ResultSchemaVersion == "fabric.ztp.management.v1" {
			data["management_mac"] = input["management_mac"]
		} else {
			data["status"], data["nos_version"], data["manufacturer"] = "success", "5.16.0", "NVIDIA"
			data["observed_at"] = time.Now().UTC().Add(-time.Millisecond)
			data["configuration"] = input["expected_configuration"]
			data["command_execution"] = map[string]any{
				"status": "success", "started_at": end.Add(-time.Second), "ended_at": end,
				"steps": [][]int{{0, 20, 0}},
			}
			if value, ok := input["expected_serial"]; ok {
				data["serial_number"] = value
			}
		}
		detail.Progress.Items = append(detail.Progress.Items, fl.WorkbenchBatchTarget{TargetId: node.AssetId.String(), Status: "success", Completed: true, EndedAt: &end, ScriptOutput: &fl.ScriptBatchOutput{SchemaVersion: *request.ResultSchemaVersion, Data: data}})
	}
	return detail, nil
}

func (j *collectedJobs) launchConfiguration(ctx context.Context, p iam.Principal, key string, in fl.AutoJobLaunch) (fl.KeelExecution, error) {
	if in.ConfigArtifactId == nil {
		return fl.KeelExecution{}, iam.Invalid
	}
	if j.validator != nil {
		if e := j.validator(ctx, p, "fabric", *in.ConfigArtifactId, key, in); e != nil {
			return fl.KeelExecution{}, e
		}
	}
	id := uuid.New()
	_, e := j.pool.Exec(ctx, `INSERT INTO flows.execution(keel_execution_id,project_id,initiated_by,task_key,namespace,flow_id,flow_revision,binding_revision,idempotency_key,request_hash,request,status)VALUES($1,$2,$3,$4,'fixture','fixture_configure',1,1,$5,'fixture',$6,'success')`, id, j.project, j.user, in.TaskKey, key, in)
	if e != nil {
		return fl.KeelExecution{}, e
	}
	targets := []any{}
	for _, raw := range in.Parameters["targets"].([]any) {
		target := raw.(map[string]any)
		targets = append(targets, map[string]any{"asset_id": target["asset_id"], "status": "success", "observed_at": time.Now().UTC().Add(-time.Millisecond), "nos_version": "5.16.0", "manufacturer": "NVIDIA", "serial_number": target["expected_serial"], "configuration": target["expected_configuration"]})
	}
	outputs := map[string]any{"schema_version": "fabric.configuration.output.v1", "targets": targets}
	valid := true
	_, e = j.pool.Exec(ctx, `UPDATE flows.execution SET outputs=$2,result_valid=true WHERE keel_execution_id=$1`, id, outputs)
	return fl.KeelExecution{KeelExecutionId: id, TaskKey: in.TaskKey, Status: "success", NativeState: "SUCCESS", ResultValid: &valid, Outputs: &outputs}, e
}
