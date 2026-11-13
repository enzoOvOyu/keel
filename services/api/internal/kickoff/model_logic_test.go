package kickoff

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/project"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ports"
)

type modelLogicAdapter struct {
	match     ports.ImportMatch
	templates map[uuid.UUID]cm.CmdbModelRevision
}

func (a *modelLogicAdapter) LookupImports(_ context.Context, _ iam.Principal, _ uuid.UUID, _ *uuid.UUID, in []ports.ImportLookup) ([]ports.ImportMatch, error) {
	out := make([]ports.ImportMatch, len(in))
	for i, v := range in {
		out[i] = a.match
		out[i].ItemID = v.ItemID
		if v.ModelRevisionID != nil {
			out[i].Models = nil
			for _, id := range a.match.Models {
				if id == *v.ModelRevisionID {
					out[i].Models = []uuid.UUID{id}
					break
				}
			}
		}
	}
	return out, nil
}
func (*modelLogicAdapter) ApplyImport(context.Context, pgx.Tx, iam.Principal, ports.ImportEvidence, ports.ImportChange) (ports.ImportResult, error) {
	panic("matching must not write CMDB")
}
func (a *modelLogicAdapter) ImportModelTemplates(context.Context, iam.Principal, []uuid.UUID) (map[uuid.UUID]cm.CmdbModelRevision, error) {
	return a.templates, nil
}

func TestEffectiveModelAndBindingDelta(t *testing.T) {
	model, other, target := uuid.New(), uuid.New(), uuid.New()
	snapshot := marsh(map[string]any{"model_revision": map[string]any{"model_revision_id": model}})
	for _, tc := range []struct {
		name              string
		candidate         reviewCandidate
		effective, change *uuid.UUID
	}{
		{"existing_snapshot", reviewCandidate{Target: &target, Enrichment: snapshot}, &model, nil},
		{"existing_no_change", reviewCandidate{Target: &target, Model: &model, Diff: []map[string]any{{"field_path": "model_revision_id", "old_value": model.String()}}}, &model, nil},
		{"new_binding", reviewCandidate{Model: &model}, &model, &model},
		{"explicit_replacement", reviewCandidate{Target: &target, Model: &other, Diff: []map[string]any{{"field_path": "model_revision_id", "old_value": &model}}}, &other, &other},
		{"no_model", reviewCandidate{}, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !sameUUID(effectiveModel(tc.candidate), tc.effective) || !sameUUID(modelBindingChange(tc.candidate), tc.change) {
				t.Fatal("effective binding confused with pending write")
			}
		})
	}
	before := reviewCandidate{Target: &target, Enrichment: snapshot, Diff: []map[string]any{{"field_path": "model_revision_id", "old_value": model.String(), "proposed_value": model.String()}}}
	after := before
	after.Model = &model
	if !samePreview(before, after) {
		t.Fatal("legacy snapshot unnecessarily requires reapproval")
	}
}

