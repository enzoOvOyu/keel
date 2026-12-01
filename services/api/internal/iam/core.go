package iam

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"keel/services/api/internal/platform/database"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/argon2"
)

type Failure struct {
	Status        int
	Code, Message string
}

func (e *Failure) Error() string { return e.Code }

var Invalid = &Failure{400, "VALIDATION_ERROR", "Check the supplied fields"}
var Denied = &Failure{403, "FORBIDDEN", "This action is not allowed in this scope"}
var Expired = &Failure{401, "INVALID_CREDENTIALS", "Sign in to continue"}
var Conflict = &Failure{409, "CONFLICT", "The record changed; refresh and review before saving"}
var Missing = &Failure{404, "NOT_FOUND", "The requested record was not found"}
var Unavailable = &Failure{503, "DEPENDENCY_UNAVAILABLE", "The dependency is unavailable; retry after checking its configuration"}

type Principal struct {
	ProjectID, DeploymentID *uuid.UUID
	UserID, SessionID       uuid.UUID
	TenantID                *uuid.UUID
	CSRF                    string
	MustChange              bool
}
type principalKey struct{}
type auditKey struct{}
type AuditChange struct {
	Project, Deployment *uuid.UUID
	Before, After       map[string]any
	Actor               *uuid.UUID
	Target              string
}

func Audit(r *http.Request, before, after map[string]any) {
	if a, _ := r.Context().Value(auditKey{}).(*AuditChange); a != nil {
		a.Before = before
		a.After = after
	}
}

func EngineeringAudit(r *http.Request, project, deployment *uuid.UUID) {
	if a, ok := r.Context().Value(auditKey{}).(*AuditChange); ok {
		a.Project = project
		a.Deployment = deployment
	}
}

func Current(r *http.Request) *Principal {
	p, _ := r.Context().Value(principalKey{}).(*Principal)
	return p
}

type Service struct {
	Pool                     *pgxpool.Pool
	Secure                   bool
	PublicURL                string
	RegisterExtra            func(*http.ServeMux)
	CheckTenantMemberRemoval func(context.Context, pgx.Tx, uuid.UUID, uuid.UUID) error
}
type Handler func(http.ResponseWriter, *http.Request) error

