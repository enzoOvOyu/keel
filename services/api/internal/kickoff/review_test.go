package kickoff

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/cmdb"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ingestion"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/project"
)

func TestReviewCommitTransaction(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("isolated PostgreSQL required")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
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
	tenant, user, projectID, importID, source, chunk, candidate := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	token := iam.Random()
	exec(`INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1,'P4 review',$2)`, tenant, tenant.String())
	exec(`INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1,$2,'Engineering reviewer','')`, user, user.String())
	exec(`INSERT INTO iam.membership(tenant_id,user_id) VALUES($1,$2)`, tenant, user)
	exec(`INSERT INTO project.project(project_id,tenant_id,code,name,owner_user_id) VALUES($1,$2,'p4','P4 Engineering Lab',$3)`, projectID, tenant, user)
	exec(`INSERT INTO project.member(member_id,project_id,user_id,invited_by) VALUES($1,$2,$3,$3)`, uuid.New(), projectID, user)
	exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id,project_id) SELECT $1,$2,role_id,$3,$4 FROM iam.role WHERE protected AND name='DL'`, uuid.New(), user, tenant, projectID)
	exec(`INSERT INTO iam.session(session_id,user_id,token_hash,csrf_token,tenant_id,project_id,expires_at) VALUES($1,$2,$3,'test',$4,$5,now()+interval '1 hour')`, uuid.New(), user, iam.Digest(token), tenant, projectID)
	identity := &iam.Service{Pool: pool}
	projects := &project.Service{IAM: identity}
	cmdbService := &cmdb.Service{IAM: identity, Projects: projects}
	svc := &Service{IAM: identity, Projects: projects, CMDB: cmdbService}
	worker := &jobs.Worker{Pool: pool, Concurrency: 1, Lease: 30 * time.Second, Handlers: map[string]jobs.Handler{"import": svc.HandleImport}}
	svc.Worker = worker
	identity.RegisterExtra = func(m *http.ServeMux) { projects.Register(m); svc.Register(m); cmdbService.Register(m) }
	mux := http.NewServeMux()
	identity.Register(mux)
	go worker.Run(ctx)
	call := func(method, path string, body any, key string, status int) map[string]any {
		t.Helper()
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "http://keel.test/api/v1"+path, bytes.NewReader(raw))
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: token})
		r.Header.Set("X-CSRF-Token", "test")
		r.Header.Set("Idempotency-Key", key)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s = %d want %d: %s", method, path, w.Code, status, w.Body.String())
		}
		var out map[string]any
		if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
			t.Fatal(e)
		}
		return out
	}
	versions := map[string]any{"project_revision": 1, "mapping_revision_ids": []any{}, "schema_version": "1.0.0", "rule_pack_revision": "kickoff-normalize-v1", "knowledge_pack_revision_id": nil, "base_cmdb_revision_id": nil}
	exec(`INSERT INTO kickoff.source_document(source_document_id,tenant_id,project_id,created_by,filename,mime_type,size_bytes,checksum,object_key,scan_state) VALUES($1::uuid,$2,$3,$4,'bom.csv','text/csv',50,'test-source-hash',$1::text,'scan_passed')`, source, tenant, projectID, user)
	exec(`INSERT INTO kickoff.import_job(import_id,tenant_id,project_id,created_by,display_name,mode,state,versions) VALUES($1,$2,$3,$4,'GPU cluster BOM','initial','awaiting_review',$5)`, importID, tenant, projectID, user, marsh(versions))
	exec(`INSERT INTO kickoff.import_file(import_id,source_document_id,tenant_id,project_id,state) VALUES($1,$2,$3,$4,'succeeded')`, importID, source, tenant, projectID)
	exec(`INSERT INTO kickoff.chunk_run(chunk_id,import_id,source_document_id,stage,state,normalization_revision,row_start,row_count) VALUES($1,$2,$3,'normalize','succeeded','1',0,1)`, chunk, importID, source)
	normalized := normalize(ingestion.Row{Headers: []string{"name", "asset_type"}, Cells: []ingestion.Cell{{Raw: "gpu-node-01", Locator: map[string]any{"kind": "csv", "row": 2}}, {Raw: "server", Locator: map[string]any{"kind": "csv", "row": 2}}}}, candidate, nil, "asset_inventory")
	normalized.Content["attributes"].(map[string]any)["model_name"] = "Uncatalogued planning server"
	normalized.Content["attributes"].(map[string]any)["rack_name"] = "source-rack-01"
	normalized.Content["attributes"].(map[string]any)["u_start"] = float64(12)
	normalized.Content["attributes"].(map[string]any)["u_height"] = float64(2)

	for _, ev := range normalized.Evidence {
		exec(`INSERT INTO kickoff.evidence(evidence_id,import_id,source_document_id,locator,raw_value,normalized_value,normalization_rule_revision) VALUES($1,$2,$3,$4,$5,$6,'kickoff-normalize-v1')`, ev.ID, importID, source, marsh(ev.Locator), marsh(ev.Raw), marsh(ev.Normalized))
	}
	exec(`INSERT INTO kickoff.candidate(candidate_id,import_id,source_document_id,chunk_id,review_state,content,issue_type) VALUES($1,$2,$3,$4,'suggested',$5,'normalized')`, candidate, importID, source, chunk, marsh(normalized.Content))
	// Resolve through the same authenticated API used by the evidence drawer.
	base := "/kickoff/imports/" + importID.String()
	cpath := "/kickoff/candidates/" + candidate.String()
	snapshot := call("GET", base, nil, "", 200)
	refreshInput := map[string]any{"expected_review_revision": snapshot["review_revision"]}
	refreshed := call("POST", base+"/reconcile", refreshInput, "refresh-bindings", 200)
	replay := call("POST", base+"/reconcile", refreshInput, "refresh-bindings", 200)
	if fmt.Sprint(refreshed) != fmt.Sprint(replay) || refreshed["processed"] != float64(1) || refreshed["ready"] != float64(1) {
		t.Fatal("refresh/replay failed", refreshed, replay)
	}
	call("POST", base+"/reconcile", refreshInput, "refresh-stale", 409)
	current := call("GET", cpath, nil, "", 200)
	if current["review_state"] != "suggested" || current["committed_at"] != nil {
		t.Fatal("refresh approved or committed", current)
	}
	resolved := call("POST", cpath+"/resolve", map[string]any{"expected_revision": current["revision"], "action": "create_planned", "reason": "Reviewed BOM source"}, "resolve", 200)
	if resolved["review_state"] != "suggested" || resolved["change_kind"] != "create" {
		t.Fatal(resolved)
	}

	t.Run("lightweight selection shares filters and cursor scope", func(t *testing.T) {
		extra := uuid.New()
		exec(`INSERT INTO kickoff.candidate(candidate_id,import_id,source_document_id,chunk_id,review_state,content,issue_type) SELECT $1,import_id,source_document_id,chunk_id,'needs_input',content,'MODEL_REVISION_REQUIRED' FROM kickoff.candidate WHERE candidate_id=$2`, extra, candidate)
		defer exec(`DELETE FROM kickoff.candidate WHERE candidate_id=$1`, extra)
		first := call("GET", base+"/candidate-selection?limit=1", nil, "", 200)
		items := first["items"].([]any)
		if len(items) != 1 || first["has_more"] != true {
			t.Fatal("selection pagination", first)
		}
		row := items[0].(map[string]any)
		if _, exists := row["content"]; exists {
			t.Fatal("selection leaked full payload")
		}
		next := url.QueryEscape(first["next_cursor"].(string))
		second := call("GET", base+"/candidate-selection?limit=1&cursor="+next, nil, "", 200)
		if second["has_more"] != false || second["items"].([]any)[0].(map[string]any)["candidate_id"] == row["candidate_id"] {
			t.Fatal("cursor repeated rows", second)
		}
		selection := call("GET", base+"/candidate-selection?review_lane=dependency&issue_group_id=MODEL_REVISION_REQUIRED", nil, "", 200)
		details := call("GET", base+"/candidates?review_lane=dependency&issue_group_id=MODEL_REVISION_REQUIRED", nil, "", 200)
		a, b := selection["items"].([]any), details["items"].([]any)
		if len(a) != 1 || len(b) != 1 || a[0].(map[string]any)["candidate_id"] != b[0].(map[string]any)["candidate_id"] {
			t.Fatal("filter mismatch", selection, details)
		}
		empty := call("GET", base+"/candidate-selection?review_lane=dependency&review_state=suggested", nil, "", 200)
		if len(empty["items"].([]any)) != 0 {
			t.Fatal("filters are not AND-combined", empty)
		}
	})
	if fixture := os.Getenv("KICKOFF_P4_UI_FIXTURE"); fixture != "" {
		listener, e := net.Listen("tcp", "127.0.0.1:18082")
		if e != nil {
			t.Fatal(e)
		}
		server := &http.Server{Handler: mux}
		go server.Serve(listener)
		defer server.Close()
		raw, _ := json.Marshal(map[string]any{"token": token, "csrf": "test", "project": projectID, "import_id": importID, "candidate_id": candidate})
		if e = os.WriteFile(fixture, raw, 0600); e != nil {
			t.Fatal(e)
		}
		t.Log("P4 browser fixture ready")
		for n := 0; n < 1800; n++ {
			if _, e = os.Stat(fixture + ".done"); e == nil {
				if os.Getenv("KICKOFF_P4_UI_CONTINUE") == "1" {
					break
				}
				return
			}
			time.Sleep(time.Second)
		}
		if _, e = os.Stat(fixture + ".done"); e != nil {
			t.Fatal("browser fixture timeout")
		}
		resolved = call("GET", cpath, nil, "", 200)
	}
	batch := map[string]any{"import_id": importID, "items": []any{map[string]any{"candidate_id": candidate, "expected_revision": resolved["revision"]}}, "reason": "Approve planning creation and project association"}
	approved := call("POST", "/kickoff/reviews/bulk-confirm", batch, "approve", 200)
	again := call("POST", "/kickoff/reviews/bulk-confirm", batch, "approve", 200)
	if fmt.Sprint(approved) != fmt.Sprint(again) {
		t.Fatal("approval replay changed")
	}
	call("POST", "/kickoff/reviews/bulk-confirm", batch, "stale-approve", 409)
	job := call("GET", base, nil, "", 200)
	beforeAccepted := call("GET", cpath, nil, "", 200)
	untouched := call("POST", base+"/reconcile", map[string]any{"expected_review_revision": job["review_revision"]}, "refresh-approved", 200)
	afterAccepted := call("GET", cpath, nil, "", 200)
	if untouched["processed"] != float64(0) || fmt.Sprint(beforeAccepted) != fmt.Sprint(afterAccepted) {
		t.Fatal("refresh altered accepted candidate")
	}

	request := func(j map[string]any) map[string]any {
		return map[string]any{"expected_revision": j["revision"], "review_revision": j["review_revision"], "base_cmdb_revision_id": j["versions"].(map[string]any)["base_cmdb_revision_id"], "chunk_ids": []uuid.UUID{chunk}}
	}
	wait := func(state string) map[string]any {
		t.Helper()
		for n := 0; n < 100; n++ {
			j := call("GET", base, nil, "", 200)
			if j["state"] == state {
				return j
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("did not reach %s", state)
		return nil
	}
	// Inject failure at the end of the dependency transaction, after CMDB writes.
	exec(`ALTER TABLE kickoff.change_set ADD CONSTRAINT p4_injected_failure CHECK(false) NOT VALID`)
	call("POST", base+"/commit", request(job), "commit-fault", 202)
	job = wait("partially_committed")
	var count int
	if e = pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.ci WHERE tenant_id=$1`, tenant).Scan(&count); e != nil || count != 0 {
		t.Fatal("partial CMDB fact leaked", count, e)
	}
	if e = pool.QueryRow(ctx, `SELECT count(*) FROM kickoff.candidate WHERE import_id=$1 AND committed_at IS NOT NULL`, importID).Scan(&count); e != nil || count != 0 {
		t.Fatal("review consumed on failure", count, e)
	}
	exec(`ALTER TABLE kickoff.change_set DROP CONSTRAINT p4_injected_failure`)
	reference := uuid.New()
	exec(`INSERT INTO kickoff.candidate(candidate_id,import_id,source_document_id,chunk_id,review_state,content,issue_type)
 VALUES($1,$2,$3,$4,'needs_input','{"entity_type":"engineering_evidence","attributes":{"source_note":"Cable total"}}','SOURCE_CONTEXT_REFERENCE')`, reference, importID, source, chunk)
	retry := request(job)
	call("POST", base+"/commit", retry, "commit-retry", 202)
	job = wait("completed")
	keptReference := call("GET", "/kickoff/candidates/"+reference.String(), nil, "", 200)
	if job["counts"].(map[string]any)["unresolved"] != float64(0) || keptReference["review_state"] != "needs_input" || keptReference["committed_at"] != nil {
		t.Fatal("reference blocked completion or was written as a fact", job, keptReference)
	}
	exec(`DELETE FROM kickoff.candidate WHERE candidate_id=$1`, reference)
	// A retained connection candidate supplies port names without creating facts.
	sourcePortProof, sourceLink, sourceLinkChunk := uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO kickoff.evidence(evidence_id,import_id,source_document_id,locator,raw_value,normalized_value,normalization_rule_revision) VALUES($1,$2,$3,'{"kind":"csv","row":3,"column":"B"}','"eth0"','"eth0"','fixture-port')`, sourcePortProof, importID, source)
	exec(`INSERT INTO kickoff.chunk_run(chunk_id,import_id,source_document_id,stage,state,normalization_revision,row_start,row_count) VALUES($1,$2,$3,'normalize','succeeded','1',2,1)`, sourceLinkChunk, importID, source)
	linkContent := map[string]any{}
	for key, value := range normalized.Content {
		linkContent[key] = value
	}
	linkContent["candidate_id"] = sourceLink
	linkContent["entity_type"] = "physical_connection"
	linkContent["attributes"] = map[string]any{"endpoint_a_device": "gpu-node-01", "endpoint_a_port": "eth0", "endpoint_b_device": "peer-device", "endpoint_b_port": "p1"}
	linkContent["field_evidence"] = []map[string]any{{"field_path": "endpoint_a_port", "project_evidence_ref": sourcePortProof, "source_kind": "project_file", "raw_value": "eth0", "normalized_value": "eth0", "resolved_locator": map[string]any{"kind": "csv", "row": 3, "column": "B"}, "resolution_rule_ref": "fixture-port"}}
	exec(`INSERT INTO kickoff.candidate(candidate_id,import_id,source_document_id,chunk_id,review_state,content,issue_type) VALUES($1,$2,$3,$4,'needs_input',$5,'CONNECTION_ENDPOINTS_REQUIRED')`, sourceLink, importID, source, sourceLinkChunk, marsh(linkContent))
	// P5 reuses the real committed asset, exact capture and domain checks.
	committedCandidate := call("GET", cpath, nil, "", 200)
	p5Asset := committedCandidate["result_ci_id"]
	scenarioPath := "/kickoff/scenarios/topology?project_id=" + projectID.String()
	initial := call("GET", scenarioPath, nil, "", 200)
	patch := map[string]any{"expected_revision": initial["revision"], "preparation": map[string]any{"scenario_key": "topology", "asset_ids": []any{p5Asset}, "view_scope": []string{"global", "rack_detail", "physical_cabling"}}}
	draft := call("PATCH", scenarioPath, patch, "p5-draft", 200)
	call("PATCH", scenarioPath, patch, "p5-stale", 409)
	pinned := call("POST", "/cmdb/revisions", map[string]any{"project_id": projectID, "asset_ids": []any{p5Asset}, "valid_at": time.Now().UTC(), "source_revision_ids": []string{draft["scenario_revision_id"].(string)}}, "p5-pin", 201)
	manifest := pinned["data"].(map[string]any)
	ref := manifest["cmdb_revision"].(map[string]any)["revision_id"]
	if _, err := cmdbService.CheckTopologyPreparation(ctx, iam.Principal{UserID: user, TenantID: &tenant}, uuid.MustParse(ref.(string)), []uuid.UUID{uuid.MustParse(p5Asset.(string))}, []string{"global", "rack_detail", "physical_cabling"}); err != nil {
		t.Fatal("P5 domain check", err)
	}
	validation := map[string]any{"expected_revision": draft["revision"], "cmdb_revision_id": ref}
	checked := call("POST", "/kickoff/scenarios/topology/validate?project_id="+projectID.String(), validation, "p5-validate", 200)
	if checked["state"] != "needs_review" || checked["blocking_count"].(float64) != 0 {
		t.Fatal("planning gaps incorrectly became global gates", checked)
	}
	summary := checked["gap_summary"].(map[string]any)
	if summary["source_available"].(float64) != 1 || summary["missing"].(float64) != 0 {
		t.Fatal("P5 source and missing values were mixed", checked)
	}
	results := call("GET", "/kickoff/scenarios/topology/readiness/results?project_id="+projectID.String()+"&readiness_id="+checked["readiness_id"].(string), nil, "", 200)
	foundSourcePort := false
	for _, raw := range results["items"].([]any) {
		result := raw.(map[string]any)
		if result["rule_id"] == "PORTS_REQUIRED" {
			context := result["preparation_context"].(map[string]any)
			ports := context["recognized_ports"].([]any)
			if len(ports) == 1 && ports[0].(map[string]any)["name"] == "eth0" {
				foundSourcePort = true
			}
		}
	}
	if foundSourcePort {
		t.Fatal("unconfirmed connection was incorrectly offered as an adoptable port", results)
	}
	if len(results["items"].([]any)) < 2 {
		t.Fatal("missing actual preparation issues", results)
	}
	call("GET", "/kickoff/scenarios/topology/preparation?project_id="+projectID.String()+"&scenario_revision_id="+draft["scenario_revision_id"].(string), nil, "", 200)
	duplicate := call("POST", "/kickoff/scenarios/topology/validate?project_id="+projectID.String(), validation, "p5-validate", 200)
	if fmt.Sprint(checked) != fmt.Sprint(duplicate) {
		t.Fatal("P5 validation replay changed")
	}
	if fixture := os.Getenv("KICKOFF_P5_UI_FIXTURE"); fixture != "" {
		listener, err := net.Listen("tcp", "127.0.0.1:18082")
		if err != nil {
			t.Fatal(err)
		}
		server := &http.Server{Handler: mux}
		go server.Serve(listener)
		defer server.Close()
		raw, _ := json.Marshal(map[string]any{"token": token, "project": projectID, "import_id": importID})
		if err = os.WriteFile(fixture, raw, 0600); err != nil {
			t.Fatal(err)
		}
		t.Log("P5 browser fixture ready")
		for n := 0; n < 180; n++ {
			if _, err = os.Stat(fixture + ".done"); err == nil {
				break
			}
			time.Sleep(time.Second)
		}
		if _, err = os.Stat(fixture + ".done"); err != nil {
			t.Fatal("P5 browser timeout")
		}
	}
	baseline := job["versions"].(map[string]any)["base_cmdb_revision_id"]
	if baseline == nil {
		t.Fatal("missing exact CMDB baseline")
	}
	call("GET", "/cmdb/revisions/"+baseline.(string), nil, "", 200)
	if _, err := pool.Exec(ctx, `UPDATE kickoff.review_decision SET reason='rewritten' WHERE import_id=$1`, importID); err == nil {
		t.Fatal("review history mutable")
	}
	if _, err := pool.Exec(ctx, `UPDATE kickoff.change_set SET results='[]' WHERE import_id=$1`, importID); err == nil {
		t.Fatal("change set mutable")
	}

	call("POST", base+"/commit", retry, "commit-retry", 202)
	if job["counts"].(map[string]any)["committed"] != float64(1) {
		t.Fatal(job)
	}
	final := call("GET", cpath, nil, "", 200)
	asset := call("GET", "/cmdb/assets/"+final["result_ci_id"].(string), nil, "", 200)
	data := asset["data"].(map[string]any)
	if data["fact_state"] != "planned" || len(data["project_assignments"].([]any)) != 1 {
		t.Fatal("wrong fact layer/assignment", data)
	}
	if e = pool.QueryRow(ctx, `SELECT count(*) FROM integration.outbox_event WHERE tenant_id=$1`, tenant).Scan(&count); e != nil || count != 5 {
		t.Fatal("asset, source rack and reviewed detail events missing or duplicated", count, e)
	}
	call("POST", cpath+"/resolve", map[string]any{"expected_revision": final["revision"], "action": "create_planned", "reason": "Must not rewrite committed evidence"}, "post-commit", 409)
	// One mixed source becomes dependency groups: asset -> two ports -> P2P.
	// The same root is updated twice in one port transaction without a false stale conflict.
	importID, source, chunk = uuid.New(), uuid.New(), uuid.New()
	base = "/kickoff/imports/" + importID.String()
	exec(`INSERT INTO kickoff.source_document(source_document_id,tenant_id,project_id,created_by,filename,mime_type,size_bytes,checksum,object_key,scan_state) VALUES($1::uuid,$2,$3,$4,'engineering.csv','text/csv',100,'mixed-fixture',$1::text,'scan_passed')`, source, tenant, projectID, user)
	exec(`INSERT INTO kickoff.import_job(import_id,tenant_id,project_id,created_by,display_name,mode,state,versions) VALUES($1,$2,$3,$4,'Mixed engineering','initial','awaiting_review',$5)`, importID, tenant, projectID, user, marsh(versions))
	exec(`INSERT INTO kickoff.import_file(import_id,source_document_id,tenant_id,project_id,state) VALUES($1,$2,$3,$4,'succeeded')`, importID, source, tenant, projectID)
	exec(`INSERT INTO kickoff.chunk_run(chunk_id,import_id,source_document_id,stage,state,normalization_revision,row_start,row_count) VALUES($1,$2,$3,'normalize','succeeded','1',0,4)`, chunk, importID, source)
	addRow := func(headers, values []string) uuid.UUID {
		t.Helper()
		id := uuid.New()
		cells := []ingestion.Cell{}
		for _, value := range values {
			cells = append(cells, ingestion.Cell{Raw: value, Locator: map[string]any{"kind": "csv", "row": 2}})
		}
		n := normalize(ingestion.Row{Headers: headers, Cells: cells}, id, nil, "")
		for _, ev := range n.Evidence {
			exec(`INSERT INTO kickoff.evidence(evidence_id,import_id,source_document_id,locator,raw_value,normalized_value,normalization_rule_revision) VALUES($1,$2,$3,$4,$5,$6,'kickoff-normalize-v1')`, ev.ID, importID, source, marsh(ev.Locator), marsh(ev.Raw), marsh(ev.Normalized))
		}
		exec(`INSERT INTO kickoff.candidate(candidate_id,import_id,source_document_id,chunk_id,review_state,content,issue_type) VALUES($1,$2,$3,$4,'suggested',$5,'normalized')`, id, importID, source, chunk, marsh(n.Content))
		return id
	}
	device := addRow([]string{"name", "asset_type"}, []string{"mixed-node", "server"})
	settings := addRow([]string{"name"}, []string{"mixed-node"})
	addressProof := uuid.New()
	exec(`INSERT INTO kickoff.evidence(evidence_id,import_id,source_document_id,locator,raw_value,normalized_value,normalization_rule_revision)
 VALUES($1,$2,$3,'{"kind":"csv","row":3,"column":"B"}','"192.0.2.15"','"192.0.2.15"','fixture-address')`, addressProof, importID, source)
	exec(`UPDATE kickoff.candidate SET content=jsonb_set(jsonb_set(jsonb_set(content,'{entity_type}','"device"'),
 '{attributes,engineering}','{"network.loopback_ip":"192.0.2.15"}',true),'{field_evidence}',(content->'field_evidence')||$2::jsonb) WHERE candidate_id=$1`, settings,
		marsh([]map[string]any{{"field_path": "engineering.network.loopback_ip", "project_evidence_ref": addressProof, "source_kind": "project_file", "raw_value": "192.0.2.15", "normalized_value": "192.0.2.15", "resolved_locator": map[string]any{"kind": "csv", "row": 3, "column": "B"}, "resolution_rule_ref": "fixture-address"}}))
	port1 := addRow([]string{"name", "port_name", "port_kind", "supported_speed_bps"}, []string{"mixed-node", "eth1", "ethernet", "[100000000000]"})
	port2 := addRow([]string{"name", "port_name", "port_kind", "supported_speed_bps"}, []string{"mixed-node", "eth2", "ethernet", "[100000000000]"})
	linkID := addRow([]string{"endpoint_a", "endpoint_b"}, []string{"mixed-node/eth1", "mixed-node/eth2"})
	j := jobs.Job{ID: uuid.New(), Token: uuid.New(), TenantID: tenant, ProjectID: projectID}
	exec(`INSERT INTO kickoff.job(job_id,tenant_id,project_id,kind,idempotency_key,payload,status,lease_token,lease_until) VALUES($1::uuid,$2,$3,'import',$1::text,'{}','running',$4,now()+interval '10 minutes')`, j.ID, tenant, projectID, j.Token)
	indexTx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer indexTx.Rollback(ctx)
	if _, err = prepareSourceConnectionEvidence(ctx, indexTx, importID); err != nil {
		t.Fatal(err)
	}
	if err = indexTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var kind, issue, ownerRef, plannedAddress string
	if err = pool.QueryRow(ctx, `SELECT s.content->>'entity_type',s.issue_type,s.content#>>'{attributes,engineering,device.owner_candidate_id}',
 d.content#>>'{attributes,engineering,network.loopback_ip}' FROM kickoff.candidate s CROSS JOIN kickoff.candidate d
 WHERE s.candidate_id=$1 AND d.candidate_id=$2`, settings, device).Scan(&kind, &issue, &ownerRef, &plannedAddress); err != nil ||
		kind != "engineering_evidence" || issue != "SOURCE_CONTEXT_REFERENCE" || ownerRef != device.String() || plannedAddress != "192.0.2.15" {
		t.Fatal("cross-sheet network planning was not grouped with the device", kind, issue, ownerRef, plannedAddress, err)
	}
	if e = svc.prepareCommitGroups(ctx, j, importID); e != nil {
		t.Fatal(e)
	}
	for {
		e = svc.resolveImport(ctx, j, importID, false)
		if e == nil {
			break
		}
		if e != jobs.ErrYield {
			t.Fatal(e)
		}
		if e = pool.QueryRow(ctx, `SELECT checkpoint FROM kickoff.job WHERE job_id=$1`, j.ID).Scan(&j.Checkpoint); e != nil {
			t.Fatal(e)
		}
	}
	exec(`UPDATE kickoff.job SET status='succeeded' WHERE job_id=$1`, j.ID)
	for step, ids := range [][]uuid.UUID{{device}, {port1, port2}, {linkID}} {
		items := []any{}
		groups := map[uuid.UUID]bool{}
		for _, id := range ids {
			v := call("GET", "/kickoff/candidates/"+id.String(), nil, "", 200)
			if v["review_state"] != "suggested" {
				t.Fatalf("dependency step %d unresolved: %v", step, v)
			}
			items = append(items, map[string]any{"candidate_id": id, "expected_revision": v["revision"]})
			groups[uuid.MustParse(v["chunk_id"].(string))] = true
		}
		call("POST", "/kickoff/reviews/bulk-confirm", map[string]any{"import_id": importID, "items": items, "reason": "Reviewed typed dependency and source evidence"}, fmt.Sprintf("mixed-review-%d", step), 200)
		current := call("GET", base, nil, "", 200)
		chunks := []uuid.UUID{}
		for id := range groups {
			chunks = append(chunks, id)
		}
		call("POST", base+"/commit", map[string]any{"expected_revision": current["revision"], "review_revision": current["review_revision"], "base_cmdb_revision_id": current["versions"].(map[string]any)["base_cmdb_revision_id"], "chunk_ids": chunks}, fmt.Sprintf("mixed-commit-%d", step), 202)
		state := "partially_committed"
		if step == 2 {
			state = "completed"
		}
		wait(state)
	}
	if e = pool.QueryRow(ctx, `SELECT count(*) FROM kickoff.change_set WHERE import_id=$1`, importID).Scan(&count); e != nil || count != 3 {
		t.Fatal("dependency change sets", count, e)
	}

	t.Run("source connection adoption freezes before dependency commit", func(t *testing.T) {
		exec(`UPDATE kickoff.import_job SET state='awaiting_review' WHERE import_id=$1`, importID)
		chunk = uuid.New()
		exec(`INSERT INTO kickoff.chunk_run(chunk_id,import_id,source_document_id,stage,state,normalization_revision,row_start,row_count) VALUES($1,$2,$3,'normalize','succeeded','1',0,1)`, chunk, importID, source)
		id := addRow([]string{"endpoint_a", "endpoint_b"}, []string{"mixed-node/eth3", "mixed-node/eth4"})
		current := call("GET", "/kickoff/candidates/"+id.String(), nil, "", 200)
		task := call("POST", base+"/review-tasks", map[string]any{"items": []any{map[string]any{"candidate_id": id, "expected_revision": current["revision"]}}}, "source-task", 202)
		path := "/kickoff/review-tasks/" + task["task_id"].(string) + "/run"
		waitTask := func(state string) map[string]any {
			t.Helper()
			until := time.Now().Add(30 * time.Second)
			for time.Now().Before(until) {
				rows := call("GET", base+"/review-tasks", nil, "", 200)["items"].([]any)
				for _, row := range rows {
					v := row.(map[string]any)
					if v["task_id"] == task["task_id"] {
						if v["state"] == state {
							return v
						}
						if v["state"] == "failed" {
							t.Fatal(v)
						}
					}
				}
				time.Sleep(150 * time.Millisecond)
			}
			t.Fatal("task did not reach "+state, call("GET", base+"/chunks", nil, "", 200))
			return nil
		}
		ready := waitTask("ready")
		if ready["ready"] != float64(1) {
			t.Fatal(ready)
		}
		call("POST", path, map[string]any{"action": "accept", "reason": "Review explicit source endpoints"}, "source-freeze", 202)
		frozen := waitTask("frozen")
		if frozen["committed"] != float64(0) {
			t.Fatal("freeze wrote facts", frozen)
		}
		call("POST", path, map[string]any{"action": "commit", "reason": "Commit reviewed source endpoints"}, "source-commit", 202)
		done := waitTask("succeeded")
		if done["committed"] != float64(1) {
			t.Fatal(done)
		}
		var n int
		if e := pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.network_port_period WHERE tenant_id=$1 AND name IN('eth3','eth4') AND fact_state='planned' AND port_kind='unknown' AND cardinality(supported_speed_bps)=0`, tenant).Scan(&n); e != nil || n != 2 {
			t.Fatal("missing honest planned endpoints", n, e)
		}
		var a, b uuid.UUID
		if err := pool.QueryRow(ctx, `SELECT endpoint_a_id,endpoint_b_id FROM cmdb.physical_connection WHERE ci_id=(SELECT result_ci_id FROM kickoff.candidate WHERE candidate_id=$1)`, id).Scan(&a, &b); err != nil {
			t.Fatal(err)
		}
		call("POST", "/cmdb/connections", map[string]any{"a_termination_point_ci_id": a, "z_termination_point_ci_id": b, "connection_type": "physical", "fact_state": "observed", "valid_from": time.Now().UTC(), "source_ref": "fixture-observation"}, "unknown-is-not-observed", 422)
		replay := call("POST", path, map[string]any{"action": "commit", "reason": "Commit reviewed source endpoints"}, "source-commit", 202)
		_ = replay

		exec(`UPDATE kickoff.import_job SET state='awaiting_review' WHERE import_id=$1`, importID)
		chunk = uuid.New()
		exec(`INSERT INTO kickoff.chunk_run(chunk_id,import_id,source_document_id,stage,state,normalization_revision,row_start,row_count) VALUES($1,$2,$3,'normalize','succeeded','1',3,1)`, chunk, importID, source)
		ifaceID := addRow([]string{"name", "interface_name", "interface_kind", "network_purpose", "port_name", "ip"}, []string{"mixed-node", "eth3", "physical", "management", "eth3", "192.0.2.20/24"})
		current = call("GET", "/kickoff/candidates/"+ifaceID.String(), nil, "", 200)
		task = call("POST", base+"/review-tasks", map[string]any{"items": []any{map[string]any{"candidate_id": ifaceID, "expected_revision": current["revision"]}}}, "interface-task", 202)
		path = "/kickoff/review-tasks/" + task["task_id"].(string) + "/run"
		waitTask("ready")
		call("POST", path, map[string]any{"action": "accept", "reason": "Confirm explicit interface row"}, "interface-freeze", 202)
		waitTask("frozen")
		call("POST", path, map[string]any{"action": "commit", "reason": "Commit confirmed interface and address"}, "interface-commit", 202)
		waitTask("succeeded")
		var port uuid.UUID
		var address string
		if err := pool.QueryRow(ctx, `SELECT i.port_id,a.attributes#>>'{reviewed_import,engineering,management_ip}'
 FROM cmdb.network_interface_period i JOIN cmdb.asset a ON a.tenant_id=i.tenant_id AND a.ci_id=i.owner_asset_id
 WHERE i.tenant_id=$1 AND i.name='eth3' AND i.network_purpose='management' AND i.fact_state='planned'`, tenant).Scan(&port, &address); err != nil || port != a || address != "192.0.2.20/24" {
			t.Fatalf("explicit interface did not bind to a captured port and retain its address: %s %s %v", port, address, err)
		}
	})

	t.Run("naming inference confirmation then freeze and commit", func(t *testing.T) {
		exec(`UPDATE kickoff.import_job SET state='awaiting_review' WHERE import_id=$1`, importID)
		chunk = uuid.New()
		exec(`INSERT INTO kickoff.chunk_run(chunk_id,import_id,source_document_id,stage,state,normalization_revision,row_start,row_count) VALUES($1,$2,$3,'normalize','succeeded','1',0,1)`, chunk, importID, source)
		id := addRow([]string{"display_name", "asset_type"}, []string{"site-a07u18-server", "server"})
		proposals := marsh([]map[string]any{{"field_path": "rack_name", "value": "a07", "source_value": "site-a07u18-server", "rule_ref": "fixture-rule", "description": "rack naming convention", "evidence_ref": uuid.New()}, {"field_path": "u_start", "value": 18, "source_value": "site-a07u18-server", "rule_ref": "fixture-rule", "description": "U naming convention", "evidence_ref": uuid.New()}})
		exec(`UPDATE kickoff.candidate SET content=jsonb_set(content,'{attributes,inference_proposals}',$2::jsonb) WHERE candidate_id=$1`, id, proposals)
		current := call("GET", "/kickoff/candidates/"+id.String(), nil, "", 200)
		task := call("POST", base+"/review-tasks", map[string]any{"items": []any{map[string]any{"candidate_id": id, "expected_revision": current["revision"]}}}, "naming-task", 202)
		path := "/kickoff/review-tasks/" + task["task_id"].(string) + "/run"
		waitTask := func(state string) map[string]any {
			t.Helper()
			until := time.Now().Add(30 * time.Second)
			for time.Now().Before(until) {
				rows := call("GET", base+"/review-tasks", nil, "", 200)["items"].([]any)
				for _, row := range rows {
					v := row.(map[string]any)
					if v["task_id"] == task["task_id"] {
						if v["state"] == state {
							return v
						}
						if v["state"] == "failed" {
							t.Fatal(v)
						}
					}
				}
				time.Sleep(150 * time.Millisecond)
			}
			t.Fatal("task did not reach "+state, call("GET", base+"/chunks", nil, "", 200))
			return nil
		}
		ready := waitTask("ready")
		if ready["inference_count"] != float64(1) || ready["ready"] != float64(0) {
			t.Fatal("inference must be confirmed", ready)
		}
		call("POST", path, map[string]any{"action": "confirm_inferences", "reason": "Confirm document naming convention"}, "naming-confirm", 202)
		ready = waitTask("ready")
		if ready["inference_count"] != float64(0) || ready["ready"] != float64(1) || ready["committed"] != float64(0) {
			t.Fatal("confirmation is not adoption", ready)
		}
		call("POST", path, map[string]any{"action": "accept", "reason": "Freeze reviewed naming evidence"}, "naming-accept", 202)
		frozen := waitTask("frozen")
		if frozen["processed"] != float64(1) {
			t.Fatal("progress counted previous confirmation", frozen)
		}
		call("POST", path, map[string]any{"action": "commit", "reason": "Commit reviewed named device"}, "naming-commit", 202)
		done := waitTask("succeeded")
		if done["committed"] != float64(1) {
			t.Fatal(done)
		}
		var rack string
		var u int
		if err := pool.QueryRow(ctx, `SELECT a.attributes->'reviewed_import'->>'rack_name',(a.attributes->'reviewed_import'->>'u_start')::int FROM cmdb.asset a JOIN kickoff.candidate c ON c.result_ci_id=a.ci_id WHERE c.candidate_id=$1`, id).Scan(&rack, &u); err != nil || rack != "a07" || u != 18 {
			t.Fatal("confirmed inference lost on commit", rack, u, err)
		}
	})
	t.Run("persistent topology preparation", func(t *testing.T) {
		path := "/kickoff/scenarios/topology/preparation-tasks?project_id=" + projectID.String()
		created := call("POST", path, map[string]any{"view_scope": []string{"global", "physical_cabling"}}, "background-topology", 202)
		until := time.Now().Add(30 * time.Second)
		for time.Now().Before(until) {
			rows := call("GET", path, nil, "", 200)["items"].([]any)
			for _, raw := range rows {
				v := raw.(map[string]any)
				if v["task_id"] == created["task_id"] {
					if v["state"] == "failed" {
						t.Fatal(v)
					}
					if v["state"] == "succeeded" {
						if v["cmdb_revision_id"] == nil || v["readiness_id"] == nil {
							t.Fatal(v)
						}
						return
					}
				}
			}
			time.Sleep(150 * time.Millisecond)
		}
		t.Fatal("background preparation did not complete")
	})

	t.Run("rack summary retains evidence and only expands uncovered members", func(t *testing.T) {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		insert := func(kind string, attrs map[string]any) uuid.UUID {
			t.Helper()
			id := uuid.New()
			content := map[string]any{"candidate_id": id, "entity_type": kind, "attributes": attrs, "field_evidence": normalized.Content["field_evidence"]}
			if _, err := tx.Exec(ctx, `INSERT INTO kickoff.candidate(candidate_id,import_id,source_document_id,chunk_id,review_state,content,issue_type) VALUES($1,$2,$3,$4,'suggested',$5,'normalized')`,
				id, importID, source, chunk, marsh(content)); err != nil {
				t.Fatal(err)
			}
			return id
		}
		insert("device", map[string]any{"display_name": "rack-member-a", "rack_name": "A01", "u_start": 1, "u_height": 10, "mounting_face": "front"})
		insert("device", map[string]any{"display_name": "rack-member-b", "rack_name": "A01", "u_start": 11, "u_height": 10, "mounting_face": "front"})
		covered := insert("rack_placement", map[string]any{"rack_name": "A01", "engineering": map[string]any{"location.original_label": "rack-member-a: U1–U10\nrack-member-b: U11–U20"}})
		uncovered := insert("rack_placement", map[string]any{"rack_name": "A01", "engineering": map[string]any{"location.device_u_assignments": "rack-member-a: U2–U11\nrack-member-c: U21–U30"}})
		for i := 0; i < 2; i++ {
			if err := reconcileRackSummaries(ctx, tx, importID); err != nil {
				t.Fatal(err)
			}
		}
		var references, derived int
		err = tx.QueryRow(ctx, `SELECT
 count(*) FILTER (WHERE candidate_id IN ($1,$2) AND issue_type='SOURCE_CONTEXT_REFERENCE' AND jsonb_array_length(content->'field_evidence')>0),
 count(*) FILTER (WHERE candidate_id IN ($3,$4) AND content->>'entity_type'='rack_placement')
 FROM kickoff.candidate WHERE import_id=$5`, covered, uncovered,
			uuid.NewSHA1(uncovered, []byte("rack-summary:rack-member-a")), uuid.NewSHA1(uncovered, []byte("rack-summary:rack-member-c")), importID).Scan(&references, &derived)
		if err != nil || references != 2 || derived != 2 {
			t.Fatalf("expected two references and two uncovered placements, got %d / %d (%v)", references, derived, err)
		}
		var coveredDuplicates int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM kickoff.candidate WHERE candidate_id=ANY($1::uuid[])`, []uuid.UUID{
			uuid.NewSHA1(covered, []byte("rack-summary:rack-member-a")), uuid.NewSHA1(covered, []byte("rack-summary:rack-member-b")),
		}).Scan(&coveredDuplicates); err != nil || coveredDuplicates != 0 {
			t.Fatal("covered positions became duplicate candidates", coveredDuplicates, err)
		}
	})

	t.Run("reference cleanup keeps source and facts", func(t *testing.T) {
		ref := uuid.New()
		exec(`UPDATE kickoff.import_job SET state='awaiting_review',equipment_profiles=ARRAY['h200','b300'] WHERE import_id=$1`, importID)
		exec(`INSERT INTO kickoff.candidate(candidate_id,import_id,source_document_id,chunk_id,review_state,content,issue_type) SELECT $1,$3,$4,$5,'needs_input',jsonb_set(content,'{entity_type}','"engineering_evidence"'),'SOURCE_CONTEXT_REFERENCE' FROM kickoff.candidate WHERE candidate_id=$2`, ref, candidate, importID, source, chunk)
		before := call("GET", base, nil, "", 200)
		if len(before["equipment_profiles"].([]any)) != 2 {
			t.Fatal("import context missing", before)
		}
		var factsBefore int
		if e := pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.asset WHERE tenant_id=$1`, tenant).Scan(&factsBefore); e != nil {
			t.Fatal(e)
		}
		created := call("POST", base+"/review-tasks", map[string]any{"action": "reject", "filters": map[string]any{"review_lane": "reference"}}, "ignore-reference", 202)
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			tasks := call("GET", base+"/review-tasks", nil, "", 200)["items"].([]any)
			for _, raw := range tasks {
				task := raw.(map[string]any)
				if task["task_id"] != created["task_id"] {
					continue
				}
				if task["state"] == "failed" {
					t.Fatal(task)
				}
				if task["state"] == "succeeded" {
					v := call("GET", "/kickoff/candidates/"+ref.String(), nil, "", 200)
					if v["review_state"] != "rejected" || v["committed_at"] != nil || task["processed"] != float64(2) {
						t.Fatal("ignore did not preserve candidate", v, task)
					}
					var factsAfter int
					if e := pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.asset WHERE tenant_id=$1`, tenant).Scan(&factsAfter); e != nil || factsBefore != factsAfter {
						t.Fatal("ignore changed engineering facts", e)
					}
					return
				}
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatal("ignore worker did not finish")
	})

	t.Run("commit window queues selected owners before cables", func(t *testing.T) {
		importID, taskID, jobID := uuid.New(), uuid.New(), uuid.New()
		ownerChunk := uuid.New()
		exec(`INSERT INTO kickoff.import_job(import_id,tenant_id,project_id,created_by,display_name,mode,state,versions) VALUES($1,$2,$3,$4,'Commit window','initial','awaiting_review',$5)`,
			importID, tenant, projectID, user, marsh(versions))
		exec(`INSERT INTO kickoff.job(job_id,tenant_id,project_id,kind,idempotency_key,payload,status) VALUES($1::uuid,$2,$3,'import',$1::text,'{}','succeeded')`, jobID, tenant, projectID)
		exec(`INSERT INTO kickoff.review_task(task_id,import_id,actor_id,worker_job_id,state,action) VALUES($1,$2,$3,$4,'frozen','accept')`, taskID, importID, user, jobID)
		exec(`INSERT INTO kickoff.chunk_run(chunk_id,import_id,source_document_id,stage,state,normalization_revision,row_start,row_count)
SELECT CASE WHEN n=201 THEN $3 ELSE gen_random_uuid() END,$1,$2,'commit','succeeded','window',n,1 FROM generate_series(1,201) n`, importID, source, ownerChunk)
		exec(`INSERT INTO kickoff.candidate(candidate_id,import_id,source_document_id,chunk_id,review_state,content,issue_type)
SELECT gen_random_uuid(),$1,$2,chunk_id,'accepted',jsonb_build_object('entity_type',CASE WHEN chunk_id=$3 THEN 'device' ELSE 'physical_connection' END),'ready_to_create'
FROM kickoff.chunk_run WHERE import_id=$1`, importID, source, ownerChunk)
		exec(`INSERT INTO kickoff.review_task_item(task_id,candidate_id,candidate_revision,state) SELECT $2,candidate_id,revision,'done' FROM kickoff.candidate WHERE import_id=$1`, importID, taskID)
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		principal := &iam.Principal{UserID: user, TenantID: &tenant}
		r := httptest.NewRequest("POST", "http://keel.test/adopt", nil).WithContext(iam.WithPrincipal(ctx, principal))
		queued, err := svc.queueTaskCommit(r, tx, taskID, importID, projectID, nil)
		if err != nil || !queued {
			t.Fatal(queued, err)
		}
		var ownerState string
		if err = tx.QueryRow(ctx, `SELECT commit_state FROM kickoff.chunk_run WHERE chunk_id=$1`, ownerChunk).Scan(&ownerState); err != nil || ownerState != "queued" {
			t.Fatalf("owner left outside the first commit window: %s, %v", ownerState, err)
		}
		var firstChunk uuid.UUID
		err = tx.QueryRow(ctx, `SELECT (j.payload->'ordered_chunks'->>0)::uuid FROM kickoff.review_task t
 JOIN kickoff.job j ON j.job_id=t.worker_job_id WHERE t.task_id=$1`, taskID).Scan(&firstChunk)
		if err != nil || firstChunk != ownerChunk {
			t.Fatalf("commit job must start with the owner: %s, %v", firstChunk, err)
		}
	})

	t.Run("decide once per endpoint or conflicted port", func(t *testing.T) {
		imp, section, batch := uuid.New(), uuid.New(), uuid.New()
		exec(`INSERT INTO kickoff.import_job(import_id,tenant_id,project_id,created_by,display_name,mode,state,versions)
 VALUES($1,$2,$3,$4,'Independent endpoint decisions','initial','awaiting_review',$5)`, imp, tenant, projectID, user, marsh(versions))
		exec(`INSERT INTO kickoff.section(section_id,import_id,source_document_id,name,headers) VALUES($1,$2,$3,'Wiring','[]')`, section, imp, source)
		exec(`INSERT INTO kickoff.chunk_run(chunk_id,import_id,source_document_id,section_id,stage,state,normalization_revision,row_start,row_count)
 VALUES($1,$2,$3,$4,'normalize','succeeded','decisions',1,9)`, batch, imp, source, section)
		add := func(entity string, headers, values []string, attrs map[string]any) uuid.UUID {
			id := uuid.New()
			cells := make([]ingestion.Cell, len(values))
			for i, value := range values {
				cells[i] = ingestion.Cell{Raw: value, Locator: map[string]any{"kind": "csv", "row": 7, "column": i + 1}}
			}
			n := normalize(ingestion.Row{Headers: headers, Cells: cells}, id, nil, "")
			n.Content["entity_type"] = entity
			for k, v := range attrs {
				n.Content["attributes"].(map[string]any)[k] = v
			}
			for _, ev := range n.Evidence {
				exec(`INSERT INTO kickoff.evidence(evidence_id,import_id,source_document_id,locator,raw_value,normalized_value,normalization_rule_revision)
 VALUES($1,$2,$3,$4,$5,$6,'fixture')`, ev.ID, imp, source, marsh(ev.Locator), marsh(ev.Raw), marsh(ev.Normalized))
			}
			exec(`INSERT INTO kickoff.candidate(candidate_id,import_id,source_document_id,chunk_id,review_state,content,issue_type)
 VALUES($1,$2,$3,$4,'suggested',$5,'normalized')`, id, imp, source, batch, marsh(n.Content))
			return id
		}
		device := func(name string) uuid.UUID {
			return add("device", []string{"name", "asset_type"}, []string{name, "switch"}, nil)
		}
		device("review-leaf")
		owner := device("canonical-peer")
		device("alternate-peer")
		pending := add("device", []string{"name"}, []string{"unknown-type-peer"}, nil)
		link := func(aPort, b, bPort string) uuid.UUID {
			return add("physical_connection", []string{"endpoint_a", "endpoint_b"}, []string{"review-leaf/" + aPort, b + "/" + bPort}, map[string]any{
				"endpoint_a_device": "review-leaf", "endpoint_a_port": aPort, "endpoint_b_device": b, "endpoint_b_port": bPort,
			})
		}
		linked := []uuid.UUID{link("eth1", "as-printed", "eth1"), link("eth2", "as-printed", "eth2")}
		kept, rejected := link("eth3", "canonical-peer", "eth3"), link("eth3", "alternate-peer", "eth3")
		waiting := link("eth4", "unknown-type-peer", "eth4")
		path := "/kickoff/imports/" + imp.String()
		detail := call("GET", path, nil, "", 200)
		refresh := call("POST", path+"/reconcile", map[string]any{"expected_review_revision": detail["review_revision"]}, "decision-index", 200)
		call("POST", path+"/reconcile", map[string]any{"expected_review_revision": refresh["review_revision"], "cursor": refresh["next_cursor"]}, "decision-index-links", 200)
		list := call("GET", "/kickoff/review-queues?project_id="+projectID.String()+"&import_id="+imp.String()+"&review_lane=attention", nil, "", 200)
		groups := map[string]string{}
		for _, raw := range list["items"].([]any) {
			group := raw.(map[string]any)
			if group["issue_type"] != "ASSET_FIELDS_REQUIRED" && group["count"] != float64(2) {
				t.Fatal("unexpected group cardinality", group)
			}
			groups[group["issue_type"].(string)] = group["group_id"].(string)
		}
		selection := call("GET", path+"/candidate-selection?owner_query=canonical-peer", nil, "", 200)["items"].([]any)
		if len(selection) != 1 || selection[0].(map[string]any)["candidate_id"] != owner.String() {
			t.Fatal("endpoint owner search returned a different candidate", selection)
		}
		detail = call("GET", path, nil, "", 200)
		bind := map[string]any{"expected_review_revision": detail["review_revision"],
			"endpoint_owner": map[string]any{"group_id": groups[missingSourceEndpointGroup], "device_candidate_id": owner}}
		bound := call("POST", path+"/reconcile", bind, "owner-decision", 200)
		if bound["processed"] != float64(2) || bound["ready"] != float64(2) {
			t.Fatal("owner changed without validating both connections", bound)
		}
		call("POST", path+"/reconcile", bind, "owner-decision", 200)
		for _, id := range linked {
			v := call("GET", "/kickoff/candidates/"+id.String(), nil, "", 200)
			attrs := v["content"].(map[string]any)["attributes"].(map[string]any)
			if attrs["endpoint_b_device"] != "as-printed" || v["review_state"] != "suggested" || v["committed_at"] != nil {
				t.Fatal("raw evidence or review boundary was not preserved", v)
			}
		}
		keep := map[string]any{"expected_review_revision": bound["review_revision"],
			"keep_connection": map[string]any{"group_id": groups["SOURCE_PORT_MULTIPLE_PEERS"], "connection_candidate_id": kept}}
		result := call("POST", path+"/reconcile", keep, "keep-peer", 200)
		if result["ready"] != float64(1) ||
			call("GET", "/kickoff/candidates/"+rejected.String(), nil, "", 200)["review_state"] != "rejected" {
			t.Fatal("port choice did not resolve only the alternatives", result)
		}
		waitingPath := "/kickoff/candidates/" + waiting.String()
		if v := call("GET", waitingPath, nil, "", 200); v["review_lane"] != "dependency" {
			t.Fatal("known owner was shown as an unresolved identity", v)
		}
		pendingPath := "/kickoff/candidates/" + pending.String()
		pendingRow := call("GET", pendingPath, nil, "", 200)
		fields := pendingRow["content"].(map[string]any)["field_evidence"].([]any)
		proof := fields[0].(map[string]any)["project_evidence_ref"]
		call("POST", pendingPath+"/resolve", map[string]any{
			"expected_revision": pendingRow["revision"], "action": "correct", "reason": "Confirmed category",
			"corrections": []any{map[string]any{"field_path": "asset_type", "value": "switch", "evidence_refs": []any{proof}}},
		}, "correct-owner-category", 200)
		if v := call("GET", waitingPath, nil, "", 200); v["review_state"] != "suggested" || v["committed_at"] != nil {
			t.Fatal("associated connection was not revalidated after correcting the owner", v)
		}
	})

}

func TestReviewTriageSeparatesSystemWork(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	for _, tc := range []struct{ kind, issue, expected string }{
		{"unresolved", "SCENARIO_INPUT_REQUIRED", "processing"},
		{"device", "NAMING_INFERENCE_CONFIRMATION_REQUIRED", "attention"},
		{"device", "ASSET_FIELDS_REQUIRED", "reference"},
		{"physical_connection", "CONNECTION_ENDPOINTS_REQUIRED", "dependency"},
		{"material_summary", "SCENARIO_INPUT_REQUIRED", "reference"},
	} {
		content := marsh(map[string]any{"entity_type": tc.kind, "attributes": map[string]any{"endpoint_a": "leaf/1", "endpoint_b": "spine/1"}, "field_evidence": []any{"source-evidence"}})
		rules := marsh([]map[string]any{{"rule_id": tc.issue}})
		var lane string
		err = pool.QueryRow(ctx, `SELECT `+baseReviewLaneSQL+` FROM (SELECT NULL::uuid planning_generation_id,NULL::timestamptz committed_at,'needs_input'::text review_state,$1::jsonb content,$2::text issue_type,$3::jsonb rule_results) c`, content, tc.issue, rules).Scan(&lane)
		if err != nil || lane != tc.expected {
			t.Fatalf("%s: got %q want %q: %v", tc.kind, lane, tc.expected, err)
		}
	}
}
