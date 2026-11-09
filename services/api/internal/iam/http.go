package iam

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"io"
	"keel/services/api/internal/auth"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type HTTP struct {
	Service   *Service
	PublicURL string
	Secure    bool
	Extra     func(*http.ServeMux, *HTTP)
}
type principalKey struct{}
type permissionKey struct{}

func Current(r *http.Request) Principal {
	p, _ := r.Context().Value(principalKey{}).(Principal)
	return p
}
func JSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func Fail(w http.ResponseWriter, r *http.Request, err error) {
	code, status := "INTERNAL_ERROR", 500
	var pgerr *pgconn.PgError
	switch {
	case errors.Is(err, ErrCredentials):
		code, status = "INVALID_CREDENTIALS", 401
	case errors.Is(err, ErrDenied):
		code, status = "FORBIDDEN", 403
	case errors.Is(err, ErrConflict):
		code, status = "CONFLICT", 409
	case errors.Is(err, ErrRateLimit):
		code, status = "RATE_LIMITED", 429
		w.Header().Set("Retry-After", "900")
	case errors.Is(err, ErrUnavailable):
		code, status = "DEPENDENCY_UNAVAILABLE", 503
	case errors.Is(err, pgx.ErrNoRows):
		code, status = "NOT_FOUND", 404
	case errors.As(err, &pgerr):
		if pgerr.Code == "23505" {
			code, status = "CONFLICT", 409
		} else if strings.HasPrefix(pgerr.Code, "22") || strings.HasPrefix(pgerr.Code, "23") {
			code, status = "INVALID_INPUT", 400
		}
	case errors.Is(err, ErrInput):
		code, status = "INVALID_INPUT", 400
	}
	JSON(w, status, map[string]any{"code": code, "message": code, "details": map[string]any{}, "request_id": w.Header().Get("X-Request-ID")})
}

var ErrInput = errors.New("INVALID_INPUT")

