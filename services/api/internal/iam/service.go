// Package iam 拥有身份、会话、角色与作用域绑定；平台管理员不会自动成为项目成员。
package iam

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/auth"
	"strings"
	"time"
)

var ErrDenied = errors.New("FORBIDDEN")
var ErrCredentials = errors.New("INVALID_CREDENTIALS")
var ErrConflict = errors.New("CONFLICT")
var ErrUnavailable = errors.New("DEPENDENCY_UNAVAILABLE")
var ErrRateLimit = errors.New("RATE_LIMITED")

type User struct {
	Revision    int64     `json:"revision"`
	ID          uuid.UUID `json:"user_id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	Email       string    `json:"email"`
	Status      string    `json:"status"`
	MustChange  bool      `json:"must_change_password"`
	CreatedAt   time.Time `json:"created_at"`
}
type Tenant struct {
	ID        uuid.UUID `json:"tenant_id"`
	Name      string    `json:"name"`
	Code      string    `json:"code"`
	Status    string    `json:"status"`
	Revision  int64     `json:"revision"`
	CreatedAt time.Time `json:"created_at"`
}
type Role struct {
	ID          uuid.UUID  `json:"role_id"`
	Name        string     `json:"name"`
	Scope       string     `json:"scope"`
	TenantID    *uuid.UUID `json:"tenant_id"`
	Protected   bool       `json:"protected"`
	Permissions []string   `json:"permissions"`
	Revision    int64      `json:"revision"`
}
type Principal struct {
	User        User       `json:"user"`
	TenantID    *uuid.UUID `json:"tenant_id"`
	CSRF        string     `json:"csrf_token"`
	Permissions []string   `json:"permissions"`
	TenantCount int        `json:"tenant_count"`
	SessionID   uuid.UUID  `json:"-"`
}
type Binding struct {
	ID           uuid.UUID  `json:"binding_id"`
	UserID       uuid.UUID  `json:"user_id"`
	RoleID       uuid.UUID  `json:"role_id"`
	TenantID     *uuid.UUID `json:"tenant_id"`
	ProjectID    *uuid.UUID `json:"project_id"`
	DeploymentID *uuid.UUID `json:"deployment_id"`
}
type Audit struct {
	Permission                                       string
	SessionID                                        uuid.UUID
	Actor                                            *uuid.UUID
	Tenant                                           *uuid.UUID
	RequestID, Action, TargetType, TargetID, Outcome string
	Before, After                                    any
}
type ProjectAccess interface {
	ValidateScope(context.Context, uuid.UUID, uuid.UUID, *uuid.UUID) error
}
type Service struct {
	Pool       *pgxpool.Pool
	Projects   ProjectAccess
	SessionTTL time.Duration
}
type DB interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

func AppendAudit(ctx context.Context, tx DB, a Audit) error {
	before, _ := json.Marshal(a.Before)
	after, _ := json.Marshal(a.After)
	if a.Before == nil {
		before = []byte(`{}`)
	}
	if a.After == nil {
		after = []byte(`{}`)
	}
	scope := "platform"
	if a.Tenant != nil {
		scope = "tenant"
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.audit_event(event_id,tenant_id,actor_user_id,action,target_type,target_id,scope,request_id,outcome,before_summary,after_summary) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, uuid.New(), a.Tenant, a.Actor, a.Action, a.TargetType, a.TargetID, scope, a.RequestID, a.Outcome, before, after)
	return err
}

// 所有管理员权限变更在同一事务锁下检查不变量，防止两个并发请求各自移除最后管理员。
func (s *Service) Mutate(ctx context.Context, a Audit, fn func(pgx.Tx) error) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(81234001)`); err != nil {
		return err
	}
	if a.Permission != "" && a.Actor != nil {
		var allowed bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM iam.session s JOIN iam.app_user u USING(user_id) WHERE s.session_id=$1 AND u.user_id=$2 AND u.status='active' AND s.expires_at>now() AND ($3='authenticated' OR EXISTS(SELECT 1 FROM iam.role_binding b JOIN iam.role_permission p USING(role_id) JOIN iam.role r USING(role_id) WHERE b.user_id=u.user_id AND b.project_id IS NULL AND ((p.permission_code=$3 AND ((r.scope='platform' AND b.tenant_id IS NULL) OR (r.scope='tenant' AND b.tenant_id=$4 AND s.tenant_id=$4))) OR ($3 LIKE 'tenant.%' AND p.permission_code='platform.tenants.manage' AND b.tenant_id IS NULL)))))`, a.SessionID, a.Actor, a.Permission, a.Tenant).Scan(&allowed)
		if err != nil {
			return err
		}
		if !allowed {
			return ErrDenied
		}
	}
	if err = fn(tx); err != nil {
		return err
	}
	if err = checkAdmins(ctx, tx); err != nil {
		return err
	}
	if err = AppendAudit(ctx, tx, a); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func checkAdmins(ctx context.Context, tx pgx.Tx) error {
	var ok bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM iam.role_binding b JOIN iam.app_user u USING(user_id) JOIN iam.role_permission p USING(role_id) WHERE u.status='active' AND b.tenant_id IS NULL AND b.project_id IS NULL AND p.permission_code='platform.roles.manage')`).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: LAST_ADMIN", ErrConflict)
	}
	err = tx.QueryRow(ctx, `SELECT NOT EXISTS(SELECT 1 FROM iam.tenant t WHERE NOT EXISTS(SELECT 1 FROM iam.role_binding b JOIN iam.app_user u USING(user_id) JOIN iam.membership m ON m.user_id=b.user_id AND m.tenant_id=b.tenant_id JOIN iam.role_permission p USING(role_id) WHERE b.tenant_id=t.tenant_id AND b.project_id IS NULL AND u.status='active' AND p.permission_code='tenant.roles.manage'))`).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: LAST_TENANT_ADMIN", ErrConflict)
	}
	return nil
}
func (s *Service) Bootstrap(ctx context.Context, username, password string) error {
	hash, err := auth.Hash(password)
	if err != nil {
		return err
	}
	username = strings.ToLower(strings.TrimSpace(username))
	if username == "" {
		return errors.New("username required")
	}
	return s.Mutate(ctx, Audit{Action: "bootstrap_admin", TargetType: "user", TargetID: username, RequestID: "deployment", Outcome: "success"}, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM iam.bootstrap_guard) OR EXISTS(SELECT 1 FROM iam.app_user)`).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return ErrConflict
		}
		id := uuid.New()
		if _, err := tx.Exec(ctx, `INSERT INTO iam.app_user(user_id,username,display_name,email,password_hash,must_change_password) VALUES($1,$2,$2,'',$3,true)`, id, username, hash); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO iam.role_binding(binding_id,user_id,role_id) SELECT $1,$2,role_id FROM iam.role WHERE name='Platform Admin' AND protected`, uuid.New(), id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO iam.bootstrap_guard DEFAULT VALUES`)
		return err
	})
}
func (s *Service) RateLimit(ctx context.Context, bucket string, max int) error {
	var n int
	err := s.Pool.QueryRow(ctx, `INSERT INTO iam.rate_limit(bucket,attempts,window_start) VALUES($1,1,now()) ON CONFLICT(bucket) DO UPDATE SET attempts=CASE WHEN iam.rate_limit.window_start<now()-interval '15 minutes' THEN 1 ELSE iam.rate_limit.attempts+1 END,window_start=CASE WHEN iam.rate_limit.window_start<now()-interval '15 minutes' THEN now() ELSE iam.rate_limit.window_start END RETURNING attempts`, bucket).Scan(&n)
	if err != nil {
		return err
	}
	if n > max {
		return ErrRateLimit
	}
	return nil
}
func (s *Service) Login(ctx context.Context, username, password, ip, requestID string) (string, Principal, error) {
	username = strings.ToLower(strings.TrimSpace(username))
	if err := s.RateLimit(ctx, "login-ip:"+ip, 120); err != nil {
		return "", Principal{}, err
	}
	if err := s.RateLimit(ctx, "login-user:"+base64.RawURLEncoding.EncodeToString(auth.Digest(username)), 10); err != nil {
		return "", Principal{}, err
	}
	var id uuid.UUID
	var hash, status string
	err := s.Pool.QueryRow(ctx, `SELECT user_id,coalesce(password_hash,''),status FROM iam.app_user WHERE username=$1`, username).Scan(&id, &hash, &status)
	valid := false
	if err == nil && hash != "" {
		valid = auth.Verify(hash, password)
	} else {
		_ = auth.Verify(dummyHash, password)
	}
	if !valid || status != "active" {
		if e := AppendAudit(ctx, s.Pool, Audit{Action: "login", TargetType: "session", RequestID: requestID, Outcome: "denied"}); e != nil {
			return "", Principal{}, e
		}
		return "", Principal{}, ErrCredentials
	}
	raw, principal, err := s.NewSession(ctx, id, requestID)
	if err == nil {
		// 成功登录清除账号失败计数；IP 总请求限流仍保留，防止消耗密码哈希资源。
		if _, clearErr := s.Pool.Exec(ctx, `DELETE FROM iam.rate_limit WHERE bucket=$1`, "login-user:"+base64.RawURLEncoding.EncodeToString(auth.Digest(username))); clearErr != nil {
			return "", Principal{}, clearErr
		}
	}
	return raw, principal, err
}

const dummyHash = "$argon2id$v=19$m=65536,t=3,p=2$MDEyMzQ1Njc4OWFiY2RlZg$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

func (s *Service) NewSession(ctx context.Context, user uuid.UUID, requestID string) (string, Principal, error) {
	raw, csrf := auth.Token(), auth.Token()
	ttl := s.SessionTTL
	var hours int
	if e := s.Pool.QueryRow(ctx, `SELECT session_hours FROM platform.settings`).Scan(&hours); e == nil {
		ttl = time.Duration(hours) * time.Hour
	}
	if ttl == 0 {
		ttl = 8 * time.Hour
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return "", Principal{}, err
	}
	defer tx.Rollback(ctx)
	var active bool
	if err = tx.QueryRow(ctx, `SELECT status='active' FROM iam.app_user WHERE user_id=$1 FOR UPDATE`, user).Scan(&active); err != nil || !active {
		return "", Principal{}, ErrCredentials
	}
	var tenant *uuid.UUID
	err = tx.QueryRow(ctx, `SELECT tenant_id FROM iam.membership JOIN iam.tenant USING(tenant_id) WHERE user_id=$1 AND status='active' ORDER BY tenant_id LIMIT 1`, user).Scan(&tenant)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", Principal{}, err
	}
	// 被挂起租户的普通成员不能通过无租户会话恢复写权限；全局管理员仍保留恢复入口。
	var allowed bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM iam.role_binding b JOIN iam.role_permission p USING(role_id) WHERE user_id=$1 AND tenant_id IS NULL AND p.permission_code LIKE 'platform.%') OR EXISTS(SELECT 1 FROM iam.membership JOIN iam.tenant USING(tenant_id) WHERE user_id=$1 AND status='active')`, user).Scan(&allowed); err != nil {
		return "", Principal{}, err
	}
	if !allowed {
		return "", Principal{}, ErrDenied
	}
	_, err = tx.Exec(ctx, `INSERT INTO iam.session(session_id,user_id,token_hash,csrf_token,tenant_id,expires_at) VALUES($1,$2,$3,$4,$5,$6)`, uuid.New(), user, auth.Digest(raw), csrf, tenant, time.Now().Add(ttl))
	if err != nil {
		return "", Principal{}, err
	}
	if _, err = tx.Exec(ctx, `UPDATE iam.app_user SET last_login_at=now() WHERE user_id=$1`, user); err != nil {
		return "", Principal{}, err
	}
	if err = AppendAudit(ctx, tx, Audit{Actor: &user, Tenant: tenant, Action: "login", TargetType: "session", RequestID: requestID, Outcome: "success"}); err != nil {
		return "", Principal{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return "", Principal{}, err
	}
	p, err := s.Authenticate(ctx, raw)
	return raw, p, err
}
func (s *Service) Authenticate(ctx context.Context, raw string) (Principal, error) {
	var p Principal
	if len(raw) < 32 || len(raw) > 128 {
		return p, ErrCredentials
	}
	err := s.Pool.QueryRow(ctx, `SELECT u.user_id,u.username,u.display_name,u.email,u.status,u.must_change_password,u.created_at,u.revision,s.session_id,s.tenant_id,s.csrf_token FROM iam.session s JOIN iam.app_user u USING(user_id) LEFT JOIN iam.tenant t USING(tenant_id) WHERE s.token_hash=$1 AND s.expires_at>now() AND s.last_seen_at>now()-interval '30 minutes' AND u.status='active' AND (s.tenant_id IS NULL OR (t.status='active' AND EXISTS(SELECT 1 FROM iam.membership m WHERE m.user_id=s.user_id AND m.tenant_id=s.tenant_id)))`, auth.Digest(raw)).Scan(&p.User.ID, &p.User.Username, &p.User.DisplayName, &p.User.Email, &p.User.Status, &p.User.MustChange, &p.User.CreatedAt, &p.User.Revision, &p.SessionID, &p.TenantID, &p.CSRF)
	if err != nil {
		return p, ErrCredentials
	}
	p.Permissions = []string{}
	rows, err := s.Pool.Query(ctx, `SELECT DISTINCT rp.permission_code FROM iam.role_binding b JOIN iam.role r USING(role_id) JOIN iam.role_permission rp USING(role_id) WHERE b.user_id=$1 AND b.project_id IS NULL AND b.deployment_id IS NULL AND ((r.scope='platform' AND b.tenant_id IS NULL) OR (r.scope='tenant' AND b.tenant_id=$2)) ORDER BY 1`, p.User.ID, p.TenantID)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	for rows.Next() {
		var code string
		if err = rows.Scan(&code); err != nil {
			return p, err
		}
		p.Permissions = append(p.Permissions, code)
	}
	if err = rows.Err(); err != nil {
		return p, err
	}
	if err = s.Pool.QueryRow(ctx, `SELECT count(*) FROM iam.membership WHERE user_id=$1`, p.User.ID).Scan(&p.TenantCount); err != nil {
		return p, err
	}
	_, err = s.Pool.Exec(ctx, `UPDATE iam.session SET last_seen_at=now() WHERE session_id=$1`, p.SessionID)
	return p, err
}
func (p Principal) Has(code string) bool {
	for _, c := range p.Permissions {
		if c == code {
			return true
		}
	}
	return false
}
func (s *Service) AuthorizeProject(ctx context.Context, p Principal, tenant, project uuid.UUID, deployment *uuid.UUID, code string) error {
	if p.TenantID == nil || *p.TenantID != tenant || s.Projects == nil {
		return ErrDenied
	}
	if err := s.Projects.ValidateScope(ctx, tenant, project, deployment); err != nil {
		return ErrDenied
	}
	var ok bool
	err := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM iam.membership m JOIN iam.role_binding b ON b.user_id=m.user_id AND b.tenant_id=m.tenant_id JOIN iam.role_permission rp USING(role_id) WHERE m.user_id=$1 AND m.tenant_id=$2 AND b.project_id=$3 AND (b.deployment_id IS NULL OR b.deployment_id=$4) AND rp.permission_code=$5)`, p.User.ID, tenant, project, deployment, code).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return ErrDenied
	}
	return nil
}
func (s *Service) Grant(ctx context.Context, tx pgx.Tx, b Binding) error {
	var scope string
	var owner *uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT scope,tenant_id FROM iam.role WHERE role_id=$1`, b.RoleID).Scan(&scope, &owner); err != nil {
		return err
	}
	if scope == "platform" {
		if b.TenantID != nil || b.ProjectID != nil || b.DeploymentID != nil {
			return ErrDenied
		}
	} else {
		if b.TenantID == nil || (owner != nil && *owner != *b.TenantID) {
			return ErrDenied
		}
		var member bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM iam.membership WHERE tenant_id=$1 AND user_id=$2)`, b.TenantID, b.UserID).Scan(&member); err != nil {
			return err
		}
		if !member {
			return ErrDenied
		}
		if scope == "tenant" && (b.ProjectID != nil || b.DeploymentID != nil) {
			return ErrDenied
		}
		if scope == "project" || scope == "deployment" {
			if b.ProjectID == nil || s.Projects == nil {
				return ErrUnavailable
			}
			if scope == "deployment" && b.DeploymentID == nil {
				return ErrDenied
			}
			if err := s.Projects.ValidateScope(ctx, *b.TenantID, *b.ProjectID, b.DeploymentID); err != nil {
				return ErrDenied
			}
		}
	}
	_, err := tx.Exec(ctx, `INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id,project_id,deployment_id) VALUES($1,$2,$3,$4,$5,$6)`, b.ID, b.UserID, b.RoleID, b.TenantID, b.ProjectID, b.DeploymentID)
	return err
}