func TestModelResolutionPreservesBindingsAndSource(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("isolated PostgreSQL required")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tenant, user, project, importID, source, chunk := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1::uuid,'model logic',$1::text)`, tenant)
	exec(`INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1::uuid,$1::text,'model logic','')`, user)
	exec(`INSERT INTO project.project(project_id,tenant_id,code,name,owner_user_id) VALUES($1,$2,'model-logic','model logic',$3)`, project, tenant, user)
	exec(`INSERT INTO kickoff.source_document(source_document_id,tenant_id,project_id,created_by,filename,mime_type,size_bytes,checksum,object_key) VALUES($1::uuid,$2,$3,$4,'models.csv','text/csv',1,'fixture',$1::text)`, source, tenant, project, user)
	exec(`INSERT INTO kickoff.import_job(import_id,tenant_id,project_id,created_by,display_name,mode,state,versions) VALUES($1,$2,$3,$4,'model logic','initial','awaiting_review','{}')`, importID, tenant, project, user)
	exec(`INSERT INTO kickoff.chunk_run(chunk_id,import_id,source_document_id,stage,state,normalization_revision,row_start,row_count) VALUES($1,$2,$3,'normalize','succeeded','fixture',0,6)`, chunk, importID, source)
	model, other, asset := uuid.New(), uuid.New(), uuid.New()
	existing := cm.CmdbAsset{CiId: asset, DisplayName: "fixture-node", AssetType: "server", ModelRevisionId: &model, Revision: 1, FactState: "planned"}
	for _, tc := range []struct {
		name        string
		assets      []cm.CmdbAsset
		models      []uuid.UUID
		explicit    *uuid.UUID
		want, delta *uuid.UUID
		kind        string
	}{
		{"same_model", []cm.CmdbAsset{existing}, []uuid.UUID{model}, nil, &model, nil, "no_change"},
		{"different_auto_match_keeps_existing", []cm.CmdbAsset{existing}, []uuid.UUID{other}, nil, &model, nil, "no_change"},
		{"missing_catalog_match_keeps_existing", []cm.CmdbAsset{existing}, nil, nil, &model, nil, "no_change"},
		{"explicit_replacement", []cm.CmdbAsset{existing}, []uuid.UUID{other}, &other, &other, &other, "update"},
		{"new_device", nil, []uuid.UUID{model}, nil, &model, &model, "create"},
		{"ambiguous_model_does_not_block", nil, []uuid.UUID{model, other}, nil, nil, nil, "create"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := uuid.New()
			nodeName := "fixture-" + tc.name
			for i := range tc.assets {
				tc.assets[i].DisplayName = nodeName
			}
			attrs := map[string]any{"display_name": nodeName, "asset_type": "server", "model_name": "source-model", "rack_name": "source-rack", "u_start": 12, "u_height": 2}
			content := map[string]any{"entity_type": "device", "attributes": attrs, "field_evidence": []any{map[string]any{"project_evidence_ref": uuid.NewString()}}}
			raw := marsh(content)
			v := reviewCandidate{ID: id, ImportID: importID, SourceID: source, ChunkID: chunk, Revision: 1, State: "suggested", Content: content, Resolution: map[string]any{}}
			if tc.explicit != nil {
				v.Resolution["model_revision_id"] = tc.explicit.String()
			}
			adapter := &modelLogicAdapter{match: ports.ImportMatch{Assets: tc.assets, Models: tc.models, Assigned: map[uuid.UUID]bool{asset: true}}, templates: map[uuid.UUID]cm.CmdbModelRevision{model: {ModelRevisionId: model, RevisionLabel: "fixture-a"}, other: {ModelRevisionId: other, RevisionLabel: "fixture-b"}}}
			svc := &Service{IAM: &iam.Service{Pool: pool}, CMDB: adapter}
			vs := []reviewCandidate{v}
			if err := svc.resolveCandidates(ctx, iam.Principal{TenantID: &tenant, UserID: user}, project, nil, vs); err != nil {
				t.Fatal(err)
			}
			v = vs[0]
			if !sameUUID(v.Model, tc.want) || !sameUUID(modelBindingChange(v), tc.delta) || v.Kind != tc.kind {
				t.Fatalf("binding=%v delta=%v kind=%s", v.Model, modelBindingChange(v), v.Kind)
			}
			if !adoptableCandidate(v) {
				t.Fatal("model matching introduced an adoption gate")
			}
			if string(marsh(v.Content)) != string(raw) {
				t.Fatal("model template overwrote source attributes")
			}
			exec(`INSERT INTO kickoff.candidate(candidate_id,import_id,source_document_id,chunk_id,review_state,issue_type,content) VALUES($1,$2,$3,$4,'suggested','fixture',$5)`, id, importID, source, chunk, raw)
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if err = saveResolution(ctx, tx, v); err != nil {
				tx.Rollback(ctx)
				t.Fatal(err)
			}
			if err = tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			var stored *uuid.UUID
			var saved json.RawMessage
			if err = pool.QueryRow(ctx, `SELECT model_revision_id,content FROM kickoff.candidate WHERE candidate_id=$1`, id).Scan(&stored, &saved); err != nil {
				t.Fatal(err)
			}
			if !sameUUID(stored, tc.want) {
				t.Fatal("stored binding cannot support correct matching counts")
			}
			var decoded map[string]any
			if err = json.Unmarshal(saved, &decoded); err != nil {
				t.Fatal(err)
			}
			if string(marsh(decoded)) != string(raw) {
				t.Fatal("stored source changed")
			}
		})
	}
}

func TestModelGroupBackgroundTask(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("isolated PostgreSQL required")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	tenant, user, pr, id, source, chunk := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1::uuid,'model task',$1::text)`, tenant)
	exec(`INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1::uuid,$1::text,'model task','')`, user)
	exec(`INSERT INTO iam.membership(tenant_id,user_id) VALUES($1,$2)`, tenant, user)
	exec(`INSERT INTO project.project(project_id,tenant_id,code,name,owner_user_id) VALUES($1,$2,'model-task','model task',$3)`, pr, tenant, user)
	exec(`INSERT INTO project.member(member_id,project_id,user_id,invited_by) VALUES($1,$2,$3,$3)`, uuid.New(), pr, user)
	exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id,project_id) SELECT $1,$2,role_id,$3,$4 FROM iam.role WHERE protected AND name='DL'`, uuid.New(), user, tenant, pr)
	exec(`INSERT INTO kickoff.source_document(source_document_id,tenant_id,project_id,created_by,filename,mime_type,size_bytes,checksum,object_key) VALUES($1::uuid,$2,$3,$4,'models.csv','text/csv',1,'fixture',$1::text)`, source, tenant, pr, user)
	exec(`INSERT INTO kickoff.import_job(import_id,tenant_id,project_id,created_by,display_name,mode,state,versions) VALUES($1,$2,$3,$4,'model task','initial','awaiting_review','{}')`, id, tenant, pr, user)
	exec(`INSERT INTO kickoff.chunk_run(chunk_id,import_id,source_document_id,stage,state,normalization_revision,row_start,row_count) VALUES($1,$2,$3,'normalize','succeeded','fixture',0,502)`, chunk, id, source)
	evidence := uuid.New()
	exec(`INSERT INTO kickoff.evidence(evidence_id,import_id,source_document_id,locator,normalization_rule_revision) VALUES($1,$2,$3,'{}','fixture')`, evidence, id, source)
	model, other := uuid.New(), uuid.New()
	batch := &pgx.Batch{}
	var first, accepted, untouched uuid.UUID
	for i := 0; i < 502; i++ {
		cid := uuid.New()
		if i == 0 {
			first = cid
		}
		state, modelName := "suggested", "source-model"
		var enrichment []byte
		if i == 500 {
			accepted = cid
			state = "accepted"
			enrichment = marsh(map[string]any{"fact_state": "expected", "model_revision": map[string]any{"model_revision_id": model}})
		}
		if i == 501 {
			untouched = cid
			modelName = "other-model"
		}
		content := map[string]any{"entity_type": "device", "attributes": map[string]any{"display_name": fmt.Sprintf("task-node-%d", i), "asset_type": "server", "model_name": modelName}, "field_evidence": []any{map[string]any{"project_evidence_ref": evidence.String()}}}
		batch.Queue(`INSERT INTO kickoff.candidate(candidate_id,import_id,source_document_id,chunk_id,review_state,issue_type,content,model_enrichment) VALUES($1,$2,$3,$4,$5,'fixture',$6,$7)`, cid, id, source, chunk, state, marsh(content), enrichment)
	}
	if err = pool.SendBatch(ctx, batch).Close(); err != nil {
		t.Fatal(err)
	}
	var group string
	if err = pool.QueryRow(ctx, `SELECT `+sourceModelGroupSQL+` FROM kickoff.candidate c WHERE candidate_id=$1`, first).Scan(&group); err != nil {
		t.Fatal(err)
	}
	identity := &iam.Service{Pool: pool}
	adapter := &modelLogicAdapter{match: ports.ImportMatch{Models: []uuid.UUID{model, other}}, templates: map[uuid.UUID]cm.CmdbModelRevision{model: {ModelRevisionId: model}, other: {ModelRevisionId: other}}}
	svc := &Service{IAM: identity, Projects: &project.Service{IAM: identity}, CMDB: adapter}
	request := func(method, path string, body []byte) *http.Request {
		r := httptest.NewRequest(method, "http://keel.test/api/v1"+path, bytes.NewReader(body))
		r = r.WithContext(iam.WithPrincipal(r.Context(), &iam.Principal{UserID: user, TenantID: &tenant}))
		r.Header.Set("X-Project-ID", pr.String())
		return r
	}
	for round, chosen := range []uuid.UUID{model, other} {
		input := marsh(map[string]any{"action": "match_models", "model_revision_id": chosen, "filters": map[string]any{"issue_group_id": group}})
		key := uuid.NewString()
		create := func() map[string]any {
			t.Helper()
			r := request("POST", "/kickoff/imports/"+id.String()+"/review-tasks", input)
			r.SetPathValue("importId", id.String())
			r.Header.Set("Idempotency-Key", key)
			w := httptest.NewRecorder()
			if err := svc.createReviewTask(w, r); err != nil {
				t.Fatal(err)
			}
			if w.Code != 202 {
				t.Fatal(w.Code, w.Body.String())
			}
			var out map[string]any
			if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
			return out
		}
		task := create()
		taskID := uuid.MustParse(task["task_id"].(string))
		if task["total"] != float64(500) || task["model_group_id"] != group {
			t.Fatal("incorrect group scope", task)
		}
		if create()["task_id"] != task["task_id"] {
			t.Fatal("request retry created another task")
		}
		if round == 0 {
			// 型号组独立预约：A组运行不锁B组；同组与采用操作仍不能交错。
			var otherGroup string
			if err = pool.QueryRow(ctx, `SELECT `+sourceModelGroupSQL+` FROM kickoff.candidate c WHERE candidate_id=$1`, untouched).Scan(&otherGroup); err != nil {
				t.Fatal(err)
			}
			r := request("GET", "/kickoff/review-queues?project_id="+pr.String()+"&import_id="+id.String()+"&group_by=source_model&limit=50", nil)
			w := httptest.NewRecorder()
			if err = svc.reviewQueues(w, r); err != nil {
				t.Fatal(err)
			}
			var groups struct {
				Items []struct {
					Group  string `json:"group_id"`
					Active bool   `json:"operation_active"`
				} `json:"items"`
			}
			if err = json.Unmarshal(w.Body.Bytes(), &groups); err != nil {
				t.Fatal(err)
			}
			if len(groups.Items) != 2 {
				t.Fatal(w.Body.String())
			}
			for _, g := range groups.Items {
				if g.Active != (g.Group == group) {
					t.Fatal("unrelated model group was reserved", g)
				}
			}
			createScoped := func(body map[string]any) (*httptest.ResponseRecorder, error) {
				r := request("POST", "/kickoff/imports/"+id.String()+"/review-tasks", marsh(body))
				r.SetPathValue("importId", id.String())
				r.Header.Set("Idempotency-Key", uuid.NewString())
				w := httptest.NewRecorder()
				return w, svc.createReviewTask(w, r)
			}
			for _, body := range []map[string]any{
				{"action": "match_models", "filters": map[string]any{"issue_group_id": group}},
				{"filters": map[string]any{}},
				// 即使没有组ID，实际成员相交也不能绕过预约。
				{"action": "match_models", "items": []map[string]any{{"candidate_id": first, "expected_revision": 1}}},
			} {
				_, blocked := createScoped(body)
				if f, ok := blocked.(*iam.Failure); !ok || f.Status != 409 {
					t.Fatal("overlapping command was allowed", blocked)
				}
			}
			otherResult, err := createScoped(map[string]any{"action": "match_models", "filters": map[string]any{"issue_group_id": otherGroup}})
			if err != nil || otherResult.Code != 202 {
				t.Fatal("independent group was blocked", err, otherResult.Body.String())
			}
			var otherTask struct {
				TaskID uuid.UUID `json:"task_id"`
				Total  int       `json:"total"`
			}
			if err = json.Unmarshal(otherResult.Body.Bytes(), &otherTask); err != nil || otherTask.Total != 1 {
				t.Fatal(err, otherResult.Body.String())
			}
			cancel := request("POST", "/kickoff/review-tasks/"+otherTask.TaskID.String()+"/run", marsh(map[string]any{"action": "cancel", "reason": "cancel isolated reservation"}))
			cancel.SetPathValue("taskId", otherTask.TaskID.String())
			cancel.Header.Set("Idempotency-Key", uuid.NewString())
			if err = svc.runReviewTask(httptest.NewRecorder(), cancel); err != nil {
				t.Fatal(err)
			}
		}
		var j jobs.Job
		j.TenantID, j.ProjectID = tenant, pr
		j.Token = uuid.New()
		if err = pool.QueryRow(ctx, `SELECT w.job_id,w.payload FROM kickoff.review_task t JOIN kickoff.job w ON w.job_id=t.worker_job_id WHERE task_id=$1`, taskID).Scan(&j.ID, &j.Payload); err != nil {
			t.Fatal(err)
		}
		exec(`UPDATE kickoff.job SET status='running',lease_token=$2,lease_until=now()+interval '5 minutes' WHERE job_id=$1`, j.ID, j.Token)
		done, err := svc.reviewTaskBatch(ctx, j)
		if err != nil || done {
			t.Fatal("first batch", done, err)
		}
		var prepared int
		if err = pool.QueryRow(ctx, `SELECT prepared FROM kickoff.review_task WHERE task_id=$1`, taskID).Scan(&prepared); err != nil || prepared != 200 {
			t.Fatal(prepared, err)
		}
		// 模拟新执行者接手：配置与范围从持久payload读取，而不是依赖浏览器或旧内存。
		j.Token = uuid.New()
		exec(`UPDATE kickoff.job SET lease_token=$2 WHERE job_id=$1`, j.ID, j.Token)
		svc = &Service{IAM: identity, Projects: &project.Service{IAM: identity}, CMDB: adapter}
		for n := 0; n < 4 && !done; n++ {
			done, err = svc.reviewTaskBatch(ctx, j)
			if err != nil {
				t.Fatal(err)
			}
		}
		if !done {
			t.Fatal("task did not finish")
		}
		exec(`UPDATE kickoff.job SET status='succeeded' WHERE job_id=$1`, j.ID)
		var n int
		if err = pool.QueryRow(ctx, `SELECT count(*) FROM kickoff.candidate WHERE import_id=$1 AND model_revision_id=$2 AND resolution->>'model_revision_id'=$2::uuid::text AND review_state='suggested' AND committed_at IS NULL`, id, chosen).Scan(&n); err != nil || n != 500 {
			t.Fatalf("round %d: %d records %v", round, n, err)
		}
		if err = pool.QueryRow(ctx, `SELECT count(*) FROM kickoff.review_decision WHERE import_id=$1 AND action='correct'`, id).Scan(&n); err != nil || n != (round+1)*500 {
			t.Fatal("missing audit decisions", n, err)
		}
	}
	var unchanged bool
	if err = pool.QueryRow(ctx, `SELECT review_state='accepted' AND model_revision_id IS NULL FROM kickoff.candidate WHERE candidate_id=$1`, accepted).Scan(&unchanged); err != nil || !unchanged {
		t.Fatal("adopted candidate changed", err)
	}
	if err = pool.QueryRow(ctx, `SELECT model_revision_id IS NULL AND resolution='{}'::jsonb FROM kickoff.candidate WHERE candidate_id=$1`, untouched).Scan(&unchanged); err != nil || !unchanged {
		t.Fatal("other group changed", err)
	}
	r := request("GET", "/kickoff/review-queues?project_id="+pr.String()+"&import_id="+id.String()+"&group_by=source_model&limit=50", nil)
	w := httptest.NewRecorder()
	if err = svc.reviewQueues(w, r); err != nil {
		t.Fatal(err)
	}
	var summary struct {
		Items []struct {
			Group    string   `json:"group_id"`
			Matched  int      `json:"model_matched"`
			Type     string   `json:"asset_type"`
			Name     string   `json:"source_model_name"`
			Samples  []string `json:"sample_candidate_ids"`
			Active   bool     `json:"operation_active"`
			Editable int      `json:"editable_count"`
			Task     *struct {
				Group    string `json:"model_group_id"`
				State    string `json:"state"`
				Prepared int    `json:"prepared"`
				Total    int    `json:"total"`
			} `json:"model_task"`
		} `json:"items"`
	}
	if err = json.Unmarshal(w.Body.Bytes(), &summary); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, g := range summary.Items {
		if g.Group == group {
			found = true
			if g.Matched != 501 || g.Type != "server" || g.Name != "source-model" || len(g.Samples) != 5 || g.Active || g.Editable != 500 || g.Task == nil || g.Task.Group != group || g.Task.State != "succeeded" || g.Task.Prepared != 500 || g.Task.Total != 500 {
				t.Fatal("incorrect lightweight group summary", g)
			}
		}
	}
	if !found {
		t.Fatal("missing group")
	}
	incomplete := reviewCandidate{ID: uuid.New(), ImportID: id, State: "suggested", Revision: 1, Content: map[string]any{"entity_type": "device", "attributes": map[string]any{"asset_type": "server", "model_name": "source-model"}}, Resolution: map[string]any{"model_revision_id": model.String()}}
	incompleteRows := []reviewCandidate{incomplete}
	if err = svc.resolveCandidates(ctx, iam.Principal{TenantID: &tenant, UserID: user}, pr, nil, incompleteRows); err != nil {
		t.Fatal(err)
	}
	if !sameUUID(incompleteRows[0].Model, &model) || incompleteRows[0].State != "needs_input" {
		t.Fatal("identity gap blocked model association or was silently approved")
	}

}