func Decode(r *http.Request, v any) error {
	d := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return ErrInput
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return ErrInput
	}
	return nil
}
func PathID(r *http.Request, key string) (uuid.UUID, error) {
	id, e := uuid.Parse(r.PathValue(key))
	if e != nil {
		return uuid.Nil, ErrInput
	}
	return id, nil
}
func Revision(r *http.Request) (int64, error) {
	n, e := strconv.ParseInt(r.Header.Get("If-Match"), 10, 64)
	if e != nil || n < 1 {
		return 0, ErrInput
	}
	return n, nil
}
func (h *HTTP) SetCookie(w http.ResponseWriter, raw string) {
	age := 28800
	if raw == "" {
		age = -1
	}
	http.SetCookie(w, &http.Cookie{Name: "keel_session", Value: raw, Path: "/", HttpOnly: true, Secure: h.Secure, SameSite: http.SameSiteLaxMode, MaxAge: age})
}
func (h *HTTP) origin(r *http.Request) bool {
	u, err := url.Parse(r.Header.Get("Origin"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	// 跟随浏览器实际访问的 Host，不限制部署地址；代理须保留 Host，不能信任任意转发头。
	return strings.EqualFold(u.Host, r.Host)
}
func (h *HTTP) Route(mux *http.ServeMux, pattern, permission string, fn func(http.ResponseWriter, *http.Request) error) {
	mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" && r.Method != "HEAD" && !h.origin(r) {
			Fail(w, r, ErrDenied)
			return
		}
		if permission != "" {
			c, e := r.Cookie("keel_session")
			if e != nil {
				Fail(w, r, ErrCredentials)
				return
			}
			p, e := h.Service.Authenticate(r.Context(), c.Value)
			if e != nil {
				Fail(w, r, e)
				return
			}
			r = r.WithContext(context.WithValue(r.Context(), principalKey{}, p))
			if r.Method != "GET" && r.Method != "HEAD" && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(p.CSRF)) != 1 {
				Fail(w, r, ErrDenied)
				return
			}
			if p.User.MustChange && r.URL.Path != "/api/v1/auth/session" && r.URL.Path != "/api/v1/auth/logout" && r.URL.Path != "/api/v1/auth/password/change" {
				JSON(w, 403, map[string]any{"code": "PASSWORD_CHANGE_REQUIRED", "message": "PASSWORD_CHANGE_REQUIRED", "details": map[string]any{}, "request_id": w.Header().Get("X-Request-ID")})
				return
			}
			if permission != "authenticated" {
				allowed := p.Has(permission)
				if strings.HasPrefix(permission, "tenant.") {
					tenant, e := PathID(r, "tenant_id")
					allowed = e == nil && ((p.TenantID != nil && *p.TenantID == tenant && p.Has(permission)) || p.Has("platform.tenants.manage"))
				}
				if !allowed {
					Fail(w, r, ErrDenied)
					return
				}
			}
		}
		r = r.WithContext(context.WithValue(r.Context(), permissionKey{}, permission))
		if err := fn(w, r); err != nil {
			Fail(w, r, err)
		}
	})
}
func AuditFor(w http.ResponseWriter, r *http.Request, action, target string) Audit {
	p := Current(r)
	permission, _ := r.Context().Value(permissionKey{}).(string)
	tenant := p.TenantID
	if raw := r.PathValue("tenant_id"); raw != "" {
		if id, e := uuid.Parse(raw); e == nil {
			tenant = &id
		}
	}
	return Audit{Permission: permission, SessionID: p.SessionID, Actor: &p.User.ID, Tenant: tenant, RequestID: w.Header().Get("X-Request-ID"), Action: action, TargetType: target, TargetID: r.PathValue(target + "_id"), Outcome: "success"}
}
func OK(w http.ResponseWriter) { JSON(w, 200, map[string]string{"status": "ok"}) }
func (h *HTTP) Register(mux *http.ServeMux) {
	h.Route(mux, "GET /api/v1/auth/providers", "", func(w http.ResponseWriter, r *http.Request) error {
		rows, e := h.Service.Pool.Query(r.Context(), `SELECT provider_id,display_name FROM iam.oidc_provider WHERE enabled AND test_status='passed' ORDER BY display_name LIMIT 200`)
		if e != nil {
			return e
		}
		defer rows.Close()
		providers := []map[string]any{}
		for rows.Next() {
			var id uuid.UUID
			var name string
			if e = rows.Scan(&id, &name); e != nil {
				return e
			}
			providers = append(providers, map[string]any{"provider_id": id, "display_name": name})
		}
		if e = rows.Err(); e != nil {
			return e
		}
		JSON(w, 200, map[string]any{"local_enabled": true, "providers": providers})
		return nil
	})
	h.Route(mux, "POST /api/v1/auth/login", "", func(w http.ResponseWriter, r *http.Request) error {
		var in struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := Decode(r, &in); err != nil {
			return err
		}
		ip, _, _ := net.SplitHostPort(r.RemoteAddr)
		raw, p, err := h.Service.Login(r.Context(), in.Username, in.Password, ip, w.Header().Get("X-Request-ID"))
		if err != nil {
			return err
		}
		h.SetCookie(w, raw)
		JSON(w, 200, p)
		return nil
	})
	h.Route(mux, "GET /api/v1/auth/session", "authenticated", func(w http.ResponseWriter, r *http.Request) error { JSON(w, 200, Current(r)); return nil })
	h.Route(mux, "POST /api/v1/auth/logout", "authenticated", func(w http.ResponseWriter, r *http.Request) error {
		p := Current(r)
		err := h.Service.Mutate(r.Context(), AuditFor(w, r, "logout", "session"), func(tx pgx.Tx) error {
			_, e := tx.Exec(r.Context(), `DELETE FROM iam.session WHERE session_id=$1`, p.SessionID)
			return e
		})
		if err != nil {
			return err
		}
		h.SetCookie(w, "")
		OK(w)
		return nil
	})
	h.Route(mux, "POST /api/v1/auth/password/change", "authenticated", h.changePassword)
	h.Route(mux, "POST /api/v1/auth/tenant/switch", "authenticated", h.switchTenant)
	h.Route(mux, "GET /api/v1/auth/tenants", "authenticated", func(w http.ResponseWriter, r *http.Request) error {
		return h.List(w, r, `SELECT t.tenant_id,jsonb_build_object('tenant_id',t.tenant_id,'name',name,'code',code,'status',status,'revision',revision,'created_at',created_at) FROM iam.tenant t JOIN iam.membership m USING(tenant_id) WHERE m.user_id=$4 AND ($3='' OR name ILIKE '%'||$3||'%')`, Current(r).User.ID)
	})
	h.Route(mux, "GET /api/v1/auth/sessions", "authenticated", func(w http.ResponseWriter, r *http.Request) error {
		return h.List(w, r, `SELECT session_id,jsonb_build_object('session_id',session_id,'created_at',created_at,'expires_at',expires_at,'current',session_id=$5) FROM iam.session WHERE user_id=$4 AND expires_at>now() AND $3=''`, Current(r).User.ID, Current(r).SessionID)
	})
	h.Route(mux, "DELETE /api/v1/auth/sessions/{session_id}", "authenticated", func(w http.ResponseWriter, r *http.Request) error {
		id, e := PathID(r, "session_id")
		if e != nil {
			return e
		}
		err := h.Service.Mutate(r.Context(), AuditFor(w, r, "session.revoke", "session"), func(tx pgx.Tx) error {
			tag, e := tx.Exec(r.Context(), `DELETE FROM iam.session WHERE session_id=$1 AND user_id=$2`, id, Current(r).User.ID)
			if e == nil && tag.RowsAffected() != 1 {
				return pgx.ErrNoRows
			}
			return e
		})
		if err != nil {
			return err
		}
		OK(w)
		return nil
	})
	h.Route(mux, "POST /api/v1/auth/invitations/accept", "", h.acceptInvitation)
	h.registerAdmin(mux)
	if h.Extra != nil {
		h.Extra(mux, h)
	}
}

