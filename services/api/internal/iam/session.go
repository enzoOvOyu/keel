package iam

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	api "keel/services/api/internal/platform/httpapi"
	"net/http"
	"strings"
	"time"
)

const UserJSON = `jsonb_build_object('user_id',u.user_id,'username',u.username,'display_name',u.display_name,'email',u.email,'status',u.status,'must_change_password',u.must_change_password,'created_at',u.created_at,'last_login_at',u.last_login_at,'revision',u.revision)`
const TenantJSON = `jsonb_build_object('tenant_id',t.tenant_id,'name',t.name,'code',t.code,'status',t.status,'revision',t.revision,'created_at',t.created_at,'member_count',(SELECT count(*) FROM iam.membership WHERE tenant_id=t.tenant_id))`

func (s *Service) Register(m *http.ServeMux) {
	s.Public(m, "POST /api/v1/auth/login", s.login)
	s.Public(m, "GET /api/v1/auth/providers", func(w http.ResponseWriter, r *http.Request) error {
		var providers json.RawMessage
		e := s.Pool.QueryRow(r.Context(), `SELECT coalesce(jsonb_agg(jsonb_build_object('provider_id',provider_id,'display_name',display_name) ORDER BY display_name),'[]') FROM iam.oidc_provider WHERE enabled`).Scan(&providers)
		if e != nil {
			return e
		}
		JSON(w, 200, map[string]any{"local_enabled": true, "providers": providers})
		return nil
	})
	s.Route(m, "GET /api/v1/auth/session", "", func(w http.ResponseWriter, r *http.Request) error { return s.Session(w, r, Current(r)) })
	s.Route(m, "POST /api/v1/auth/logout", "", func(w http.ResponseWriter, r *http.Request) error {
		e := s.Transaction(r, "session.logout", Current(r).SessionID.String(), func(tx pgx.Tx) error {
			_, e := tx.Exec(r.Context(), `DELETE FROM iam.session WHERE session_id=$1`, Current(r).SessionID)
			return e
		})
		if e != nil {
			return e
		}
		s.Cookie(w, "", time.Unix(1, 0))
		OK(w)
		return nil
	})
	s.Route(m, "POST /api/v1/auth/password/change", "", s.changePassword)
	s.Route(m, "POST /api/v1/auth/tenant/switch", "", s.switchTenant)
	s.Route(m, "GET /api/v1/auth/tenants", "", func(w http.ResponseWriter, r *http.Request) error {
		return s.List(w, r, `SELECT t.tenant_id::text,`+TenantJSON+` FROM iam.tenant t JOIN iam.membership m USING(tenant_id) WHERE m.user_id=$4 AND t.tenant_id::text>$1 AND ($3='' OR t.name ILIKE '%'||$3||'%') ORDER BY t.tenant_id::text LIMIT $2`, Current(r).UserID)
	})
	s.Route(m, "GET /api/v1/auth/sessions", "", func(w http.ResponseWriter, r *http.Request) error { return s.sessions(w, r, Current(r).UserID) })
	s.Route(m, "DELETE /api/v1/auth/sessions/{session_id}", "", func(w http.ResponseWriter, r *http.Request) error {
		id, e := ID(r, "session_id")
		if e != nil {
			return e
		}
		e = s.Transaction(r, "session.revoke", id.String(), func(tx pgx.Tx) error {
			tag, e := tx.Exec(r.Context(), `DELETE FROM iam.session WHERE session_id=$1 AND user_id=$2`, id, Current(r).UserID)
			if e == nil && tag.RowsAffected() == 0 {
				return Missing
			}
			return e
		})
		if e == nil {
			OK(w)
		}
		return e
	})
	s.Public(m, "POST /api/v1/auth/invitations/accept", s.acceptInvitation)
	s.registerAdmin(m)
	if s.RegisterExtra != nil {
		s.RegisterExtra(m)
	}
}
func (s *Service) Session(w http.ResponseWriter, r *http.Request, p *Principal) error {
	var user json.RawMessage
	var count int
	permissions := []string{}
	if e := s.Pool.QueryRow(r.Context(), `SELECT `+UserJSON+` FROM iam.app_user u WHERE user_id=$1`, p.UserID).Scan(&user); e != nil {
		return e
	}
	if e := s.Pool.QueryRow(r.Context(), `SELECT count(*) FROM iam.membership m JOIN iam.tenant t USING(tenant_id) WHERE user_id=$1 AND t.status='active'`, p.UserID).Scan(&count); e != nil {
		return e
	}
	rows, e := s.Pool.Query(r.Context(), `SELECT DISTINCT rp.permission_code FROM iam.role_binding b JOIN iam.role ro USING(role_id) JOIN iam.role_permission rp USING(role_id) JOIN iam.permission pe ON pe.code=rp.permission_code WHERE b.user_id=$1 AND ((ro.scope='platform' AND b.tenant_id IS NULL AND pe.scope IN('platform','tenant')) OR (ro.scope='tenant' AND b.tenant_id=$2 AND EXISTS(SELECT 1 FROM iam.membership WHERE user_id=b.user_id AND tenant_id=b.tenant_id))) ORDER BY rp.permission_code`, p.UserID, p.TenantID)
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var code string
		if e = rows.Scan(&code); e != nil {
			return e
		}
		permissions = append(permissions, code)
	}
	if rows.Err() != nil {
		return rows.Err()
	}
	JSON(w, 200, map[string]any{"user": user, "tenant_id": p.TenantID, "tenant_count": count, "csrf_token": p.CSRF, "permissions": permissions})
	return nil
}
func (s *Service) NewSession(w http.ResponseWriter, r *http.Request, user uuid.UUID) error {
	token := Random()
	p := &Principal{UserID: user, SessionID: uuid.New(), CSRF: Random()}
	var hours int
	if e := s.Pool.QueryRow(r.Context(), `SELECT session_hours FROM platform.settings WHERE singleton`).Scan(&hours); e != nil {
		return e
	}
	expires := time.Now().UTC().Add(time.Duration(hours) * time.Hour)
	r = r.WithContext(context.WithValue(r.Context(), principalKey{}, p))
	e := s.Transaction(r, "session.create", user.String(), func(tx pgx.Tx) error {
		var tenants []uuid.UUID
		e := tx.QueryRow(r.Context(), `SELECT coalesce(array_agg(t.tenant_id),'{}') FROM iam.tenant t JOIN iam.membership m USING(tenant_id) WHERE m.user_id=$1 AND t.status='active'`, user).Scan(&tenants)
		if e != nil {
			return e
		}
		if len(tenants) == 1 {
			p.TenantID = &tenants[0]
		}
		_, e = tx.Exec(r.Context(), `INSERT INTO iam.session(session_id,user_id,token_hash,csrf_token,tenant_id,expires_at) VALUES($1,$2,$3,$4,$5,$6)`, p.SessionID, user, Digest(token), p.CSRF, p.TenantID, expires)
		if e != nil {
			return e
		}
		_, e = tx.Exec(r.Context(), `UPDATE iam.app_user SET last_login_at=now() WHERE user_id=$1`, user)
		return e
	})
	if e != nil {
		return e
	}
	s.Cookie(w, token, expires)
	return s.Session(w, r, p)
}
func (s *Service) login(w http.ResponseWriter, r *http.Request) error {
	var in api.Credentials
	if Decode(r, &in) != nil || len(in.Username) > 254 || len(in.Password) > 1024 {
		return Invalid
	}
	name := strings.ToLower(strings.TrimSpace(in.Username))
	var failures int
	if e := s.Pool.QueryRow(r.Context(), `SELECT coalesce((SELECT attempts FROM iam.rate_limit WHERE bucket=$1 AND window_start>now()-interval '15 minutes'),0)`, "login:"+name).Scan(&failures); e != nil {
		return e
	}
	if failures >= 20 {
		w.Header().Set("Retry-After", "900")
		return &Failure{429, "RATE_LIMITED", "Too many failed attempts; try again later"}
	}
	var id uuid.UUID
	var hash, status string
	e := s.Pool.QueryRow(r.Context(), `SELECT user_id,coalesce(password_hash,''),status FROM iam.app_user WHERE username=$1`, name).Scan(&id, &hash, &status)
	if e != nil || status != "active" || !VerifyPassword(in.Password, hash) {
		_, err := s.Pool.Exec(r.Context(), `INSERT INTO iam.rate_limit(bucket,attempts,window_start) VALUES($1,1,now()) ON CONFLICT(bucket) DO UPDATE SET attempts=CASE WHEN iam.rate_limit.window_start<now()-interval '15 minutes' THEN 1 ELSE iam.rate_limit.attempts+1 END,window_start=CASE WHEN iam.rate_limit.window_start<now()-interval '15 minutes' THEN now() ELSE iam.rate_limit.window_start END`, "login:"+name)
		if err != nil {
			return err
		}
		return Expired
	}
	if _, e = s.Pool.Exec(r.Context(), `DELETE FROM iam.rate_limit WHERE bucket=$1`, "login:"+name); e != nil {
		return e
	}
	return s.NewSession(w, r, id)
}
func (s *Service) changePassword(w http.ResponseWriter, r *http.Request) error {
	var in api.PasswordChange
	if Decode(r, &in) != nil || len(in.NewPassword) < 12 || len(in.NewPassword) > 1024 {
		return Invalid
	}
	p := Current(r)
	var hash string
	if e := s.Pool.QueryRow(r.Context(), `SELECT coalesce(password_hash,'') FROM iam.app_user WHERE user_id=$1`, p.UserID).Scan(&hash); e != nil {
		return e
	}
	if !VerifyPassword(in.CurrentPassword, hash) {
		return Expired
	}
	next := HashPassword(in.NewPassword)
	e := s.Transaction(r, "user.password.change", p.UserID.String(), func(tx pgx.Tx) error {
		tag, e := tx.Exec(r.Context(), `UPDATE iam.app_user SET password_hash=$1,must_change_password=false,revision=revision+1 WHERE user_id=$2 AND password_hash=$3`, next, p.UserID, hash)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return Conflict
		}
		_, e = tx.Exec(r.Context(), `DELETE FROM iam.session WHERE user_id=$1 AND session_id<>$2`, p.UserID, p.SessionID)
		return e
	})
	if e == nil {
		OK(w)
	}
	return e
}
func (s *Service) switchTenant(w http.ResponseWriter, r *http.Request) error {
	var in api.TenantSwitch
	if Decode(r, &in) != nil {
		return Invalid
	}
	p := Current(r)
	e := s.Transaction(r, "session.tenant.switch", in.TenantId.String(), func(tx pgx.Tx) error {
		tag, e := tx.Exec(r.Context(), `UPDATE iam.session SET tenant_id=$1,project_id=NULL,deployment_id=NULL,context_revision=context_revision+1 WHERE session_id=$2 AND EXISTS(SELECT 1 FROM iam.membership m JOIN iam.tenant t USING(tenant_id) WHERE m.user_id=$3 AND m.tenant_id=$1 AND t.status='active')`, in.TenantId, p.SessionID, p.UserID)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return Denied
		}
		return nil
	})
	if e != nil {
		return e
	}
	p.TenantID = &in.TenantId
	return s.Session(w, r, p)
}
func (s *Service) sessions(w http.ResponseWriter, r *http.Request, user uuid.UUID) error {
	return s.List(w, r, `SELECT session_id::text,jsonb_build_object('session_id',session_id,'created_at',created_at,'expires_at',expires_at,'current',session_id=$5) FROM iam.session WHERE user_id=$4 AND expires_at>now() AND session_id::text>$1 AND $3='' ORDER BY session_id::text LIMIT $2`, user, Current(r).SessionID)
}
func (s *Service) acceptInvitation(w http.ResponseWriter, r *http.Request) error {
	var in api.InvitationAccept
	if Decode(r, &in) != nil || len(in.Password) < 12 || len(in.Password) > 1024 {
		return Invalid
	}
	hash := HashPassword(in.Password)
	e := s.Transaction(r, "invitation.accept", "", func(tx pgx.Tx) error {
		var user uuid.UUID
		e := tx.QueryRow(r.Context(), `UPDATE iam.invitation SET status='accepted' WHERE token_hash=$1 AND status='pending' AND expires_at>now() RETURNING user_id`, Digest(in.Token)).Scan(&user)
		if e != nil {
			return Invalid
		}
		if change, ok := r.Context().Value(auditKey{}).(*AuditChange); ok {
			change.Actor = &user
			change.Target = user.String()
		}
		tag, e := tx.Exec(r.Context(), `UPDATE iam.app_user SET password_hash=$1,status='active',must_change_password=false,revision=revision+1 WHERE user_id=$2 AND status='invited'`, hash, user)
		return Changed(tag.RowsAffected(), e)
	})
	if e == nil {
		OK(w)
	}
	return e
}
