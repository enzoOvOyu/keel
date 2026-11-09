package iam_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
	"keel/services/api/internal/platform/egress"
	"keel/services/api/internal/platform/secretstore"
)

func TestOIDCSignedPKCECallbackAndReplay(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("requires disposable integration database")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	secrets, err := secretstore.New(database.New(pool), "test", map[string]string{"test": strings.Repeat("12", 32)})
	if err != nil {
		t.Fatal(err)
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, (&jose.SignerOptions{}).WithHeader("kid", "test-key"))
	if err != nil {
		t.Fatal(err)
	}
	var issuer, nonce, challenge string
	var badNonce bool
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			json.NewEncoder(w).Encode(map[string]any{"issuer": issuer, "authorization_endpoint": issuer + "/authorize", "token_endpoint": issuer + "/token", "jwks_uri": issuer + "/keys", "response_types_supported": []string{"code"}, "subject_types_supported": []string{"public"}, "id_token_signing_alg_values_supported": []string{"RS256"}})
		case "/keys":
			json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "test-key", Algorithm: "RS256", Use: "sig"}}})
		case "/token":
			r.ParseForm()
			sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
			if base64.RawURLEncoding.EncodeToString(sum[:]) != challenge {
				http.Error(w, "invalid PKCE", 400)
				return
			}
			tokenNonce := nonce
			if badNonce {
				tokenNonce = "incorrect"
			}
			claims, _ := json.Marshal(map[string]any{"iss": issuer, "sub": "linked-subject", "aud": "keel-test", "exp": time.Now().Add(time.Minute).Unix(), "iat": time.Now().Unix(), "nonce": tokenNonce})
			signed, _ := signer.Sign(claims)
			token, _ := signed.CompactSerialize()
			json.NewEncoder(w).Encode(map[string]any{"access_token": "local-test-only", "token_type": "Bearer", "id_token": token})
		default:
			http.NotFound(w, r)
		}
	}))
	defer idp.Close()
	issuer = idp.URL
	user, provider := uuid.New(), uuid.New()
	owner := "oidc-test/" + provider.String()
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `UPDATE iam.oidc_provider SET enabled=false WHERE provider_id=$1`, provider)
	})
	secret, err := secrets.Put(ctx, secretstore.Identity{Purpose: "oidc_client_secret", Scope: "platform", Owner: owner}, []byte("test-secret"))
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1,$2,'SSO tester','')`, []any{user, "oidc-" + user.String()}},
		{`INSERT INTO iam.oidc_provider(provider_id,display_name,issuer_url,client_id,secret_ref,secret_owner,allowed_tenants,enabled,test_status) VALUES($1,'Protocol fixture',$2,'keel-test',$3,$4,'{}',true,'passed')`, []any{provider, issuer, secret, owner}},
		{`INSERT INTO iam.external_identity(identity_id,user_id,provider_id,subject) VALUES($1,$2,$3,'linked-subject')`, []any{uuid.New(), user, provider}},
	} {
		if _, err := pool.Exec(ctx, statement.sql, statement.args...); err != nil {
			t.Fatal(err)
		}
	}
	service := &iam.Service{Pool: pool, PublicURL: "http://keel.test"}
	oidc := &iam.OIDC{IAM: service, Secrets: secrets, Policy: egress.Policy{TrustedHosts: map[string]bool{"127.0.0.1": true}}}
	mux := http.NewServeMux()
	service.RegisterExtra = oidc.Register
	service.Register(mux)
	for _, invalid := range []bool{false, true} {
		badNonce = invalid
		start := httptest.NewRecorder()
		mux.ServeHTTP(start, httptest.NewRequest("GET", "http://keel.test/api/v1/auth/oidc/"+provider.String()+"/start", nil))
		if start.Code != 302 {
			t.Fatalf("start %d: %s", start.Code, start.Body.String())
		}
		redirect, err := url.Parse(start.Header().Get("Location"))
		if err != nil {
			t.Fatal(err)
		}
		nonce = redirect.Query().Get("nonce")
		challenge = redirect.Query().Get("code_challenge")
		if challenge == "" || redirect.Query().Get("code_challenge_method") != "S256" {
			t.Fatal("PKCE missing")
		}
		callback := "http://keel.test/api/v1/auth/oidc/" + provider.String() + "/callback?state=" + url.QueryEscape(redirect.Query().Get("state")) + "&code=local-code"
		invoke := func() *httptest.ResponseRecorder {
			r := httptest.NewRequest("GET", callback, nil)
			r.AddCookie(start.Result().Cookies()[0])
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			return w
		}
		response := invoke()
		expected := 302
		if invalid {
			expected = 403
		}
		if response.Code != expected {
			t.Fatalf("callback nonce invalid=%v: %d %s", invalid, response.Code, response.Body.String())
		}
		if !invalid {
			found := false
			for _, cookie := range response.Result().Cookies() {
				if cookie.Name == "keel_session" && cookie.Value != "" {
					found = true
				}
			}
			if !found {
				t.Fatal("verified callback did not establish session")
			}
		}
		if replay := invoke(); replay.Code != 403 {
			t.Fatalf("replay accepted: %d", replay.Code)
		}
	}
}
