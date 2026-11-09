package iam

import (
	"context"
	"crypto/subtle"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/oauth2"
	"keel/services/api/internal/platform/egress"
	api "keel/services/api/internal/platform/httpapi"
	"keel/services/api/internal/platform/secretstore"
	"net/http"
	"strings"
	"time"
)

type OIDC struct {
	IAM     *Service
	Secrets secretstore.SecretStore
	Policy  egress.Policy
}

const OIDCJSON = `(to_jsonb(p)-'secret_ref'-'secret_owner')||jsonb_build_object('secret_configured',true)`

func (o *OIDC) Register(m *http.ServeMux) {
	s := o.IAM
	s.Route(m, "GET /api/v1/admin/auth/providers", "platform.auth.providers.read", func(w http.ResponseWriter, r *http.Request) error {
		return s.List(w, r, `SELECT provider_id::text,`+OIDCJSON+` FROM iam.oidc_provider p WHERE provider_id::text>$1 AND ($3='' OR display_name ILIKE '%'||$3||'%') ORDER BY provider_id::text LIMIT $2`)
	})
	s.Route(m, "GET /api/v1/admin/auth/providers/{provider_id}", "platform.auth.providers.read", func(w http.ResponseWriter, r *http.Request) error {
		id, e := ID(r, "provider_id")
		if e != nil {
			return e
		}
		return s.One(w, r, `SELECT `+OIDCJSON+` FROM iam.oidc_provider p WHERE provider_id=$1`, id)
	})
	s.Route(m, "POST /api/v1/admin/auth/providers", "platform.auth.providers.manage", o.save)
	s.Route(m, "PATCH /api/v1/admin/auth/providers/{provider_id}", "platform.auth.providers.manage", o.save)
	for _, action := range []string{"test", "enable", "disable"} {
		s.Route(m, "POST /api/v1/admin/auth/providers/{provider_id}/"+action, "platform.auth.providers.manage", func(w http.ResponseWriter, r *http.Request) error { return o.action(w, r, action) })
	}
	s.Public(m, "GET /api/v1/auth/oidc/{provider_id}/start", o.start)
	s.Public(m, "GET /api/v1/auth/oidc/{provider_id}/callback", o.callback)
	s.Route(m, "GET /api/v1/admin/users/{user_id}/identities", "platform.users.read", func(w http.ResponseWriter, r *http.Request) error {
		id, e := ID(r, "user_id")
		if e != nil {
			return e
		}
		return s.List(w, r, `SELECT identity_id::text,to_jsonb(i)-'user_id' FROM iam.external_identity i WHERE user_id=$4 AND identity_id::text>$1 AND ($3='' OR subject ILIKE '%'||$3||'%') ORDER BY identity_id::text LIMIT $2`, id)
	})
	s.Route(m, "POST /api/v1/admin/users/{user_id}/identities/link", "platform.users.manage", func(w http.ResponseWriter, r *http.Request) error {
		id, e := ID(r, "user_id")
		if e != nil {
			return e
		}
		var in api.IdentityLink
		if Decode(r, &in) != nil || strings.TrimSpace(in.Subject) == "" {
			return Invalid
		}
		e = s.Transaction(r, "identity.link", id.String(), func(tx pgx.Tx) error {
			_, e := tx.Exec(r.Context(), `INSERT INTO iam.external_identity(identity_id,user_id,provider_id,subject) VALUES($1,$2,$3,$4)`, uuid.New(), id, in.ProviderId, in.Subject)
			return e
		})
		if e == nil {
			OK(w)
		}
		return e
	})
	s.Route(m, "DELETE /api/v1/admin/users/{user_id}/identities/{identity_id}", "platform.users.manage", func(w http.ResponseWriter, r *http.Request) error {
		id, e := ID(r, "user_id")
		if e != nil {
			return e
		}
		identity, e := ID(r, "identity_id")
		if e != nil {
			return e
		}
		e = s.Transaction(r, "identity.unlink", identity.String(), func(tx pgx.Tx) error {
			var hash *string
			var count int
			if e := tx.QueryRow(r.Context(), `SELECT password_hash,(SELECT count(*) FROM iam.external_identity WHERE user_id=$1) FROM iam.app_user WHERE user_id=$1 FOR UPDATE`, id).Scan(&hash, &count); e != nil {
				return e
			}
			if hash == nil && count < 2 {
				return &Failure{409, "LOGIN_METHOD_REQUIRED", "Keep a usable sign-in method"}
			}
			tag, e := tx.Exec(r.Context(), `DELETE FROM iam.external_identity WHERE identity_id=$1 AND user_id=$2`, identity, id)
			return Changed(tag.RowsAffected(), e)
		})
		if e == nil {
			OK(w)
		}
		return e
	})
}
func (o *OIDC) save(w http.ResponseWriter, r *http.Request) error {
	var in api.OIDCWrite
	if Decode(r, &in) != nil || strings.TrimSpace(in.DisplayName) == "" || in.ClientId == "" || o.Policy.Validate(in.IssuerUrl) != nil {
		return Invalid
	}
	id := uuid.New()
	rev := int64(0)
	var ref uuid.UUID
	owner := ""
	var e error
	if r.Method == "PATCH" {
		id, e = ID(r, "provider_id")
		if e != nil {
			return e
		}
		rev, e = Revision(r)
		if e != nil {
			return e
		}
		if e = o.IAM.Pool.QueryRow(r.Context(), `SELECT secret_ref,secret_owner FROM iam.oidc_provider WHERE provider_id=$1`, id).Scan(&ref, &owner); e != nil {
			return e
		}
	}
	if in.ClientSecret != "" {
		owner = "oidc/" + id.String() + "/" + Random()
		ref, e = o.Secrets.Put(r.Context(), secretstore.Identity{Purpose: "oidc_client_secret", Scope: "platform", Owner: owner}, []byte(in.ClientSecret))
		if e != nil {
			return Unavailable
		}
	}
	if ref == uuid.Nil {
		return Invalid
	}
	Audit(r, nil, map[string]any{"display_name": in.DisplayName, "issuer_url": in.IssuerUrl, "client_id": in.ClientId, "allowed_tenants": in.AllowedTenants, "secret_replaced": in.ClientSecret != ""})
	e = o.IAM.Transaction(r, "oidc.save", id.String(), func(tx pgx.Tx) error {
		for _, tenant := range in.AllowedTenants {
			var exists bool
			if e := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM iam.tenant WHERE tenant_id=$1)`, tenant).Scan(&exists); e != nil {
				return e
			}
			if !exists {
				return Invalid
			}
		}
		if r.Method == "POST" {
			_, e := tx.Exec(r.Context(), `INSERT INTO iam.oidc_provider(provider_id,display_name,issuer_url,client_id,secret_ref,secret_owner,allowed_tenants) VALUES($1,$2,$3,$4,$5,$6,$7)`, id, in.DisplayName, in.IssuerUrl, in.ClientId, ref, owner, in.AllowedTenants)
			return e
		}
		tag, e := tx.Exec(r.Context(), `UPDATE iam.oidc_provider SET display_name=$1,issuer_url=$2,client_id=$3,secret_ref=$4,secret_owner=$5,allowed_tenants=$6,enabled=false,test_status='untested',last_test_at=NULL,revision=revision+1 WHERE provider_id=$7 AND revision=$8`, in.DisplayName, in.IssuerUrl, in.ClientId, ref, owner, in.AllowedTenants, id, rev)
		return Changed(tag.RowsAffected(), e)
	})
	if e != nil {
		return e
	}
	return o.IAM.One(w, r, `SELECT `+OIDCJSON+` FROM iam.oidc_provider p WHERE provider_id=$1`, id)
}
func (o *OIDC) discovery(ctx context.Context, issuer string) (*oidc.Provider, error) {
	if o.Policy.Validate(issuer) != nil {
		return nil, Invalid
	}
	return oidc.NewProvider(oidc.ClientContext(ctx, o.Policy.Client(15*time.Second)), issuer)
}
func (o *OIDC) action(w http.ResponseWriter, r *http.Request, action string) error {
	id, e := ID(r, "provider_id")
	if e != nil {
		return e
	}
	var issuer, status string
	var revision int64
	if e = o.IAM.Pool.QueryRow(r.Context(), `SELECT issuer_url,test_status,revision FROM iam.oidc_provider WHERE provider_id=$1`, id).Scan(&issuer, &status, &revision); e != nil {
		return e
	}
	passed := true
	if action == "test" {
		_, e = o.discovery(r.Context(), issuer)
		passed = e == nil
	}
	if action == "enable" && status != "passed" {
		return &Failure{409, "TEST_REQUIRED", "Test discovery before enabling this provider"}
	}
	e = o.IAM.Transaction(r, "oidc."+action, id.String(), func(tx pgx.Tx) error {
		if action == "test" {
			result := "failed"
			if passed {
				result = "passed"
			}
			tag, e := tx.Exec(r.Context(), `UPDATE iam.oidc_provider SET test_status=$1,last_test_at=now(),revision=revision+1 WHERE provider_id=$2 AND revision=$3`, result, id, revision)
			return Changed(tag.RowsAffected(), e)
		}
		tag, e := tx.Exec(r.Context(), `UPDATE iam.oidc_provider SET enabled=$1,revision=revision+1 WHERE provider_id=$2 AND revision=$3`, action == "enable", id, revision)
		return Changed(tag.RowsAffected(), e)
	})
	if e != nil {
		return e
	}
	if !passed {
		return Unavailable
	}
	OK(w)
	return nil
}
func (o *OIDC) config(r *http.Request, id uuid.UUID) (context.Context, *oidc.Provider, *oauth2.Config, int64, error) {
	var issuer, client, owner string
	var ref uuid.UUID
	var revision int64
	e := o.IAM.Pool.QueryRow(r.Context(), `SELECT issuer_url,client_id,secret_ref,secret_owner,revision FROM iam.oidc_provider WHERE provider_id=$1 AND enabled`, id).Scan(&issuer, &client, &ref, &owner, &revision)
	if e != nil {
		return nil, nil, nil, 0, Denied
	}
	provider, e := o.discovery(r.Context(), issuer)
	if e != nil {
		return nil, nil, nil, 0, Unavailable
	}
	secret, e := o.Secrets.Get(r.Context(), ref, secretstore.Identity{Purpose: "oidc_client_secret", Scope: "platform", Owner: owner})
	if e != nil {
		return nil, nil, nil, 0, Unavailable
	}
	defer clear(secret)
	ctx := oidc.ClientContext(r.Context(), o.Policy.Client(20*time.Second))
	cfg := &oauth2.Config{ClientID: client, ClientSecret: string(secret), Endpoint: provider.Endpoint(), Scopes: []string{oidc.ScopeOpenID, "profile", "email"}, RedirectURL: strings.TrimRight(o.IAM.PublicURL, "/") + "/api/v1/auth/oidc/" + id.String() + "/callback"}
	return ctx, provider, cfg, revision, nil
}
func (o *OIDC) start(w http.ResponseWriter, r *http.Request) error {
	id, e := ID(r, "provider_id")
	if e != nil {
		return e
	}
	_, _, cfg, revision, e := o.config(r, id)
	if e != nil {
		return e
	}
	state, nonce, browser, verifier := Random(), Random(), Random(), oauth2.GenerateVerifier()
	_, e = o.IAM.Pool.Exec(r.Context(), `INSERT INTO iam.oidc_state(state_hash,provider_id,provider_revision,nonce,verifier,browser_hash,expires_at) VALUES($1,$2,$3,$4,$5,$6,now()+interval '5 minutes')`, Digest(state), id, revision, nonce, verifier, Digest(browser))
	if e != nil {
		return e
	}
	http.SetCookie(w, &http.Cookie{Name: "keel_oidc", Value: browser, Path: "/api/v1/auth/oidc/", HttpOnly: true, Secure: o.IAM.Secure, SameSite: http.SameSiteLaxMode, MaxAge: 300})
	http.Redirect(w, r, cfg.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)), 302)
	return nil
}
func (o *OIDC) callback(w http.ResponseWriter, r *http.Request) error {
	id, e := ID(r, "provider_id")
	if e != nil {
		return e
	}
	var nonce, verifier string
	var browserHash []byte
	var expected int64
	e = o.IAM.Pool.QueryRow(r.Context(), `DELETE FROM iam.oidc_state WHERE state_hash=$1 AND provider_id=$2 AND expires_at>now() RETURNING nonce,verifier,browser_hash,provider_revision`, Digest(r.URL.Query().Get("state")), id).Scan(&nonce, &verifier, &browserHash, &expected)
	cookie, ce := r.Cookie("keel_oidc")
	if e != nil || ce != nil || subtle.ConstantTimeCompare(browserHash, Digest(cookie.Value)) != 1 {
		return Denied
	}
	http.SetCookie(w, &http.Cookie{Name: "keel_oidc", Path: "/api/v1/auth/oidc/", Value: "", MaxAge: -1, HttpOnly: true, Secure: o.IAM.Secure})
	ctx, provider, cfg, revision, e := o.config(r, id)
	if e != nil {
		return e
	}
	if revision != expected {
		return Conflict
	}
	token, e := cfg.Exchange(ctx, r.URL.Query().Get("code"), oauth2.VerifierOption(verifier))
	if e != nil {
		return Denied
	}
	raw, ok := token.Extra("id_token").(string)
	if !ok {
		return Denied
	}
	verified, e := provider.Verifier(&oidc.Config{ClientID: cfg.ClientID}).Verify(ctx, raw)
	if e != nil || verified.Nonce != nonce {
		return Denied
	}
	var user uuid.UUID
	e = o.IAM.Pool.QueryRow(ctx, `SELECT u.user_id FROM iam.external_identity i JOIN iam.app_user u USING(user_id) JOIN iam.oidc_provider p USING(provider_id) WHERE i.provider_id=$1 AND i.subject=$2 AND u.status='active' AND p.enabled AND p.revision=$3 AND (cardinality(p.allowed_tenants)=0 OR EXISTS(SELECT 1 FROM iam.membership m JOIN iam.tenant t USING(tenant_id) WHERE m.user_id=u.user_id AND m.tenant_id=ANY(p.allowed_tenants) AND t.status='active'))`, id, verified.Subject, revision).Scan(&user)
	if e != nil {
		return Denied
	}
	// 先建立 Cookie，再重定向；不把会话 JSON 写入 OAuth 回调响应。
	recorder := &cookieWriter{header: http.Header{}}
	if e = o.IAM.NewSession(recorder, r, user); e != nil {
		return e
	}
	for _, v := range recorder.header.Values("Set-Cookie") {
		w.Header().Add("Set-Cookie", v)
	}
	http.Redirect(w, r, "/", 302)
	return nil
}

type cookieWriter struct{ header http.Header }

func (w *cookieWriter) Header() http.Header         { return w.header }
func (w *cookieWriter) Write(b []byte) (int, error) { return len(b), nil }
func (w *cookieWriter) WriteHeader(int)             {}
