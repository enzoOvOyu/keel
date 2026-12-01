package kickoff

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/cmdb"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/project"
)

// 在独立数据库用正式领域写入/捕获验证差额，测试对象不进入开发项目。
func TestTopologyPreparationFrozenContract(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("isolated PostgreSQL required")
	}
	ctx := context.Background()
	pool, e := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, e := pool.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	tenant, user, projectID, importID, source, chunk := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	token := iam.Random()
	exec(`INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1,'preparation',$2)`, tenant, tenant.String())
	exec(`INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1,$2,'reviewer','')`, user, user.String())
	exec(`INSERT INTO iam.membership(tenant_id,user_id) VALUES($1,$2)`, tenant, user)
	exec(`INSERT INTO project.project(project_id,tenant_id,code,name,owner_user_id) VALUES($1,$2,'prep','preparation',$3)`, projectID, tenant, user)
	exec(`INSERT INTO project.member(member_id,project_id,user_id,invited_by) VALUES($1,$2,$3,$3)`, uuid.New(), projectID, user)
	exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id,project_id) SELECT $1,$2,role_id,$3,$4 FROM iam.role WHERE protected AND name='DL'`, uuid.New(), user, tenant, projectID)
	exec(`INSERT INTO iam.session(session_id,user_id,token_hash,csrf_token,tenant_id,project_id,expires_at) VALUES($1,$2,$3,'test',$4,$5,now()+interval '1 hour')`, uuid.New(), user, iam.Digest(token), tenant, projectID)
	identity := &iam.Service{Pool: pool}
	projects := &project.Service{IAM: identity}
	facts := &cmdb.Service{IAM: identity, Projects: projects}
	svc := &Service{IAM: identity, Projects: projects, CMDB: facts}
	identity.RegisterExtra = func(m *http.ServeMux) { projects.Register(m); svc.Register(m); facts.Register(m) }
	mux := http.NewServeMux()
	identity.Register(mux)
	matchRevision := "1"
	call := func(method, path string, body any, status int) map[string]any {
		t.Helper()
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "http://keel.test/api/v1"+path, bytes.NewReader(raw))
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: token})
		r.Header.Set("X-CSRF-Token", "test")
		r.Header.Set("X-Project-ID", projectID.String())
		r.Header.Set("Idempotency-Key", uuid.NewString())
		r.Header.Set("If-Match", matchRevision)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		var out map[string]any
		if e = json.Unmarshal(w.Body.Bytes(), &out); e != nil {
			t.Fatal(e)
		}
		return out
	}
	policy := call("GET", "/cmdb/authority-policy", nil, 200)["authority_policy_revision"]
	makeAsset := func(name, kind string) string {
		t.Helper()
		now := time.Now().UTC()
		body := map[string]any{"display_name": name, "asset_type": kind, "fact_state": "planned", "provenance": []any{map[string]any{"source_system": "manual", "source_revision_id": "test", "evidence_ref": "preparation:test", "observed_at": now, "received_at": now, "authority_policy_revision": policy}}}
		id := call("POST", "/cmdb/assets", body, 201)["data"].(map[string]any)["ci_id"].(string)
		call("POST", "/cmdb/ci/"+id+"/project-assignments", map[string]any{"project_id": projectID, "valid_from": now}, 201)
		return id
	}
	host := makeAsset("source-node", "server")
	rack := makeAsset("source-rack", "rack")
	cable := makeAsset("source-cable", "cable")
	portBody := map[string]any{"name": "eth0", "port_kind": "unknown", "supported_speed_bps": []int{}, "component_id": nil, "ib_port_guid": nil, "fact_state": "planned", "valid_from": time.Now().UTC(), "evidence_ref": "preparation:test"}
	matchRevision = fmt.Sprint(call("GET", "/cmdb/assets/"+host, nil, 200)["data"].(map[string]any)["revision"])
	call("POST", "/cmdb/assets/"+host+"/ports", portBody, 201)
	exec(`INSERT INTO kickoff.source_document(source_document_id,tenant_id,project_id,created_by,filename,mime_type,size_bytes,checksum,object_key) VALUES($1::uuid,$2,$3,$4,'source.csv','text/csv',1,'fixture',$1::text)`, source, tenant, projectID, user)
	exec(`INSERT INTO kickoff.import_job(import_id,tenant_id,project_id,created_by,display_name,mode,state,versions) VALUES($1,$2,$3,$4,'confirmed sources','initial','awaiting_review','{}')`, importID, tenant, projectID, user)
	exec(`INSERT INTO kickoff.chunk_run(chunk_id,import_id,source_document_id,stage,state,normalization_revision,row_start,row_count) VALUES($1,$2,$3,'normalize','succeeded','test',0,5)`, chunk, importID, source)
	proof := uuid.New()
	exec(`INSERT INTO kickoff.evidence(evidence_id,import_id,source_document_id,locator,normalization_rule_revision) VALUES($1,$2,$3,'{}','test')`, proof, importID, source)
	addCandidate := func(state, entity string, attrs map[string]any, result *uuid.UUID, committed bool) {
		t.Helper()
		var at any
		if committed {
			at = time.Now().UTC()
		}
		content := map[string]any{"entity_type": entity, "attributes": attrs, "field_evidence": []any{map[string]any{"field_path": "endpoint_a_port", "project_evidence_ref": proof, "source_kind": "project_file"}}}
		exec(`INSERT INTO kickoff.candidate(candidate_id,import_id,source_document_id,chunk_id,review_state,issue_type,content,result_ci_id,committed_at) VALUES($1,$2,$3,$4,$5,'test',$6,$7,$8)`, uuid.New(), importID, source, chunk, state, marsh(content), result, at)
	}
	existing := uuid.MustParse(host)
	addCandidate("accepted", "device", map[string]any{"display_name": "source-node", "asset_type": "server"}, &existing, true)
	pending := map[string]any{"endpoint_a_device": "source-node", "endpoint_a_port": "eth1", "endpoint_b_device": "outside", "endpoint_b_port": "p1"}
	addCandidate("accepted", "physical_connection", pending, nil, false)
	// 一个已有端口并不能证明来源端点完整；已确认且已提交来源的eth2仍需差额提示。
	committedRef := uuid.New()
	sourceAttrs := map[string]any{"endpoint_a_device": "source-node", "endpoint_a_port": "eth2", "endpoint_b_device": "outside", "endpoint_b_port": "p1"}
	addCandidate("accepted", "physical_connection", sourceAttrs, &committedRef, true)
	addCandidate("needs_input", "physical_connection", map[string]any{"endpoint_a_device": "source-node", "endpoint_a_port": "unconfirmed"}, nil, false)
	otherPlan, otherChunk := uuid.New(), uuid.New()
	exec(`INSERT INTO kickoff.import_job(import_id,tenant_id,project_id,created_by,display_name,mode,state,origin_mode,versions) VALUES($1,$2,$3,$4,'other plan','incremental','partially_committed','interactive_engineering','{}')`, otherPlan, tenant, projectID, user)
	exec(`INSERT INTO kickoff.chunk_run(chunk_id,import_id,source_document_id,stage,state,normalization_revision,row_start,row_count) VALUES($1,$2,$3,'normalize','succeeded','test',0,1)`, otherChunk, otherPlan, source)
	exec(`INSERT INTO kickoff.candidate(candidate_id,import_id,source_document_id,chunk_id,review_state,issue_type,content) VALUES($1,$2,$3,$4,'accepted','test',$5)`, uuid.New(), otherPlan, source, otherChunk, marsh(map[string]any{"entity_type": "physical_connection", "attributes": pending}))
	ids := []uuid.UUID{existing, uuid.MustParse(rack), uuid.MustParse(cable)}
	pinned := call("POST", "/cmdb/revisions", map[string]any{"project_id": projectID, "asset_ids": ids, "valid_at": time.Now().UTC(), "source_revision_ids": []string{"test"}}, 201)
	revision := uuid.MustParse(pinned["data"].(map[string]any)["cmdb_revision"].(map[string]any)["revision_id"].(string))
	principal := iam.Principal{UserID: user, TenantID: &tenant, ProjectID: &projectID}
	manifest, e := facts.ReadRevision(ctx, principal, revision)
	if e != nil {
		t.Fatal(e)
	}
	wanted := []string{"global", "network_architecture", "physical_cabling", "rack_detail"}
	issues, e := facts.CheckTopologyPreparation(ctx, principal, revision, ids, wanted)
	if e != nil {
		t.Fatal(e)
	}
	for _, issue := range issues {
		if issue.EntityRef == cable || issue.RuleId == "PORTS_REQUIRED" || len(issue.BlocksScenarios) > 0 {
			t.Fatalf("false planning gate: %+v", issue)
		}
	}
	r := httptest.NewRequest("GET", "http://keel.test", nil).WithContext(iam.WithPrincipal(ctx, &principal))
	entries, e := svc.topologyGapContexts(r, projectID, nil, revision, ids, wanted, &issues, manifest.KnownAt, nil)
	if e != nil {
		t.Fatal(e)
	}
	counts := map[string]int{}
	for _, entry := range entries {
		code := entry["rule_id"].(string)
		counts[code]++
		if code == "PORTS_REQUIRED" {
			c := entry["preparation_context"].(map[string]any)
			ports := c["recognized_ports"].([]map[string]any)
			if len(ports) != 1 || ports[0]["name"] != "eth2" {
				t.Fatalf("wrong source difference: %v", ports)
			}
		}
	}
	for _, code := range []string{"SOURCE_RECORDS_PENDING", "SOURCE_RECORDS_OUTSIDE_REVISION", "PORTS_REQUIRED", "LOCATION_PROJECTION_UNAVAILABLE", "NETWORK_PROJECTION_UNAVAILABLE", "RACK_PROJECTION_UNAVAILABLE"} {
		if counts[code] != 1 {
			t.Fatalf("%s: %v", code, counts)
		}
	}
	globalGaps, e := svc.topologySourceRecordGaps(r, projectID, nil, revision, manifest.KnownAt, []string{"global"}, nil)
	if e != nil {
		t.Fatal(e)
	}
	if len(globalGaps) != 0 {
		t.Fatalf("unselected relationship capabilities became global tasks: %v", globalGaps)
	}

	// 使用正式场景API检查：能力依赖不计入人工任务，也不造成blocked；读取与计算计数一致。
	scenarioPath := "/kickoff/scenarios/topology?project_id=" + projectID.String()
	initial := call("GET", scenarioPath, nil, 200)
	draft := call("PATCH", scenarioPath, map[string]any{"expected_revision": initial["revision"], "preparation": map[string]any{"scenario_key": "topology", "asset_ids": ids, "view_scope": wanted}}, 200)
	checked := call("POST", "/kickoff/scenarios/topology/validate?project_id="+projectID.String(), map[string]any{"expected_revision": draft["revision"], "cmdb_revision_id": revision}, 200)
	if checked["state"] != "needs_review" || checked["blocking_count"] != float64(0) || checked["unknown_count"] != float64(5) {
		t.Fatalf("incorrect readiness counts: %v", checked)
	}
	summary := checked["gap_summary"].(map[string]any)
	if summary["contract_unavailable"] != float64(3) {
		t.Fatalf("capability gaps were lost: %v", summary)
	}
	persisted := call("GET", "/kickoff/scenarios/topology/readiness?project_id="+projectID.String()+"&scenario_revision_id="+draft["scenario_revision_id"].(string), nil, 200)
	for _, key := range []string{"state", "unknown_count", "blocking_count", "warning_count"} {
		if checked[key] != persisted[key] {
			t.Fatalf("readiness drift %s: %v / %v", key, checked[key], persisted[key])
		}
	}

	// 后续入库不改变旧快照的来源建议；未确认候选不能被当成待填端口。
	addCandidate("accepted", "physical_connection", map[string]any{"endpoint_a_device": "source-node", "endpoint_a_port": "later"}, &committedRef, true)
	again := []uuid.UUID{existing}
	oldIssues, e := facts.CheckTopologyPreparation(ctx, principal, revision, again, []string{"physical_cabling"})
	if e != nil {
		t.Fatal(e)
	}
	oldEntries, e := svc.topologyGapContexts(r, projectID, nil, revision, again, []string{"physical_cabling"}, &oldIssues, manifest.KnownAt, nil)
	if e != nil {
		t.Fatal(e)
	}
	for _, entry := range oldEntries {
		if entry["rule_id"] == "PORTS_REQUIRED" {
			ports := entry["preparation_context"].(map[string]any)["recognized_ports"].([]map[string]any)
			if len(ports) != 1 || fmt.Sprint(ports[0]["name"]) != "eth2" {
				t.Fatalf("old revision changed: %v", ports)
			}
		}
	}
}