func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func OK(w http.ResponseWriter) { JSON(w, 200, map[string]string{"status": "ok"}) }
func RespondError(w http.ResponseWriter, e error) {
	f := &Failure{500, "INTERNAL_ERROR", "The operation could not be completed"}
	var known *Failure
	var db *pgconn.PgError
	if errors.As(e, &known) {
		f = known
	} else if errors.Is(e, pgx.ErrNoRows) {
		f = Missing
	} else if errors.As(e, &db) {
		switch db.Code {
		case "23505", "40001":
			f = Conflict
		case "23503", "23514", "22P02":
			f = Invalid
		}
	}
	JSON(w, f.Status, map[string]any{"code": f.Code, "message": f.Message, "details": map[string]any{}, "request_id": w.Header().Get("X-Request-ID")})
}
func Decode(r *http.Request, out any) error {
	d := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	d.DisallowUnknownFields()
	if d.Decode(out) != nil {
		return Invalid
	}
	return nil
}
func ID(r *http.Request, key string) (uuid.UUID, error) {
	v, e := uuid.Parse(r.PathValue(key))
	if e != nil {
		return uuid.Nil, Invalid
	}
	return v, nil
}
func Revision(r *http.Request) (int64, error) {
	n, e := strconv.ParseInt(strings.Trim(r.Header.Get("If-Match"), "\""), 10, 64)
	if e != nil || n < 1 {
		return 0, Invalid
	}
	return n, nil
}
func Random() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
func Digest(v string) []byte { h := sha256.Sum256([]byte(v)); return h[:] }
func HashPassword(v string) string {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	hash := argon2.IDKey([]byte(v), salt, 3, 65536, 1, 32)
	return fmt.Sprintf("$argon2id$v=19$m=65536,t=3,p=1$%s$%s", base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(hash))
}
func VerifyPassword(v, encoded string) bool {
	p := strings.Split(encoded, "$")
	if len(p) != 6 || p[1] != "argon2id" || p[2] != "v=19" {
		return false
	}
	var mem, rounds uint32
	var parallel uint8
	if _, e := fmt.Sscanf(p[3], "m=%d,t=%d,p=%d", &mem, &rounds, &parallel); e != nil || mem == 0 || mem > 262144 || rounds == 0 || rounds > 10 || parallel == 0 {
		return false
	}
	salt, e := base64.RawStdEncoding.DecodeString(p[4])
	if e != nil {
		return false
	}
	want, e := base64.RawStdEncoding.DecodeString(p[5])
	if e != nil || len(want) != 32 {
		return false
	}
	got := argon2.IDKey([]byte(v), salt, rounds, mem, parallel, 32)
	return subtle.ConstantTimeCompare(got, want) == 1
}
func (s *Service) Authenticate(r *http.Request) (*Principal, error) {
	c, e := r.Cookie("keel_session")
	if e != nil {
		return nil, Expired
	}
	p := &Principal{}
	e = s.Pool.QueryRow(r.Context(), `SELECT s.user_id,s.session_id,s.tenant_id,s.csrf_token,u.must_change_password FROM iam.session s JOIN iam.app_user u USING(user_id) LEFT JOIN iam.tenant t USING(tenant_id) WHERE s.token_hash=$1 AND s.expires_at>now() AND u.status='active' AND (t.tenant_id IS NULL OR t.status='active')`, Digest(c.Value)).Scan(&p.UserID, &p.SessionID, &p.TenantID, &p.CSRF, &p.MustChange)
	if e != nil {
		return nil, Expired
	}
	if p.TenantID == nil {
		p.TenantID, e = accountWorkspace(r.Context(), s.Pool, p.UserID)
		if e != nil {
			return nil, e
		}
	}
	if raw := r.Header.Get("X-Project-ID"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return nil, Invalid
		}
		var tenant uuid.UUID
		if err = s.Pool.QueryRow(r.Context(), `SELECT tenant_id FROM project.project WHERE project_id=$1`, id).Scan(&tenant); err != nil {
			return nil, Missing
		}
		var deployment *uuid.UUID
		if raw := r.Header.Get("X-Deployment-ID"); raw != "" {
			dep, err := uuid.Parse(raw)
			if err != nil {
				return nil, Invalid
			}
			deployment = &dep
		}
		if !s.Allowed(r.Context(), p.UserID, "project.read", &tenant, &id, deployment) {
			return nil, Denied
		}
		p.ProjectID = &id
		p.TenantID = &tenant
		p.DeploymentID = deployment
	}
	return p, nil
}
func (s *Service) Allowed(ctx context.Context, user uuid.UUID, permission string, tenant, project, deployment *uuid.UUID) bool {
	return s.AllowedWithDB(ctx, s.Pool, user, permission, tenant, project, deployment)
}

// 项目上下文和动作鉴权共用授权查询。平台管理员须在该项目担任交付负责人，才补授部署权限。
const projectGrantQuery = `
SELECT grant_code.permission_code
FROM project.project p
JOIN project.member m USING(project_id)
JOIN iam.membership tm ON tm.tenant_id=p.tenant_id AND tm.user_id=m.user_id
JOIN iam.tenant t ON t.tenant_id=p.tenant_id
JOIN iam.app_user u ON u.user_id=m.user_id
JOIN iam.role_binding b ON b.project_id=p.project_id AND b.user_id=m.user_id AND b.tenant_id=p.tenant_id
JOIN iam.role ro ON ro.role_id=b.role_id
CROSS JOIN LATERAL (
 SELECT rp.permission_code FROM iam.role_permission rp WHERE rp.role_id=b.role_id
 UNION ALL
 SELECT 'fabric.deploy' WHERE ro.protected AND ro.scope='project' AND ro.name='DL'
 AND EXISTS (SELECT 1 FROM iam.role_binding ab JOIN iam.role ar USING(role_id)
             WHERE ab.user_id=b.user_id AND ab.tenant_id IS NULL AND ab.project_id IS NULL
             AND ar.protected AND ar.scope='platform' AND ar.name='Platform Admin')
) grant_code
WHERE m.user_id=$1 AND p.tenant_id=$2 AND p.project_id=$3 AND m.status='active'
AND u.status='active' AND t.status='active' AND ro.scope IN ('project','deployment')
AND (b.deployment_id IS NULL OR b.deployment_id=$4)
AND ($4::uuid IS NULL OR EXISTS(SELECT 1 FROM project.deployment WHERE deployment_id=$4 AND project_id=p.project_id))`

