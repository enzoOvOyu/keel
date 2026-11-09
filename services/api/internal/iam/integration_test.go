package iam_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/iam"
)

// Fixtures belong to the disposable database created by scripts/test-integration.sh.
func TestIdentityLifecycleAndTenantBoundary(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("requires disposable integration database")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	admin, member, tenant, other := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `UPDATE iam.app_user SET status='inactive' WHERE user_id IN($1,$2)`, admin, member)
	})
	password := "Integration-password-2026"
	username := "admin-" + admin.String()
	for _, u := range []struct {
		id   uuid.UUID
		name string
	}{{admin, username}, {member, "member-" + member.String()}} {
		exec(`INSERT INTO iam.app_user(user_id,username,display_name,email,password_hash) VALUES($1,$2,$2,'', $3)`, u.id, u.name, iam.HashPassword(password))
	}
	exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id) SELECT $1,$2,role_id FROM iam.role WHERE name='Platform Admin' AND protected`, uuid.New(), admin)
	exec(`INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1,'Tenant A',$3),($2,'Tenant B',$4)`, tenant, other, tenant.String(), other.String())
	exec(`INSERT INTO iam.membership(tenant_id,user_id) VALUES($1,$2)`, tenant, member)
	exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id) SELECT $1,$2,role_id,$3 FROM iam.role WHERE name='Tenant Admin' AND protected`, uuid.New(), member, tenant)
	service := &iam.Service{Pool: pool}
	mux := http.NewServeMux()
	service.Register(mux)
	var cookie *http.Cookie
	var csrf string
	request := func(method, path string, body any, status int) *httptest.ResponseRecorder {
		t.Helper()
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "http://keel.test"+path, bytes.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-CSRF-Token", csrf)
		r.Header.Set("If-Match", "1")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		w.Header().Set("X-Request-ID", "integration")
		mux.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, status, w.Body.String())
		}
		return w
	}
	login := func(name string) {
		t.Helper()
		w := request("POST", "/api/v1/auth/login", map[string]string{"username": name, "password": password}, 200)
		cookies := w.Result().Cookies()
		if len(cookies) == 0 {
			t.Fatal("missing session cookie")
		}
		cookie = cookies[0]
		var session struct {
			CSRF string `json:"csrf_token"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &session); err != nil {
			t.Fatal(err)
		}
		csrf = session.CSRF
	}
	login(username)
	request("GET", "/api/v1/admin/users", nil, 200)
	goodCSRF := csrf
	csrf = "wrong"
	request("POST", "/api/v1/auth/logout", nil, 403)
	csrf = goodCSRF
	request("POST", "/api/v1/admin/users/"+admin.String()+"/deactivate", nil, 409)
	request("POST", "/api/v1/auth/tenant/switch", map[string]any{"tenant_id": other}, 403)
	if service.Allowed(ctx, admin, "project.read", &tenant, &other, nil) {
		t.Fatal("platform role granted project access")
	}
	role := request("POST", "/api/v1/admin/roles", map[string]any{"name": "Review " + uuid.NewString(), "scope": "platform", "description": "Read only", "permissions": []string{"platform.users.read"}}, 200)
	var created struct {
		ID string `json:"role_id"`
	}
	if err := json.Unmarshal(role.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	roleBody := map[string]any{"name": "Updated " + uuid.NewString(), "scope": "platform", "description": "Read only", "permissions": []string{"platform.users.read"}}
	request("PATCH", "/api/v1/admin/roles/"+created.ID, roleBody, 200)
	request("PATCH", "/api/v1/admin/roles/"+created.ID, roleBody, 409)
	request("POST", "/api/v1/auth/logout", nil, 200)
	request("GET", "/api/v1/auth/session", nil, 401)
	login("member-" + member.String())
	request("GET", "/api/v1/tenants/"+tenant.String()+"/members", nil, 200)
	request("GET", "/api/v1/tenants/"+other.String()+"/members", nil, 403)
	request("GET", "/api/v1/admin/users", nil, 403)
	request("POST", "/api/v1/auth/tenant/switch", map[string]any{"tenant_id": other}, 403)
	request("POST", "/api/v1/auth/logout", nil, 200)
	// Successful authentication clears failed attempts, rather than exhausting a shared login bucket.
	exec(`INSERT INTO iam.rate_limit(bucket,attempts,window_start) VALUES($1,19,now())`, "login:"+username)
	login(username)
	var failures int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM iam.rate_limit WHERE bucket=$1`, "login:"+username).Scan(&failures); err != nil || failures != 0 {
		t.Fatalf("successful login retained failures: %d %v", failures, err)
	}
	exec(`UPDATE iam.app_user SET must_change_password=true WHERE user_id=$1`, admin)
	request("GET", "/api/v1/admin/users", nil, 403)
	request("POST", "/api/v1/auth/password/change", map[string]string{"current_password": password, "new_password": "Changed-integration-password-2026"}, 200)
	request("GET", "/api/v1/admin/users", nil, 200)
	var events int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM platform.audit_event WHERE actor_user_id=$1 AND action='session.create'`, admin).Scan(&events); err != nil || events < 1 {
		t.Fatalf("login actor absent from audit: %d %v", events, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE platform.audit_event SET outcome='changed' WHERE actor_user_id=$1`, admin); err == nil {
		t.Fatal("audit was mutable")
	}
}

func TestAuditFiltersAndCursor(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("requires disposable integration database")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	user, session := uuid.New(), uuid.New()
	token := iam.Random()
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1,$2,'Audit reviewer','')`, []any{user, "audit-" + user.String()}},
		{`INSERT INTO iam.role_binding(binding_id,user_id,role_id) SELECT $1,$2,role_id FROM iam.role WHERE name='Platform Admin' AND protected`, []any{uuid.New(), user}},
		{`INSERT INTO iam.session(session_id,user_id,token_hash,csrf_token,expires_at) VALUES($1,$2,$3,'test',now()+interval '1 hour')`, []any{session, user, iam.Digest(token)}},
	} {
		if _, err := pool.Exec(ctx, stmt.sql, stmt.args...); err != nil {
			t.Fatal(err)
		}
	}
	defer pool.Exec(ctx, `UPDATE iam.app_user SET status='inactive' WHERE user_id=$1`, user)
	for _, action := range []string{"first", "second"} {
		if _, err := pool.Exec(ctx, `INSERT INTO platform.audit_event(event_id,actor_user_id,action,target_type,target_id,scope,request_id,outcome) VALUES($1,$2,$3,'test','test','platform','audit-test','success')`, uuid.New(), user, action); err != nil {
			t.Fatal(err)
		}
	}
	s := &iam.Service{Pool: pool}
	mux := http.NewServeMux()
	s.Register(mux)
	request := func(path string, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest("GET", "http://keel.test"+path, nil)
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: token})
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		return w
	}
	var page struct {
		Items []struct {
			Action string `json:"action"`
			Name   string `json:"actor_name"`
		}
		Next string `json:"next_cursor"`
	}
	path := "/api/v1/admin/audit-events?limit=1&actor_user_id=" + user.String()
	w := request(path, 200)
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].Action != "second" || page.Items[0].Name != "Audit reviewer" || page.Next == "" {
		t.Fatalf("unexpected first page: %s", w.Body.String())
	}
	w = request(path+"&cursor="+page.Next, 200)
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].Action != "first" {
		t.Fatalf("unexpected second page: %s", w.Body.String())
	}
	request(path+"&from=invalid", 400)
}
