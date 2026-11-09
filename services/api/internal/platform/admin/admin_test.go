package admin

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/aigateway"
	"keel/services/api/internal/platform/database"
	"keel/services/api/internal/platform/secretstore"
)

type fixtureTransport struct{ target *url.URL }

func (f fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	clone := r.Clone(r.Context())
	u := *r.URL
	u.Scheme = f.target.Scheme
	u.Host = f.target.Host
	clone.URL = &u
	return http.DefaultTransport.RoundTrip(clone)
}
func TestAdminAIConfigurationProtocol(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("requires isolated database")
	}
	ctx := t.Context()
	pool, e := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	service := &iam.Service{Pool: pool}
	var user uuid.UUID
	if e = pool.QueryRow(ctx, `SELECT user_id FROM iam.role_binding b JOIN iam.role r USING(role_id) WHERE r.name='Platform Admin' LIMIT 1`).Scan(&user); e != nil {
		t.Fatal(e)
	}
	raw, p, e := service.NewSession(ctx, user, "fixture")
	if e != nil {
		t.Fatal(e)
	}
	secrets, e := secretstore.New(database.New(pool), "v1", map[string]string{"v1": strings.Repeat("01", 32)})
	if e != nil {
		t.Fatal(e)
	}
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic-admin-test-key" {
			t.Error("credential not loaded from SecretStore")
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/models" {
			w.Write([]byte(`{"data":[{"id":"synthetic-model"}]}`))
			return
		}
		if r.URL.Path != "/v1/chat/completions" {
			t.Error("unexpected protocol path")
		}
		w.Write([]byte(`{"choices":[{"message":{"content":"{\"ok\":true}"},"finish_reason":"stop"}],"usage":{"total_tokens":12}}`))
	}))
	defer remote.Close()
	target, _ := url.Parse(remote.URL)
	client := &http.Client{Transport: fixtureTransport{target}}
	h := &iam.HTTP{Service: service, PublicURL: "http://client.test"}
	a := &Admin{HTTP: h, Secrets: secrets, Client: client, Gateway: &aigateway.Gateway{Pool: pool, Secrets: secrets, Client: client}}
	h.Extra = func(m *http.ServeMux, _ *iam.HTTP) { a.Register(m) }
	mux := http.NewServeMux()
	h.Register(mux)
	call := func(method, path string, body any, revision string, want int) map[string]any {
		t.Helper()
		data, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "http://client.test/api/v1"+path, bytes.NewReader(data))
		r.Header.Set("Origin", h.PublicURL)
		r.Header.Set("X-CSRF-Token", p.CSRF)
		r.Header.Set("If-Match", revision)
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: raw})
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: expected %d got %d: %s", method, path, want, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "synthetic-admin-test-key") {
			t.Fatal("secret echoed")
		}
		var result map[string]any
		if json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatal("non JSON response")
		}
		return result
	}
	tenant := call("POST", "/admin/tenants", map[string]any{"name": "Admin integration", "code": "fixture-" + uuid.NewString(), "admin_user_id": user}, "", 200)["tenant_id"].(string)
	input := map[string]any{"display_name": "Local protocol fixture", "base_url": "https://provider.test/v1", "api_key": "synthetic-admin-test-key", "allowed_tenants": []string{tenant}, "policy_reviewed": true, "region": "fixture", "policy_evidence": "local-only", "retention_terms": "none", "training_terms": "none", "timeout_seconds": 2, "concurrency_limit": 1}
	provider := call("POST", "/admin/ai/providers", input, "", 200)["provider_id"].(string)
	path := "/admin/ai/providers/" + provider
	call("POST", path+"/enable", nil, "", 409)
	modelInput := map[string]any{"provider_id": provider, "provider_model_name": "synthetic-model", "context_limit": 8192, "output_limit": 1024, "enabled": true}
	model := call("POST", "/admin/ai/models", modelInput, "", 200)["model_id"].(string)
	call("POST", path+"/test", nil, "", 200)
	call("POST", path+"/enable", nil, "", 409)
	call("POST", path+"/models/test", map[string]string{"model_id": model}, "", 200)
	call("POST", path+"/enable", nil, "", 200)
	enabled := call("GET", path, nil, "", 200)
	if enabled["enabled"] != true {
		t.Fatal("provider not enabled")
	}
	profile := map[string]any{"primary_model_id": model, "fallback_model_id": nil, "max_tokens": 128, "timeout_seconds": 2, "per_import_budget": 8192, "allowed_data_classes": []string{"project_evidence"}}
	call("PUT", "/admin/ai/task-profiles/kickoff.cross_file_resolution", profile, "1", 200)
	call("PUT", "/admin/ai/task-profiles/kickoff.cross_file_resolution", profile, "1", 409)
	policyPath := "/tenants/" + tenant + "/ai-policy"
	if call("GET", policyPath, nil, "", 200)["ai_processing_enabled"] != false {
		t.Fatal("tenant default opt-in")
	}
	call("PUT", policyPath, map[string]any{"ai_processing_enabled": true, "allowed_data_classes": []string{"project_evidence"}, "per_import_budget": 8192}, "1", 403)
	switchResult := call("POST", "/auth/tenant/switch", map[string]string{"tenant_id": tenant}, "", 200)
	// Switching rotates the cookie; create a new fixture session scoped to this tenant.
	_ = switchResult
	raw, p, e = service.NewSession(ctx, user, "fixture-after-switch")
	if e != nil {
		t.Fatal(e)
	}
	// NewSession selects a deterministic membership, so set the explicit test tenant and reload.
	_, e = pool.Exec(ctx, `UPDATE iam.session SET tenant_id=$1 WHERE session_id=$2`, tenant, p.SessionID)
	if e != nil {
		t.Fatal(e)
	}
	p, e = service.Authenticate(ctx, raw)
	if e != nil {
		t.Fatal(e)
	}
	call("PUT", policyPath, map[string]any{"ai_processing_enabled": true, "allowed_data_classes": []string{"project_evidence"}, "per_import_budget": 8192}, "1", 200)
	input["api_key"] = ""
	call("PATCH", path, input, "1", 409)
	call("PATCH", path, input, "2", 200)
	changed := call("GET", path, nil, "", 200)
	if changed["enabled"] != false || changed["test_status"] != "untested" {
		t.Fatal("changed provider retained approval")
	}
	call("POST", path+"/enable", nil, "", 409)
	// Keep shared seeded task routing independent for the next package's fixture.
	if _, e = pool.Exec(ctx, `UPDATE platform.ai_task_profile SET primary_model_id=NULL,fallback_model_id=NULL,revision=1 WHERE task_profile='kickoff.cross_file_resolution'`); e != nil {
		t.Fatal(e)
	}
}