func (s *Service) ProjectPermissions(ctx context.Context, p *Principal, project, deployment *uuid.UUID) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT DISTINCT permission_code FROM (`+projectGrantQuery+`) grants ORDER BY permission_code`, p.UserID, p.TenantID, project, deployment)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (s *Service) AllowedWithDB(ctx context.Context, db database.DBTX, user uuid.UUID, permission string, tenant, project, deployment *uuid.UUID) bool {
	if project != nil {
		var yes bool
		e := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM (`+projectGrantQuery+`) grants WHERE permission_code=$5)`, user, tenant, project, deployment, permission).Scan(&yes)
		return e == nil && yes
	}
	if deployment != nil {
		return false
	}
	var yes bool
	e := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM iam.role_binding b JOIN iam.role r USING(role_id) JOIN iam.role_permission rp USING(role_id) JOIN iam.app_user u USING(user_id) WHERE b.user_id=$1 AND u.status='active' AND rp.permission_code=$2 AND ((r.scope='platform' AND b.tenant_id IS NULL AND b.project_id IS NULL) OR (r.scope='tenant' AND b.tenant_id=$3 AND b.project_id IS NULL AND EXISTS(SELECT 1 FROM iam.membership m JOIN iam.tenant t USING(tenant_id) WHERE m.user_id=b.user_id AND m.tenant_id=b.tenant_id AND t.status='active'))))`, user, permission, tenant).Scan(&yes)
	return e == nil && yes
}
func SameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return r.Header.Get("Sec-Fetch-Site") != "cross-site"
	}
	u, e := url.Parse(origin)
	return e == nil && strings.EqualFold(u.Host, r.Host) && (u.Scheme == "http" || u.Scheme == "https")
}
func (s *Service) Route(m *http.ServeMux, pattern, permission string, fn Handler) {
	m.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("X-Request-ID", w.Header().Get("X-Request-ID"))
		r = r.WithContext(context.WithValue(r.Context(), auditKey{}, &AuditChange{Before: map[string]any{}, After: map[string]any{}}))
		if r.Method != "GET" && r.Method != "HEAD" && !SameOrigin(r) {
			RespondError(w, Denied)
			return
		}
		p, e := s.Authenticate(r)
		if e != nil {
			RespondError(w, e)
			return
		}
		r = r.WithContext(context.WithValue(r.Context(), principalKey{}, p))
		if r.Method != "GET" && r.Method != "HEAD" && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(p.CSRF)) != 1 {
			RespondError(w, Denied)
			return
		}
		if p.MustChange && r.URL.Path != "/api/v1/auth/password/change" && r.URL.Path != "/api/v1/auth/logout" && r.URL.Path != "/api/v1/auth/session" {
			RespondError(w, &Failure{403, "PASSWORD_CHANGE_REQUIRED", "Change your initial password to continue"})
			return
		}
		var tenant *uuid.UUID
		if raw := r.PathValue("tenant_id"); raw != "" {
			id, err := uuid.Parse(raw)
			if err != nil {
				RespondError(w, Invalid)
				return
			}
			tenant = &id
		}
		if permission != "" && !s.Allowed(r.Context(), p.UserID, permission, tenant, nil, nil) {
			RespondError(w, Denied)
			return
		}
		if e := fn(w, r); e != nil {
			RespondError(w, e)
		}
	})
}
func (s *Service) Public(m *http.ServeMux, pattern string, fn Handler) {
	m.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("X-Request-ID", w.Header().Get("X-Request-ID"))
		r = r.WithContext(context.WithValue(r.Context(), auditKey{}, &AuditChange{Before: map[string]any{}, After: map[string]any{}}))
		if r.Method != "GET" && !SameOrigin(r) {
			RespondError(w, Denied)
			return
		}
		if e := fn(w, r); e != nil {
			RespondError(w, e)
		}
	})
}
func (s *Service) Transaction(r *http.Request, action, target string, fn func(pgx.Tx) error) error {
	tx, e := s.Pool.Begin(r.Context())
	if e != nil {
		return e
	}
	defer tx.Rollback(r.Context())
	if e = fn(tx); e != nil {
		return e
	}
	var actor any
	var tenant any
	if p := Current(r); p != nil {
		actor = p.UserID
		tenant = p.TenantID
	}
	scope := "platform"
	if raw := r.PathValue("tenant_id"); raw != "" {
		tenant = raw
		scope = "tenant"
	} else if strings.HasPrefix(action, "tenant.") {
		tenant = target
		scope = "tenant"
	}
	change, _ := r.Context().Value(auditKey{}).(*AuditChange)
	if change == nil {
		change = &AuditChange{Before: map[string]any{}, After: map[string]any{}}
	}
	if change.Before == nil {
		change.Before = map[string]any{}
	}
	if change.After == nil {
		change.After = map[string]any{}
	}
	if change.Project != nil {
		scope = "project"
	}
	if change.Deployment != nil {
		scope = "deployment"
	}
	if change.Actor != nil {
		actor = *change.Actor
	}
	if change.Target != "" {
		target = change.Target
	}
	_, e = tx.Exec(r.Context(), `INSERT INTO platform.audit_event(event_id,tenant_id,actor_user_id,action,target_type,target_id,scope,request_id,outcome,before_summary,after_summary,project_id,deployment_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,'success',$9,$10,$11,$12)`, uuid.New(), tenant, actor, action, strings.Split(action, ".")[0], target, scope, r.Header.Get("X-Request-ID"), change.Before, change.After, change.Project, change.Deployment)
	if e != nil {
		return e
	}
	return tx.Commit(r.Context())
}

// 一次查询多取一条，所有集合按稳定键进行游标分页；查询条件随游标验证。
type Page struct {
	Items      []json.RawMessage `json:"items"`
	HasMore    bool              `json:"has_more"`
	NextCursor *string           `json:"next_cursor"`
}

// ReadPage shares the canonical cursor implementation with consumers that enrich a bounded page.
func (s *Service) ReadPage(r *http.Request, query string, args ...any) (Page, error) {
	filters := r.URL.Query()
	filters.Del("cursor")
	filters.Del("limit")
	fingerprint := filters.Encode()
	q := r.URL.Query().Get("q")
	cursor := ""
	if raw := r.URL.Query().Get("cursor"); raw != "" {
		b, e := base64.RawURLEncoding.DecodeString(raw)
		var c struct{ Key, Q string }
		if e != nil || json.Unmarshal(b, &c) != nil || c.Q != fingerprint {
			return Page{}, Invalid
		}
		cursor = c.Key
	}
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, e := strconv.Atoi(raw)
		if e != nil || n < 1 || n > 200 {
			return Page{}, Invalid
		}
		limit = n
	}
	params := append([]any{cursor, limit + 1, q}, args...)
	rows, e := s.Pool.Query(r.Context(), query, params...)
	if e != nil {
		return Page{}, e
	}
	defer rows.Close()
	items := []json.RawMessage{}
	keys := []string{}
	for rows.Next() {
		var key string
		var value json.RawMessage
		if e = rows.Scan(&key, &value); e != nil {
			return Page{}, e
		}
		keys = append(keys, key)
		items = append(items, value)
	}
	if e = rows.Err(); e != nil {
		return Page{}, e
	}
	more := len(items) > limit
	var next *string
	if more {
		items = items[:limit]
		b, _ := json.Marshal(struct{ Key, Q string }{keys[limit-1], fingerprint})
		value := base64.RawURLEncoding.EncodeToString(b)
		next = &value
	}
	return Page{Items: items, HasMore: more, NextCursor: next}, nil
}
func (s *Service) List(w http.ResponseWriter, r *http.Request, query string, args ...any) error {
	page, e := s.ReadPage(r, query, args...)
	if e != nil {
		return e
	}
	JSON(w, 200, page)
	return nil
}

func (s *Service) One(w http.ResponseWriter, r *http.Request, query string, args ...any) error {
	var out json.RawMessage
	if e := s.Pool.QueryRow(r.Context(), query, args...).Scan(&out); e != nil {
		return e
	}
	JSON(w, 200, out)
	return nil
}
func (s *Service) Cookie(w http.ResponseWriter, value string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{Name: "keel_session", Value: value, Path: "/", HttpOnly: true, Secure: s.Secure, SameSite: http.SameSiteLaxMode, Expires: expires})
}
