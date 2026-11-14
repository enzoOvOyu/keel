package aigateway

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
	"keel/services/api/internal/platform/egress"
	"keel/services/api/internal/platform/secretstore"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func TestScopedGateway(t *testing.T) {
	for _, protocol := range []string{"openai_chat_completions", "openai_responses"} {
		t.Run(protocol, func(t *testing.T) { testScopedGateway(t, protocol) })
	}
}
func testScopedGateway(t *testing.T, protocol string) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("isolated PostgreSQL required")
	}
	ctx := context.Background()
	pool, e := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := pool.Exec(ctx, q, args...); e != nil {
			t.Fatal(e)
		}
	}
	tenant, user, project, imp, provider, model := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1,'Gateway QA',$2)`, tenant, tenant.String())
	exec(`INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1,$2,'Gateway QA','')`, user, user.String())
	exec(`INSERT INTO iam.membership(tenant_id,user_id) VALUES($1,$2)`, tenant, user)
	exec(`INSERT INTO project.project(project_id,tenant_id,code,name,owner_user_id) VALUES($1,$2,'gateway','Synthetic gateway',$3)`, project, tenant, user)
	exec(`INSERT INTO project.member(member_id,project_id,user_id,invited_by) VALUES($1,$2,$3,$3)`, uuid.New(), project, user)
	exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id,project_id) SELECT $1,$2,role_id,$3,$4 FROM iam.role WHERE protected AND name='DL'`, uuid.New(), user, tenant, project)
	exec(`INSERT INTO kickoff.import_job(import_id,tenant_id,project_id,created_by,display_name,mode,versions) VALUES($1,$2,$3,$4,'Synthetic','initial','{"knowledge_pack_revision":null}')`, imp, tenant, project, user)
	secrets, e := secretstore.New(database.New(pool), "fixture", map[string]string{"fixture": strings.Repeat("01", 32)})
	if e != nil {
		t.Fatal(e)
	}
	ref, e := secrets.Put(ctx, secretstore.Identity{Purpose: "ai_api_key", Scope: "platform", Owner: "synthetic-gateway-" + provider.String()}, []byte("synthetic-test-key"))
	if e != nil {
		t.Fatal(e)
	}
	var calls atomic.Int32
	var fail atomic.Bool
	var textOnly atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var wire map[string]any
		json.NewDecoder(r.Body).Decode(&wire)
		if textOnly.Load() && (wire["response_format"] != nil || wire["text"] != nil) {
			http.Error(w, "synthetic JSON mode unsupported", 400)
			return
		}
		if fail.Load() {
			http.Error(w, "synthetic outage", 503)
			return
		}
		if r.Header.Get("Authorization") != "Bearer synthetic-test-key" {
			t.Error("credential mismatch")
		}
		if protocol == "openai_responses" {
			if r.URL.Path != "/v1/responses" {
				t.Error(r.URL.Path)
			}
			json.NewEncoder(w).Encode(map[string]any{"status": "completed", "output": []any{map[string]any{"type": "message", "role": "assistant", "content": []any{map[string]any{"type": "output_text", "text": `{"ok":true}`}}}}, "usage": map[string]int{"total_tokens": 21}})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]any{"content": `{"ok":true}`}}}, "usage": map[string]int{"total_tokens": 21}})
	}))
	defer srv.Close()
	exec(`INSERT INTO platform.ai_provider(provider_id,display_name,base_url,enabled,secret_ref,secret_owner,allowed_tenants,policy_reviewed,region,policy_evidence,retention_terms,training_terms,test_status,timeout_seconds,concurrency_limit) VALUES($1,'Synthetic local provider',$2,true,$3,'synthetic-gateway-'||$1::uuid::text,ARRAY[$4::uuid],true,'local','synthetic fixture','no persistence','no training','passed',2,2)`, provider, srv.URL+"/v1", ref, tenant)
	exec(`UPDATE platform.ai_provider SET protocol=$2 WHERE provider_id=$1`, provider, protocol)
	exec(`INSERT INTO platform.ai_model(model_id,provider_id,provider_model_name,context_limit,output_limit,enabled,test_status,tested_provider_revision) VALUES($1,$2,'synthetic-model',65536,128,true,'passed',1)`, model, provider)
	exec(`INSERT INTO iam.ai_policy(tenant_id,ai_processing_enabled,allowed_data_classes,per_import_budget) VALUES($1,true,'{project_evidence,canonical_rules}',20000)`, tenant)
	var previous *uuid.UUID
	pool.QueryRow(ctx, `SELECT primary_model_id FROM platform.ai_task_profile WHERE task_profile='kickoff.cross_file_resolution'`).Scan(&previous)
	exec(`UPDATE platform.ai_task_profile SET primary_model_id=$1 WHERE task_profile='kickoff.cross_file_resolution'`, model)
	defer pool.Exec(ctx, `UPDATE platform.ai_task_profile SET primary_model_id=$1 WHERE task_profile='kickoff.cross_file_resolution'`, previous)
	g := &Service{IAM: &iam.Service{Pool: pool}, Secrets: secrets, Enabled: true, Policy: egress.Policy{TrustedHosts: map[string]bool{"127.0.0.1": true}}}
	req := Request{TenantID: tenant, ProjectID: project, ImportID: imp, ActorID: user, Task: "cross_file_resolution", Prompt: "Synthetic JSON only", PromptVersion: "test-v1", SkillVersion: "test-v1", SchemaVersion: "1.0.0", Schema: json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{"ok":{"const":true}},"required":["ok"]}`), Context: json.RawMessage(`{"synthetic":true}`)}
	out, e := g.GenerateStructured(ctx, req)
	if e != nil || out.ProviderID != provider || out.ModelID != model || out.Tokens != 21 {
		t.Fatal(e, out)
	}
	var status string
	var tokens, reserved int
	pool.QueryRow(ctx, `SELECT status,tokens,reserved_tokens FROM platform.ai_usage WHERE import_id=$1`, imp).Scan(&status, &tokens, &reserved)
	if status != "succeeded" || tokens != 21 || reserved != 0 {
		t.Fatal(status, tokens, reserved)
	}
	t.Run("interactive planning uses pinned pack and persisted project mode", func(t *testing.T) {
		planning, pack := uuid.New(), uuid.New()
		exec(`INSERT INTO platform.knowledge_pack(revision_id,display_name,source_revision_ids,canonical_schema_version,rule_revision_ids,mapping_revision_ids,retrieval_config_revision,regression_dataset_revision,content_hash,state,created_by) VALUES($1,'Synthetic gateway pack','{}','1.0.0','{}','{}','test','test','test','passed',$2)`, pack, user)
		exec(`INSERT INTO kickoff.import_job(import_id,tenant_id,project_id,created_by,display_name,mode,versions,origin_mode) VALUES($1,$2,$3,$4,'Synthetic planning','initial',jsonb_build_object('knowledge_pack_revision',$5::uuid),'interactive_engineering')`, planning, tenant, project, user, pack)
		exec(`INSERT INTO kickoff.project_mode(project_id,mode,selected_by) VALUES($1,'interactive_engineering',$2)`, project, user)
		var old *uuid.UUID
		pool.QueryRow(ctx, `SELECT primary_model_id FROM platform.ai_task_profile WHERE task_profile='kickoff.interactive_engineering_plan'`).Scan(&old)
		exec(`UPDATE platform.ai_task_profile SET primary_model_id=$1 WHERE task_profile='kickoff.interactive_engineering_plan'`, model)
		defer pool.Exec(ctx, `UPDATE platform.ai_task_profile SET primary_model_id=$1 WHERE task_profile='kickoff.interactive_engineering_plan'`, old)
		planReq := req
		planReq.ImportID = planning
		planReq.PackRevision = &pack
		planReq.Task = "interactive_engineering_plan"
		if _, err := g.GenerateStructured(ctx, planReq); err != nil {
			t.Fatal("planning gateway", err)
		}
		exec(`UPDATE kickoff.import_job SET origin_mode='source_import' WHERE import_id=$1`, planning)
		before := calls.Load()
		if _, err := g.GenerateStructured(ctx, planReq); err == nil || calls.Load() != before {
			t.Fatal("source import bypassed planning scope")
		}
	})
	exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id) SELECT $1,$2,role_id FROM iam.role WHERE protected AND name='Platform Admin'`, uuid.New(), user)
	textOnly.Store(true)
	if e = g.TestModel(ctx, user, model); e != nil {
		t.Fatal("synthetic capability probe", e)
	}
	var mode string
	pool.QueryRow(ctx, `SELECT structured_output_mode FROM platform.ai_model WHERE model_id=$1`, model).Scan(&mode)
	if mode != "text" {
		t.Fatal("JSON text capability fallback missing", mode)
	}
	if _, e = g.GenerateStructured(ctx, req); e != nil {
		t.Fatal("text capability route", e)
	}
	assertBlocked := func() {
		t.Helper()
		before := calls.Load()
		_, e := g.GenerateStructured(ctx, req)
		if e == nil || calls.Load() != before {
			t.Fatal("policy bypass", e)
		}
	}
	exec(`DELETE FROM iam.ai_policy WHERE tenant_id=$1`, tenant)
	exec(`UPDATE platform.ai_provider SET policy_reviewed=false,allowed_tenants='{}',region='',policy_evidence='',retention_terms='',training_terms='' WHERE provider_id=$1`, provider)
	if _, e = g.GenerateStructured(ctx, req); e != nil {
		t.Fatal("project permission must not require tenant enrollment", e)
	}
	wrong := req
	wrong.ProjectID = uuid.New()
	before := calls.Load()
	if _, e = g.GenerateStructured(ctx, wrong); e == nil || calls.Load() != before {
		t.Fatal("scope bypass")
	}
	exec(`UPDATE platform.ai_provider SET revision=2 WHERE provider_id=$1`, provider)
	assertBlocked()
	exec(`UPDATE platform.ai_provider SET revision=1 WHERE provider_id=$1`, provider)
	var oldBudget int
	pool.QueryRow(ctx, `SELECT per_import_budget FROM platform.ai_task_profile WHERE task_profile='kickoff.cross_file_resolution'`).Scan(&oldBudget)
	exec(`UPDATE platform.ai_task_profile SET per_import_budget=16 WHERE task_profile='kickoff.cross_file_resolution'`)
	defer pool.Exec(ctx, `UPDATE platform.ai_task_profile SET per_import_budget=$1 WHERE task_profile='kickoff.cross_file_resolution'`, oldBudget)
	_, e = g.GenerateStructured(ctx, req)
	if !errors.Is(e, ErrBudget) {
		t.Fatal(e)
	}
	exec(`UPDATE platform.ai_task_profile SET per_import_budget=$1 WHERE task_profile='kickoff.cross_file_resolution'`, oldBudget)
	fail.Store(true)
	_, e = g.GenerateStructured(ctx, req)
	if e == nil {
		t.Fatal("outage accepted")
	}
	pool.QueryRow(ctx, `SELECT reserved_tokens FROM platform.ai_usage WHERE import_id=$1 AND status='failed'`, imp).Scan(&reserved)
	if reserved < 1 {
		t.Fatal("unknown failure usage escaped budget")
	}
	g.Enabled = false
	before = calls.Load()
	if _, e = g.GenerateStructured(ctx, req); !errors.Is(e, ErrDisabled) || calls.Load() != before {
		t.Fatal("disabled gateway invoked")
	}
}
