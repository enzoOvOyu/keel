package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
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
	"testing"
)

func TestProviderModelWorkflow(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("isolated database")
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
	user, session := uuid.New(), uuid.New()
	token := iam.Random()
	exec(`INSERT INTO iam.app_user(user_id,username,display_name,email,status,must_change_password) VALUES($1,$2,'Model QA','','active',false)`, user, user.String())
	exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id) SELECT $1,$2,role_id FROM iam.role WHERE protected AND name='Platform Admin'`, uuid.New(), user)
	exec(`INSERT INTO iam.session(session_id,user_id,token_hash,csrf_token,expires_at) VALUES($1,$2,$3,'test',now()+interval '1 hour')`, session, user, iam.Digest(token))
	secrets, e := secretstore.New(database.New(pool), "fixture", map[string]string{"fixture": strings.Repeat("01", 32)})
	if e != nil {
		t.Fatal(e)
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" || r.Header.Get("Authorization") != "Bearer synthetic-only" {
			t.Error("wrong model invocation")
		}
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if body["model"] != "synthetic-model" {
			t.Error(body["model"])
		}
		json.NewEncoder(w).Encode(map[string]any{"status": "completed", "output": []any{map[string]any{"type": "message", "role": "assistant", "content": []any{map[string]any{"type": "output_text", "text": `{"ok":true}`}}}}, "usage": map[string]int{"total_tokens": 21}})
	}))
	defer upstream.Close()
	a := Admin{IAM: &iam.Service{Pool: pool}, Secrets: secrets, Policy: egress.Policy{TrustedHosts: map[string]bool{"127.0.0.1": true}}}
	mux := http.NewServeMux()
	a.Register(mux)
	call := func(method, path string, body any, rev string, status int) map[string]any {
		t.Helper()
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "http://keel.test/api/v1"+path, bytes.NewReader(raw))
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: token})
		r.Header.Set("X-CSRF-Token", "test")
		r.Header.Set("If-Match", rev)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		var out map[string]any
		json.Unmarshal(w.Body.Bytes(), &out)
		return out
	}
	provider := call("POST", "/admin/ai/providers", map[string]any{"display_name": "Synthetic QA", "base_url": upstream.URL + "/v1", "api_key": "synthetic-only", "protocol": "openai_responses", "initial_model": map[string]any{"provider_model_name": "synthetic-model", "context_limit": 8192, "output_limit": 2048}}, "", 200)
	pid := provider["provider_id"].(string)
	page := call("GET", "/admin/ai/models?provider_id="+pid, nil, "", 200)
	items := page["items"].([]any)
	if len(items) != 1 {
		t.Fatal(page)
	}
	model := items[0].(map[string]any)
	mid := model["model_id"].(string)
	write := map[string]any{"provider_id": pid, "provider_model_name": "synthetic-model", "context_limit": 8192, "output_limit": 2048, "enabled": true}
	call("PATCH", "/admin/ai/models/"+mid, write, "1", 409)
	call("POST", "/admin/ai/providers/"+pid+"/models/test", map[string]string{"model_id": mid}, "", 200)
	call("PATCH", "/admin/ai/models/"+mid, write, "2", 200)
	profile := call("GET", "/admin/ai/task-profiles", nil, "", 200)["items"].([]any)[0].(map[string]any)
	route := map[string]any{"primary_model_id": mid, "fallback_model_id": nil, "max_tokens": profile["max_tokens"], "timeout_seconds": profile["timeout_seconds"], "per_import_budget": profile["per_import_budget"], "allowed_data_classes": profile["allowed_data_classes"]}
	call("PUT", "/admin/ai/task-profiles/"+profile["task_profile"].(string), route, fmt.Sprint(profile["revision"]), 200)
	write["provider_model_name"] = "changed-model"
	write["enabled"] = false
	changed := call("PATCH", "/admin/ai/models/"+mid, write, "3", 200)
	if changed["test_status"] != "untested" {
		t.Fatal(changed)
	}
	call("PATCH", "/admin/ai/models/"+mid, write, "3", 409)
}