// 游标始终只是分页位置，所有 SQL 自行保留租户/主体过滤，不从游标恢复授权范围。
func (h *HTTP) List(w http.ResponseWriter, r *http.Request, query string, extra ...any) error {
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, e := strconv.Atoi(raw)
		if e != nil || n < 1 || n > 200 {
			return ErrInput
		}
		limit = n
	}
	cursor := uuid.Nil
	if raw := r.URL.Query().Get("cursor"); raw != "" {
		b, e := base64.RawURLEncoding.DecodeString(raw)
		if e != nil {
			return ErrInput
		}
		id, e := uuid.ParseBytes(b)
		if e != nil {
			return ErrInput
		}
		cursor = id
	}
	args := append([]any{cursor, limit + 1, r.URL.Query().Get("q")}, extra...)
	rows, err := h.Service.Pool.Query(r.Context(), `SELECT id,data FROM (`+strings.Replace(query, "SELECT ", "SELECT ", 1)+`) AS result(id,data) WHERE id>$1 ORDER BY id LIMIT $2`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []json.RawMessage{}
	ids := []uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		var data []byte
		if err = rows.Scan(&id, &data); err != nil {
			return err
		}
		items = append(items, json.RawMessage(data))
		ids = append(ids, id)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	more := len(items) > limit
	var next *string
	if more {
		items = items[:limit]
		v := base64.RawURLEncoding.EncodeToString([]byte(ids[limit-1].String()))
		next = &v
	}
	JSON(w, 200, map[string]any{"items": items, "next_cursor": next, "has_more": more})
	return nil
}
func (h *HTTP) changePassword(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
	}
	if err := Decode(r, &in); err != nil {
		return err
	}
	p := Current(r)
	if err := h.Service.RateLimit(r.Context(), "password:"+p.User.ID.String(), 10); err != nil {
		return err
	}
	hash, err := auth.Hash(in.New)
	if err != nil {
		return ErrInput
	}
	err = h.Service.Mutate(r.Context(), AuditFor(w, r, "password.change", "user"), func(tx pgx.Tx) error {
		var old string
		if err := tx.QueryRow(r.Context(), `SELECT coalesce(password_hash,'') FROM iam.app_user WHERE user_id=$1 FOR UPDATE`, p.User.ID).Scan(&old); err != nil {
			return err
		}
		if !auth.Verify(old, in.Current) || auth.Verify(old, in.New) {
			return ErrCredentials
		}
		if _, err := tx.Exec(r.Context(), `UPDATE iam.app_user SET password_hash=$2,must_change_password=false,revision=revision+1 WHERE user_id=$1`, p.User.ID, hash); err != nil {
			return err
		}
		_, err := tx.Exec(r.Context(), `DELETE FROM iam.session WHERE user_id=$1`, p.User.ID)
		return err
	})
	if err != nil {
		return err
	}
	h.SetCookie(w, "")
	OK(w)
	return nil
}
func (h *HTTP) switchTenant(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		TenantID uuid.UUID `json:"tenant_id"`
	}
	if err := Decode(r, &in); err != nil {
		return err
	}
	p := Current(r)
	raw, csrf := auth.Token(), auth.Token()
	err := h.Service.Mutate(r.Context(), AuditFor(w, r, "tenant.switch", "tenant"), func(tx pgx.Tx) error {
		var ok bool
		if err := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM iam.membership JOIN iam.tenant USING(tenant_id) WHERE user_id=$1 AND tenant_id=$2 AND status='active')`, p.User.ID, in.TenantID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return ErrDenied
		}
		_, err := tx.Exec(r.Context(), `UPDATE iam.session SET tenant_id=$2,token_hash=$3,csrf_token=$4 WHERE session_id=$1`, p.SessionID, in.TenantID, auth.Digest(raw), csrf)
		return err
	})
	if err != nil {
		return err
	}
	h.SetCookie(w, raw)
	next, err := h.Service.Authenticate(r.Context(), raw)
	if err != nil {
		return err
	}
	JSON(w, 200, next)
	return nil
}
func (h *HTTP) acceptInvitation(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := Decode(r, &in); err != nil {
		return err
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if err := h.Service.RateLimit(r.Context(), "invite:"+ip, 10); err != nil {
		return err
	}
	hash, err := auth.Hash(in.Password)
	if err != nil {
		return ErrInput
	}
	err = h.Service.Mutate(r.Context(), Audit{Action: "invitation.accept", TargetType: "user", RequestID: w.Header().Get("X-Request-ID"), Outcome: "success"}, func(tx pgx.Tx) error {
		var user uuid.UUID
		err := tx.QueryRow(r.Context(), `UPDATE iam.invitation SET status='accepted' WHERE token_hash=$1 AND status='pending' AND expires_at>now() RETURNING user_id`, auth.Digest(in.Token)).Scan(&user)
		if err != nil {
			return ErrCredentials
		}
		_, err = tx.Exec(r.Context(), `UPDATE iam.app_user SET password_hash=$2,status='active',must_change_password=false WHERE user_id=$1 AND status='invited'`, user, hash)
		return err
	})
	if err != nil {
		return err
	}
	OK(w)
	return nil
}

var _ = fmt.Sprint
var _ = time.Second
