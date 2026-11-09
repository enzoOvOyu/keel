package iam

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"keel/services/api/internal/platform/database"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"keel/services/api/internal/platform/secretstore"
)

type oidcTestTransport struct{ target *url.URL }

func (x oidcTestTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != "identity.test" {
		return nil, errors.New("unexpected OIDC destination")
	}
	clone := r.Clone(r.Context())
	u := *r.URL
	u.Scheme = x.target.Scheme
	u.Host = x.target.Host
	clone.URL = &u
	return http.DefaultTransport.RoundTrip(clone)
}
func exerciseOIDC(t *testing.T, s *Service, user, tenant uuid.UUID) {
	t.Helper()
	ctx := t.Context()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	nonce, challenge, subject, audience := "", "", "linked-subject", "keel-test"
	const issuer = "https://identity.test"
	encode := func(v any) string {
		b, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		return base64.RawURLEncoding.EncodeToString(b)
	}
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			json.NewEncoder(w).Encode(map[string]any{"issuer": issuer, "authorization_endpoint": issuer + "/authorize", "token_endpoint": issuer + "/token", "jwks_uri": issuer + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"}})
		case "/keys":
			json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]any{"kty": "RSA", "kid": "test", "alg": "RS256", "use": "sig", "n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()), "e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes())}}})
		case "/token":
			r.ParseForm()
			mu.Lock()
			defer mu.Unlock()
			hash := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
			if base64.RawURLEncoding.EncodeToString(hash[:]) != challenge || r.Form.Get("grant_type") != "authorization_code" {
				t.Error("PKCE verifier mismatch")
				http.Error(w, "invalid", 400)
				return
			}
			payload := encode(map[string]any{"alg": "RS256", "kid": "test"}) + "." + encode(map[string]any{"iss": issuer, "aud": audience, "sub": subject, "nonce": nonce, "exp": time.Now().Add(time.Minute).Unix(), "iat": time.Now().Unix()})
			digest := sha256.Sum256([]byte(payload))
			signature, e := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
			if e != nil {
				t.Error(e)
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"access_token": "synthetic-token", "token_type": "Bearer", "id_token": payload + "." + base64.RawURLEncoding.EncodeToString(signature)})
		default:
			http.NotFound(w, r)
		}
	}))
	defer remote.Close()
	target, _ := url.Parse(remote.URL)
	h := &HTTP{Service: s, PublicURL: "http://client.test"}
	secrets, err := secretstore.New(database.New(s.Pool), "v1", map[string]string{"v1": strings.Repeat("01", 32)})
	if err != nil {
		t.Fatal(err)
	}
	ref, err := secrets.Put(ctx, secretstore.Identity{Purpose: "oidc_client_secret", Scope: "platform", Owner: "test"}, []byte("synthetic-secret"))
	if err != nil {
		t.Fatal(err)
	}
	o := &OIDC{HTTP: h, Secrets: secrets, Client: &http.Client{Transport: oidcTestTransport{target}}}
	id := uuid.New()
	_, err = s.Pool.Exec(ctx, `INSERT INTO iam.oidc_provider(provider_id,display_name,issuer_url,client_id,secret_ref,secret_owner,enabled,test_status,allowed_tenants) VALUES($1,'test',$2,'keel-test',$3,'test',true,'passed',$4)`, id, issuer, ref, []uuid.UUID{tenant})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Pool.Exec(ctx, `INSERT INTO iam.external_identity(identity_id,user_id,provider_id,subject) VALUES($1,$2,$3,'linked-subject')`, uuid.New(), user, id)
	if err != nil {
		t.Fatal(err)
	}
	begin := func() (url.Values, *http.Cookie) {
		t.Helper()
		r := httptest.NewRequest("GET", "http://client.test/start", nil)
		r.SetPathValue("provider_id", id.String())
		w := httptest.NewRecorder()
		if e := o.start(w, r); e != nil {
			t.Fatal(e)
		}
		location, e := url.Parse(w.Header().Get("Location"))
		if e != nil {
			t.Fatal(e)
		}
		q := location.Query()
		if q.Get("code_challenge_method") != "S256" || q.Get("state") == "" {
			t.Fatal("missing PKCE/state")
		}
		mu.Lock()
		nonce = q.Get("nonce")
		challenge = q.Get("code_challenge")
		mu.Unlock()
		return q, w.Result().Cookies()[0]
	}
	callback := func(q url.Values, cookie *http.Cookie) (*httptest.ResponseRecorder, error) {
		q.Set("code", "synthetic-code")
		r := httptest.NewRequest("GET", "http://client.test/callback?"+q.Encode(), nil)
		r.SetPathValue("provider_id", id.String())
		r.AddCookie(cookie)
		w := httptest.NewRecorder()
		return w, o.callback(w, r)
	}
	q, cookie := begin()
	w, e := callback(q, cookie)
	if e != nil || w.Code != 302 {
		t.Fatal("OIDC explicit identity login", e, w.Code)
	}
	var token string
	for _, c := range w.Result().Cookies() {
		if c.Name == "keel_session" {
			token = c.Value
		}
	}
	if p, e := s.Authenticate(ctx, token); e != nil || p.User.ID != user {
		t.Fatal("OIDC session", e)
	}
	if _, e = callback(q, cookie); !errors.Is(e, ErrCredentials) {
		t.Fatal("state replay accepted", e)
	}
	q, cookie = begin()
	cookie.Value = "wrong-browser"
	if _, e = callback(q, cookie); !errors.Is(e, ErrCredentials) {
		t.Fatal("browser binding ignored", e)
	}
	q, cookie = begin()
	mu.Lock()
	nonce = "wrong-nonce"
	mu.Unlock()
	if _, e = callback(q, cookie); !errors.Is(e, ErrCredentials) {
		t.Fatal("nonce mismatch accepted", e)
	}
	q, cookie = begin()
	mu.Lock()
	audience = "wrong-client"
	mu.Unlock()
	if _, e = callback(q, cookie); !errors.Is(e, ErrCredentials) {
		t.Fatal("audience mismatch accepted", e)
	}
	mu.Lock()
	audience = "keel-test"
	subject = "unlinked-subject"
	mu.Unlock()
	q, cookie = begin()
	if _, e = callback(q, cookie); !errors.Is(e, ErrDenied) {
		t.Fatal("unlinked identity accepted", e)
	}
	q, cookie = begin()
	if _, e = s.Pool.Exec(ctx, `UPDATE iam.oidc_provider SET enabled=false,revision=revision+1 WHERE provider_id=$1`, id); e != nil {
		t.Fatal(e)
	}
	if _, e = callback(q, cookie); !errors.Is(e, ErrCredentials) {
		t.Fatal("disabled provider accepted", e)
	}
}
