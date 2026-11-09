package iam

import (
	"bytes"
	"encoding/json"
	"github.com/google/uuid"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func exerciseHTTP(t *testing.T, s *Service, password string, ta, tb uuid.UUID) {
	t.Helper()
	h := &HTTP{Service: s, PublicURL: "http://client.test"}
	mux := http.NewServeMux()
	h.Register(mux)
	server := httptest.NewServer(mux)
	h.PublicURL = server.URL
	defer server.Close()
	client := server.Client()
	var cookie *http.Cookie
	csrf := ""
	request := func(method, path string, body any, origin, token string) (int, map[string]any) {
		t.Helper()
		data, _ := json.Marshal(body)
		req, e := http.NewRequest(method, server.URL+path, bytes.NewReader(data))
		if e != nil {
			t.Fatal(e)
		}
		req.Header.Set("Origin", origin)
		req.Header.Set("X-CSRF-Token", token)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		resp, e := client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		for _, c := range resp.Cookies() {
			if c.Name == "keel_session" {
				cookie = c
				if c.MaxAge >= 0 && (!c.HttpOnly || c.SameSite != http.SameSiteLaxMode) {
					t.Error("unsafe session cookie")
				}
			}
		}
		var result map[string]any
		if e = json.NewDecoder(resp.Body).Decode(&result); e != nil {
			t.Fatal(e)
		}
		return resp.StatusCode, result
	}
	status, result := request("POST", "/api/v1/auth/login", map[string]string{"username": "phase1-admin", "password": password}, h.PublicURL, "")
	if status != 200 {
		t.Fatal(status, result)
	}
	csrf = result["csrf_token"].(string)
	if status, _ = request("GET", "/api/v1/admin/users", nil, "", ""); status != 403 {
		t.Fatal("bootstrap password rotation bypass", status)
	}
	if status, _ = request("POST", "/api/v1/auth/password/change", map[string]string{"current_password": password, "new_password": password + "rotated"}, h.PublicURL, csrf); status != 200 {
		t.Fatal("password rotate", status)
	}
	if status, _ = request("GET", "/api/v1/auth/session", nil, "", ""); status != 401 {
		t.Fatal("rotation retained session")
	}
	status, result = request("POST", "/api/v1/auth/login", map[string]string{"username": "phase1-admin", "password": password + "rotated"}, h.PublicURL, "")
	if status != 200 {
		t.Fatal(status, result)
	}
	csrf = result["csrf_token"].(string)
	if status, _ = request("POST", "/api/v1/auth/logout", nil, "http://evil.test", csrf); status != 403 {
		t.Fatal("origin bypass")
	}
	if status, _ = request("POST", "/api/v1/auth/logout", nil, h.PublicURL, "wrong"); status != 403 {
		t.Fatal("CSRF bypass")
	}
	status, result = request("GET", "/api/v1/admin/users?limit=1", nil, "", "")
	if status != 200 {
		t.Fatal("user list", status, result)
	}
	if result["has_more"] != true || result["next_cursor"] == nil {
		t.Fatal("cursor missing")
	}
	serialized, _ := json.Marshal(result)
	if bytes.Contains(serialized, []byte("password_hash")) {
		t.Fatal("credential leaked")
	}

	status, result = request("POST", "/api/v1/admin/users/invitations", map[string]any{"username": "invited-fixture", "display_name": "Invited fixture", "email": "fixture@example.test", "tenant_id": ta, "role_id": nil}, h.PublicURL, csrf)
	if status != 200 {
		t.Fatal("controlled invitation", status, result)
	}
	invitation, e := url.Parse(result["invitation_url"].(string))
	if e != nil || invitation.Fragment == "" {
		t.Fatal("invitation token must be fragment")
	}
	body := map[string]string{"token": invitation.Fragment, "password": "Synthetic-invitation-password-123!"}
	if status, result = request("POST", "/api/v1/auth/invitations/accept", body, h.PublicURL, ""); status != 200 {
		t.Fatal("invitation accept", status, result)
	}
	if status, _ = request("POST", "/api/v1/auth/invitations/accept", body, h.PublicURL, ""); status == 200 {
		t.Fatal("invitation replay accepted")
	}
	status, result = request("POST", "/api/v1/auth/tenant/switch", map[string]any{"tenant_id": ta}, h.PublicURL, csrf)
	if status != 200 {
		t.Fatal("switch", status, result)
	}
	csrf = result["csrf_token"].(string)
	if status, _ = request("POST", "/api/v1/auth/logout", nil, h.PublicURL, csrf); status != 200 {
		t.Fatal("logout")
	}
	if status, _ = request("GET", "/api/v1/auth/session", nil, "", ""); status != 401 {
		t.Fatal("logout retained access")
	}
	status, result = request("POST", "/api/v1/auth/login", map[string]string{"username": "tenant-user", "password": password}, h.PublicURL, "")
	if status != 200 {
		t.Fatal(status, result)
	}
	csrf = result["csrf_token"].(string)
	if status, _ = request("GET", "/api/v1/admin/users", nil, "", ""); status != 403 {
		t.Fatal("tenant reached platform admin")
	}
	if status, _ = request("GET", "/api/v1/tenants/"+tb.String()+"/members", nil, "", ""); status != 403 {
		t.Fatal("cross tenant read")
	}
	if status, _ = request("POST", "/api/v1/auth/tenant/switch", map[string]any{"tenant_id": tb}, h.PublicURL, csrf); status != 403 {
		t.Fatal("cross tenant switch")
	}
	if status, result = request("GET", "/api/v1/tenants/"+ta.String()+"/members", nil, "", ""); status != 200 {
		t.Fatal("own tenant read", status, result)
	}

	roleBody := map[string]any{"name": "Tenant scoped reader", "scope": "tenant", "permissions": []string{"tenant.members.read"}}
	status, result = request("POST", "/api/v1/tenants/"+ta.String()+"/roles", roleBody, h.PublicURL, csrf)
	if status != 200 {
		t.Fatal("tenant role create", status, result)
	}
	roleID := result["role_id"].(string)
	if status, _ = request("GET", "/api/v1/tenants/"+ta.String()+"/roles/"+roleID+"/bindings", nil, "", ""); status != 200 {
		t.Fatal("tenant bindings read")
	}
	if status, _ = request("POST", "/api/v1/tenants/"+tb.String()+"/roles", roleBody, h.PublicURL, csrf); status != 403 {
		t.Fatal("cross tenant role create")
	}
	roleBody["permissions"] = []string{"platform.roles.manage"}
	if status, _ = request("POST", "/api/v1/tenants/"+ta.String()+"/roles", roleBody, h.PublicURL, csrf); status != 403 {
		t.Fatal("tenant permission escalation")
	}
}

func TestOriginFollowsAccessHost(t *testing.T) {
	h := &HTTP{PublicURL: "http://localhost:5174"}
	for _, test := range []struct {
		host, origin string
		want         bool
	}{
		{"localhost:5174", "http://localhost:5174", true},
		{"127.0.0.1:5174", "http://127.0.0.1:5174", true},
		{"192.0.2.10:5174", "http://192.0.2.10:5174", true},
		{"keel.example.test:5174", "http://keel.example.test:5174", true},
		{"keel.example.test", "https://keel.example.test", true},
		{"[2001:db8::1]:5174", "http://[2001:db8::1]:5174", true},
		{"192.0.2.10:5174", "http://evil.test", false},
		{"192.0.2.10:5174", "http://192.0.2.10:9999", false},
		{"192.0.2.10:5174", "", false},
		{"192.0.2.10:5174", "null", false},
		{"192.0.2.10:5174", "http://evil@192.0.2.10:5174", false},
	} {
		r := httptest.NewRequest("POST", "http://"+test.host+"/api/v1/auth/login", nil)
		r.Header.Set("Origin", test.origin)
		r.Header.Set("X-Forwarded-Host", "evil.test")
		if got := h.origin(r); got != test.want {
			t.Errorf("host=%s origin=%s got=%v", test.host, test.origin, got)
		}
	}
}
