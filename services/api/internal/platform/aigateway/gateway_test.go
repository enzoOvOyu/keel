package aigateway

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
	"keel/services/api/internal/platform/egress"
	"keel/services/api/internal/platform/secretstore"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type testSecrets struct{}

func (testSecrets) Put(context.Context, secretstore.Identity, []byte) (uuid.UUID, error) {
	return uuid.Nil, nil
}
func (testSecrets) Rotate(context.Context, uuid.UUID, secretstore.Identity) error { return nil }
func (testSecrets) Get(context.Context, uuid.UUID, secretstore.Identity) ([]byte, error) {
	return []byte("synthetic-test-key"), nil
}

type redirectedTransport struct {
	target    *url.URL
	transport http.RoundTripper
}

func (r redirectedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	u := *req.URL
	u.Scheme = r.target.Scheme
	u.Host = r.target.Host
	clone.URL = &u
	return r.transport.RoundTrip(clone)
}
func schemaForTest(t *testing.T) (map[string]any, *jsonschema.Schema) {
	t.Helper()
	schema := map[string]any{"type": "object", "properties": map[string]any{"ok": map[string]any{"type": "boolean", "const": true}}, "required": []any{"ok"}, "additionalProperties": false}
	c := jsonschema.NewCompiler()
	if e := c.AddResource("urn:test", schema); e != nil {
		t.Fatal(e)
	}
	compiled, e := c.Compile("urn:test")
	if e != nil {
		t.Fatal(e)
	}
	return schema, compiled
}
func TestProtocolValidationTimeoutAndNoTools(t *testing.T) {
	var mode atomic.Int32
	var count atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer synthetic-test-key" {
			t.Error("protocol request")
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if _, ok := body["tools"]; ok {
			t.Error("model tools exposed")
		}
		if mode.Load() == 3 {
			<-r.Context().Done()
			return
		}
		if mode.Load() == 2 && body["response_format"] != nil {
			w.WriteHeader(400)
			return
		}
		content := `{"ok":true}`
		if mode.Load() == 1 {
			content = `{"ok":true,"unapproved":1}`
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": content}, "finish_reason": "stop"}}, "usage": map[string]int{"total_tokens": 10}})
	}))
	defer server.Close()
	target, _ := url.Parse(server.URL)
	g := Gateway{Secrets: testSecrets{}, Policy: egress.Policy{}, Client: &http.Client{Transport: redirectedTransport{target, http.DefaultTransport}}}
	route := route{BaseURL: "https://provider.test/v1", Model: "synthetic", Timeout: 1}
	schema, compiled := schemaForTest(t)
	if _, tokens, e := g.call(context.Background(), route, 32, "synthetic text", schema, compiled); e != nil || tokens != 10 {
		t.Fatal("valid structured response", e)
	}
	mode.Store(1)
	if _, _, e := g.call(context.Background(), route, 32, "synthetic text", schema, compiled); !errors.Is(e, ErrOutput) {
		t.Fatal("unknown schema field accepted", e)
	}
	mode.Store(2)
	before := count.Load()
	if _, _, e := g.call(context.Background(), route, 32, "synthetic text", schema, compiled); e != nil || count.Load()-before != 2 {
		t.Fatal("JSON mode fallback", e)
	}
	mode.Store(3)
	start := time.Now()
	if _, _, e := g.call(context.Background(), route, 32, "synthetic text", schema, compiled); e == nil || time.Since(start) > 2*time.Second {
		t.Fatal("timeout not bounded")
	}
}
func TestPolicyRoutingFallbackAndBudget(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("requires isolated database")
	}
	ctx := context.Background()
	pool, e := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	s := iam.Service{Pool: pool}
	var admin uuid.UUID
	if e = pool.QueryRow(ctx, `SELECT user_id FROM iam.role_binding b JOIN iam.role_permission p USING(role_id) WHERE permission_code='platform.roles.manage' AND tenant_id IS NULL LIMIT 1`).Scan(&admin); e != nil {
		if e = s.Bootstrap(ctx, "ai-test-admin", "Synthetic-password-only-123!"); e != nil {
			t.Fatal(e)
		}
		if e = pool.QueryRow(ctx, `SELECT user_id FROM iam.app_user WHERE username='ai-test-admin'`).Scan(&admin); e != nil {
			t.Fatal(e)
		}
	}
	tenant := uuid.New()
	tx, e := pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1,'AI synthetic test',$2)`, tenant, tenant.String()); e != nil {
		t.Fatal(e)
	}
	if _, e = tx.Exec(ctx, `INSERT INTO iam.membership VALUES($1,$2)`, tenant, admin); e != nil {
		t.Fatal(e)
	}
	if _, e = tx.Exec(ctx, `INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id) SELECT $1,$2,role_id,$3 FROM iam.role WHERE name='Tenant Admin'`, uuid.New(), admin, tenant); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	secrets, e := secretstore.New(database.New(pool), "v1", map[string]string{"v1": strings.Repeat("01", 32)})
	if e != nil {
		t.Fatal(e)
	}
	owner := "test/" + uuid.NewString()
	key, e := secrets.Put(ctx, secretstore.Identity{Purpose: "ai_api_key", Scope: "platform", Owner: owner}, []byte("synthetic-test-key"))
	if e != nil {
		t.Fatal(e)
	}
	provider, primary, fallback := uuid.New(), uuid.New(), uuid.New()
	if _, e = pool.Exec(ctx, `INSERT INTO platform.ai_provider(provider_id,display_name,base_url,secret_ref,secret_owner,allowed_tenants,policy_reviewed,region,policy_evidence,retention_terms,training_terms,timeout_seconds,concurrency_limit,enabled,test_status) VALUES($1,'synthetic','https://provider.test/v1',$2,$3,$4,true,'test','test','none','none',1,2,true,'passed')`, provider, key, owner, []uuid.UUID{tenant}); e != nil {
		t.Fatal(e)
	}
	for _, model := range []uuid.UUID{primary, fallback} {
		if _, e = pool.Exec(ctx, `INSERT INTO platform.ai_model(model_id,provider_id,provider_model_name,context_limit,output_limit,enabled,test_status,tested_provider_revision) VALUES($1,$2,$3,8192,1024,true,'passed',1)`, model, provider, model.String()); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = pool.Exec(ctx, `UPDATE platform.ai_task_profile SET primary_model_id=$1,fallback_model_id=$2,max_tokens=64 WHERE task_profile='kickoff.cross_file_resolution'`, primary, fallback); e != nil {
		t.Fatal(e)
	}
	defer pool.Exec(ctx, `UPDATE platform.ai_task_profile SET primary_model_id=NULL,fallback_model_id=NULL WHERE task_profile='kickoff.cross_file_resolution'`)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["model"] == primary.String() {
			w.WriteHeader(503)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": `{"ok":true}`}, "finish_reason": "stop"}}, "usage": map[string]int{"total_tokens": 5}})
	}))
	defer server.Close()
	target, _ := url.Parse(server.URL)
	g := Gateway{Pool: pool, Secrets: secrets, Client: &http.Client{Transport: redirectedTransport{target, http.DefaultTransport}}}
	schema, _ := schemaForTest(t)
	input := BoundedContext{TenantID: tenant, ImportID: uuid.New(), Text: "synthetic only", DataClasses: []string{"project_evidence"}, RequestID: "protocol-test", SchemaVersion: "v1", PromptVersion: "v1", SkillVersion: "v1"}
	if _, e = g.GenerateStructured(ctx, "kickoff.cross_file_resolution", schema, input); !errors.Is(e, ErrPolicy) || calls.Load() != 0 {
		t.Fatal("opt-out sent model data", e)
	}
	if _, e = pool.Exec(ctx, `INSERT INTO iam.ai_policy(tenant_id,ai_processing_enabled,allowed_data_classes,per_import_budget) VALUES($1,true,'{project_evidence}',8192)`, tenant); e != nil {
		t.Fatal(e)
	}
	result, e := g.GenerateStructured(ctx, "kickoff.cross_file_resolution", schema, input)
	if e != nil || result.ModelID != fallback || calls.Load() != 2 {
		t.Fatal("fallback failed", e)
	}
	if _, e = pool.Exec(ctx, `UPDATE iam.ai_policy SET per_import_budget=16 WHERE tenant_id=$1`, tenant); e != nil {
		t.Fatal(e)
	}
	before := calls.Load()
	if _, e = g.GenerateStructured(ctx, "kickoff.cross_file_resolution", schema, input); !errors.Is(e, ErrBudget) || calls.Load() != before {
		t.Fatal("budget ignored", e)
	}
	input.Text = "authorization: Bearer should-never-leave"
	if _, e = g.GenerateStructured(ctx, "kickoff.cross_file_resolution", schema, input); !errors.Is(e, ErrPolicy) || calls.Load() != before {
		t.Fatal("secret content sent", e)
	}
	if _, e = pool.Exec(ctx, `UPDATE iam.ai_policy SET ai_processing_enabled=false WHERE tenant_id=$1`, tenant); e != nil {
		t.Fatal(e)
	}
	input.Text = "safe"
	if _, e = g.GenerateStructured(ctx, "kickoff.cross_file_resolution", schema, input); !errors.Is(e, ErrPolicy) {
		t.Fatal("revoked consent ignored", e)
	}
}
