package iam

import (
	"context"
	"crypto/subtle"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/oauth2"
	"keel/services/api/internal/auth"
	"keel/services/api/internal/platform/egress"
	"keel/services/api/internal/platform/secretstore"
	"net/http"
	"strings"
	"time"
)

type OIDC struct {
	HTTP    *HTTP
	Secrets secretstore.SecretStore
	Policy  egress.Policy
	Client  *http.Client
}
type provider struct {
	ID                            uuid.UUID
	Name, Issuer, ClientID, Owner string
	Secret                        uuid.UUID
	Enabled                       bool
	TestStatus                    string
	Tenants                       []uuid.UUID
	Revision                      int64
}

const oidcJSON = `jsonb_build_object('provider_id',provider_id,'display_name',display_name,'issuer_url',issuer_url,'client_id',client_id,'secret_configured',true,'enabled',enabled,'test_status',test_status,'allowed_tenants',allowed_tenants,'revision',revision)`

func (o *OIDC) load(ctx context.Context, id uuid.UUID) (provider, error) {
	var p provider
	e := o.HTTP.Service.Pool.QueryRow(ctx, `SELECT provider_id,display_name,issuer_url,client_id,secret_owner,secret_ref,enabled,test_status,allowed_tenants,revision FROM iam.oidc_provider WHERE provider_id=$1`, id).Scan(&p.ID, &p.Name, &p.Issuer, &p.ClientID, &p.Owner, &p.Secret, &p.Enabled, &p.TestStatus, &p.Tenants, &p.Revision)
	return p, e
}
func (o *OIDC) discover(ctx context.Context, p provider) (context.Context, *oidc.Provider, error) {
	if e := o.Policy.Validate(p.Issuer); e != nil {
		return ctx, nil, ErrInput
	}
	client := o.Client
	if client == nil {
		client = o.Policy.Client(10 * time.Second)
	}
	ctx = oidc.ClientContext(ctx, client)
	discovered, e := oidc.NewProvider(ctx, p.Issuer)
	if e != nil {
		return ctx, nil, ErrUnavailable
	}
	end := discovered.Endpoint()
	if o.Policy.Validate(end.AuthURL) != nil || o.Policy.Validate(end.TokenURL) != nil {
		return ctx, nil, ErrInput
	}
	return ctx, discovered, nil
}
func (o *OIDC) Register(mux *http.ServeMux) {
	h := o.HTTP
	// 替换默认 providers 由主 Register 的 AuthProviders 回调统一注册。
	h.Route(mux, "GET /api/v1/admin/auth/providers", "platform.auth.providers.read", func(w http.ResponseWriter, r *http.Request) error {
		return h.List(w, r, `SELECT provider_id,`+oidcJSON+` FROM iam.oidc_provider WHERE ($3='' OR display_name ILIKE '%'||$3||'%')`)
	})
	h.Route(mux, "GET /api/v1/admin/auth/providers/{provider_id}", "platform.auth.providers.read", func(w http.ResponseWriter, r *http.Request) error {
		id, e := PathID(r, "provider_id")
		if e != nil {
			return e
		}
		return h.one(w, r, `SELECT `+oidcJSON+` FROM iam.oidc_provider WHERE provider_id=$1`, id)
	})
	for _, method := range []string{"POST", "PATCH"} {
		path := "/api/v1/admin/auth/providers"
		if method == "PATCH" {
			path += "/{provider_id}"
		}
		h.Route(mux, method+" "+path, "platform.auth.providers.manage", o.save)
	}
	for _, action := range []string{"test", "enable", "disable"} {
		h.Route(mux, "POST /api/v1/admin/auth/providers/{provider_id}/"+action, "platform.auth.providers.manage", func(w http.ResponseWriter, r *http.Request) error {
			id, e := PathID(r, "provider_id")
			if e != nil {
				return e
			}
			p, e := o.load(r.Context(), id)
			if e != nil {
				return e
			}
			passed := false
			if action == "test" {
				_, _, e = o.discover(r.Context(), p)
				passed = e == nil
			}
			audit := AuditFor(w, r, "oidc."+action, "provider")
			if action == "test" && !passed {
				audit.Outcome = "failed"
			}
			err := h.Service.Mutate(r.Context(), audit, func(tx pgx.Tx) error {
				if action == "test" {
					status := "failed"
					if passed {
						status = "passed"
					}
					tag, e := tx.Exec(r.Context(), `UPDATE iam.oidc_provider SET test_status=$2 WHERE provider_id=$1 AND revision=$3`, id, status, p.Revision)
					if e == nil && tag.RowsAffected() != 1 {
						return ErrConflict
					}
					return e
				}
				if action == "enable" && p.TestStatus != "passed" {
					return ErrConflict
				}
				tag, e := tx.Exec(r.Context(), `UPDATE iam.oidc_provider SET enabled=$2,revision=revision+1 WHERE provider_id=$1 AND revision=$3`, id, action == "enable", p.Revision)
				if e == nil && tag.RowsAffected() != 1 {
					return ErrConflict
				}
				return e
			})
			if err != nil {
				return err
			}
			if action == "test" && !passed {
				return ErrUnavailable
			}
			OK(w)
			return nil
		})
	}
	h.Route(mux, "GET /api/v1/auth/oidc/{provider_id}/start", "", o.start)
	h.Route(mux, "GET /api/v1/auth/oidc/{provider_id}/callback", "", o.callback)
	h.Route(mux, "GET /api/v1/admin/users/{user_id}/identities", "platform.users.read", func(w http.ResponseWriter, r *http.Request) error {
		id, e := PathID(r, "user_id")
		if e != nil {
			return e
		}
		return h.List(w, r, `SELECT identity_id,jsonb_build_object('identity_id',identity_id,'provider_id',provider_id,'subject',subject) FROM iam.external_identity WHERE user_id=$4 AND $3=''`, id)
	})
	h.Route(mux, "POST /api/v1/admin/users/{user_id}/identities/link", "platform.users.manage", func(w http.ResponseWriter, r *http.Request) error {
		user, e := PathID(r, "user_id")
		if e != nil {
			return e
		}
		var in struct {
			Provider uuid.UUID `json:"provider_id"`
			Subject  string    `json:"subject"`
		}
		if e = Decode(r, &in); e != nil || len(in.Subject) < 1 || len(in.Subject) > 255 {
			return ErrInput
		}
		id := uuid.New()
		e = h.Service.Mutate(r.Context(), AuditFor(w, r, "identity.link", "user"), func(tx pgx.Tx) error {
			_, e := tx.Exec(r.Context(), `INSERT INTO iam.external_identity VALUES($1,$2,$3,$4)`, id, user, in.Provider, in.Subject)
			return e
		})
		if e != nil {
			return e
		}
		JSON(w, 200, map[string]any{"identity_id": id, "provider_id": in.Provider, "subject": in.Subject})
		return nil
	})
	h.Route(mux, "DELETE /api/v1/admin/users/{user_id}/identities/{identity_id}", "platform.users.manage", func(w http.ResponseWriter, r *http.Request) error {
		user, e := PathID(r, "user_id")
		if e != nil {
			return e
		}
		id, e := PathID(r, "identity_id")
		if e != nil {
			return e
		}
		e = h.Service.Mutate(r.Context(), AuditFor(w, r, "identity.unlink", "user"), func(tx pgx.Tx) error {
			var safe bool
			if e := tx.QueryRow(r.Context(), `SELECT password_hash IS NOT NULL OR EXISTS(SELECT 1 FROM iam.external_identity i JOIN iam.oidc_provider p USING(provider_id) WHERE i.user_id=$1 AND identity_id<>$2 AND enabled) FROM iam.app_user WHERE user_id=$1`, user, id).Scan(&safe); e != nil {
				return e
			}
			if !safe {
				return ErrConflict
			}
			tag, e := tx.Exec(r.Context(), `DELETE FROM iam.external_identity WHERE user_id=$1 AND identity_id=$2`, user, id)
			if e == nil && tag.RowsAffected() != 1 {
				return pgx.ErrNoRows
			}
			return e
		})
		if e != nil {
			return e
		}
		OK(w)
		return nil
	})
}
func (o *OIDC) save(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Name     string      `json:"display_name"`
		Issuer   string      `json:"issuer_url"`
		ClientID string      `json:"client_id"`
		Secret   string      `json:"client_secret"`
		Tenants  []uuid.UUID `json:"allowed_tenants"`
	}
	if e := Decode(r, &in); e != nil || in.Name == "" || in.ClientID == "" || o.Policy.Validate(in.Issuer) != nil {
		return ErrInput
	}
	id := uuid.New()
	rev := int64(0)
	var old provider
	if r.Method == "PATCH" {
		var e error
		id, e = PathID(r, "provider_id")
		if e != nil {
			return e
		}
		rev, e = Revision(r)
		if e != nil {
			return e
		}
		old, e = o.load(r.Context(), id)
		if e != nil {
			return e
		}
	}
	owner := old.Owner
	secret := old.Secret
	if in.Secret != "" {
		owner = "oidc/" + id.String() + "/" + uuid.NewString()
		ref, e := o.Secrets.Put(r.Context(), secretstore.Identity{Purpose: "oidc_client_secret", Scope: "platform", Owner: owner}, []byte(in.Secret))
		if e != nil {
			return ErrUnavailable
		}
		secret = ref
	}
	if secret == uuid.Nil {
		return ErrInput
	}
	e := o.HTTP.Service.Mutate(r.Context(), AuditFor(w, r, "oidc.save", "provider"), func(tx pgx.Tx) error {
		if rev == 0 {
			_, e := tx.Exec(r.Context(), `INSERT INTO iam.oidc_provider(provider_id,display_name,issuer_url,client_id,secret_ref,secret_owner,allowed_tenants) VALUES($1,$2,$3,$4,$5,$6,$7)`, id, in.Name, strings.TrimRight(in.Issuer, "/"), in.ClientID, secret, owner, in.Tenants)
			return e
		}
		tag, e := tx.Exec(r.Context(), `UPDATE iam.oidc_provider SET display_name=$2,issuer_url=$3,client_id=$4,secret_ref=$5,secret_owner=$6,allowed_tenants=$7,enabled=false,test_status='untested',revision=revision+1 WHERE provider_id=$1 AND revision=$8`, id, in.Name, strings.TrimRight(in.Issuer, "/"), in.ClientID, secret, owner, in.Tenants, rev)
		if e == nil && tag.RowsAffected() != 1 {
			return ErrConflict
		}
		return e
	})
	if e != nil {
		return e
	}
	return o.HTTP.one(w, r, `SELECT `+oidcJSON+` FROM iam.oidc_provider WHERE provider_id=$1`, id)
}
func (o *OIDC) start(w http.ResponseWriter, r *http.Request) error {
	id, e := PathID(r, "provider_id")
	if e != nil {
		return e
	}
	p, e := o.load(r.Context(), id)
	if e != nil || !p.Enabled || p.TestStatus != "passed" {
		return ErrUnavailable
	}
	ctx, discovered, e := o.discover(r.Context(), p)
	if e != nil {
		return e
	}
	state, nonce, browser, verifier := auth.Token(), auth.Token(), auth.Token(), oauth2.GenerateVerifier()
	_, e = o.HTTP.Service.Pool.Exec(ctx, `INSERT INTO iam.oidc_state VALUES($1,$2,$3,$4,$5,$6,now()+interval '5 minutes')`, auth.Digest(state), id, p.Revision, nonce, verifier, auth.Digest(browser))
	if e != nil {
		return e
	}
	http.SetCookie(w, &http.Cookie{Name: "keel_oidc", Value: browser, Path: "/api/v1/auth/oidc", MaxAge: 300, Secure: o.HTTP.Secure, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	config := oauth2.Config{ClientID: p.ClientID, Endpoint: discovered.Endpoint(), RedirectURL: o.HTTP.PublicURL + "/api/v1/auth/oidc/" + id.String() + "/callback", Scopes: []string{oidc.ScopeOpenID, "profile", "email"}}
	http.Redirect(w, r, config.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)), 302)
	return nil
}
func (o *OIDC) callback(w http.ResponseWriter, r *http.Request) (result error) {
	defer func() {
		if result != nil {
			if e := AppendAudit(r.Context(), o.HTTP.Service.Pool, Audit{Action: "oidc.login", TargetType: "provider", TargetID: r.PathValue("provider_id"), RequestID: w.Header().Get("X-Request-ID"), Outcome: "denied"}); e != nil {
				result = ErrUnavailable
			}
		}
	}()

	id, e := PathID(r, "provider_id")
	if e != nil {
		return e
	}
	p, e := o.load(r.Context(), id)
	if e != nil || !p.Enabled {
		return ErrCredentials
	}
	cookie, e := r.Cookie("keel_oidc")
	if e != nil {
		return ErrCredentials
	}
	state := r.URL.Query().Get("state")
	var nonce, verifier string
	var browser []byte
	var version int64
	e = o.HTTP.Service.Pool.QueryRow(r.Context(), `DELETE FROM iam.oidc_state WHERE state_hash=$1 AND provider_id=$2 AND expires_at>now() RETURNING nonce,verifier,browser_hash,provider_revision`, auth.Digest(state), id).Scan(&nonce, &verifier, &browser, &version)
	if e != nil || version != p.Revision || subtle.ConstantTimeCompare(browser, auth.Digest(cookie.Value)) != 1 {
		return ErrCredentials
	}
	http.SetCookie(w, &http.Cookie{Name: "keel_oidc", Path: "/api/v1/auth/oidc", MaxAge: -1, Secure: o.HTTP.Secure, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	ctx, discovered, e := o.discover(r.Context(), p)
	if e != nil {
		return e
	}
	secret, e := o.Secrets.Get(ctx, p.Secret, secretstore.Identity{Purpose: "oidc_client_secret", Scope: "platform", Owner: p.Owner})
	if e != nil {
		return ErrUnavailable
	}
	defer clear(secret)
	config := oauth2.Config{ClientID: p.ClientID, ClientSecret: string(secret), Endpoint: discovered.Endpoint(), RedirectURL: o.HTTP.PublicURL + "/api/v1/auth/oidc/" + id.String() + "/callback"}
	token, e := config.Exchange(ctx, r.URL.Query().Get("code"), oauth2.VerifierOption(verifier))
	if e != nil {
		return ErrCredentials
	}
	raw, ok := token.Extra("id_token").(string)
	if !ok {
		return ErrCredentials
	}
	verified, e := discovered.Verifier(&oidc.Config{ClientID: p.ClientID}).Verify(ctx, raw)
	if e != nil || verified.Nonce != nonce {
		return ErrCredentials
	}
	var user uuid.UUID
	e = o.HTTP.Service.Pool.QueryRow(ctx, `SELECT i.user_id FROM iam.external_identity i WHERE provider_id=$1 AND subject=$2 AND EXISTS(SELECT 1 FROM iam.membership m JOIN iam.tenant t USING(tenant_id) WHERE m.user_id=i.user_id AND m.tenant_id=ANY($3) AND t.status='active') AND EXISTS(SELECT 1 FROM iam.oidc_provider WHERE provider_id=$1 AND enabled AND revision=$4)`, id, verified.Subject, p.Tenants, p.Revision).Scan(&user)
	if e != nil {
		return ErrDenied
	}
	session, _, e := o.HTTP.Service.NewSession(ctx, user, w.Header().Get("X-Request-ID"))
	if e != nil {
		return e
	}
	o.HTTP.SetCookie(w, session)
	http.Redirect(w, r, o.HTTP.PublicURL+"/", 302)
	return nil
}
