package iam

import (
	"context"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	api "keel/services/api/internal/platform/httpapi"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"time"
)

const RoleJSON = `jsonb_build_object('role_id',ro.role_id,'name',ro.name,'description',ro.description,'scope',ro.scope,'tenant_id',ro.tenant_id,'protected',ro.protected,'revision',ro.revision,'binding_count',(SELECT count(*) FROM iam.role_binding WHERE role_id=ro.role_id),'permissions',coalesce((SELECT jsonb_agg(permission_code ORDER BY permission_code) FROM iam.role_permission WHERE role_id=ro.role_id),'[]'))`
const BindingJSON = `to_jsonb(b)||jsonb_build_object('user_name',u.display_name,'role_name',ro.name,'tenant_name',t.name)`
const bindingFrom = ` FROM iam.role_binding b JOIN iam.app_user u USING(user_id) JOIN iam.role ro USING(role_id) LEFT JOIN iam.tenant t ON t.tenant_id=b.tenant_id `

func Text(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
func Changed(n int64, e error) error {
	if e != nil {
		return e
	}
	if n != 1 {
		return Conflict
	}
	return nil
}

const AuditJSON = `to_jsonb(e)||jsonb_build_object('actor_name',(SELECT coalesce(nullif(display_name,''),username) FROM iam.app_user WHERE user_id=e.actor_user_id),'target_name',coalesce(e.after_summary->>'name',e.after_summary->>'display_name',e.before_summary->>'name'))`
const AuditCursor = `(to_char(e.occurred_at AT TIME ZONE 'UTC','YYYY-MM-DD HH24:MI:SS.US')||'|'||e.event_id::text)`

func (s *Service) registerAdmin(m *http.ServeMux) {
	s.Route(m, "GET /api/v1/admin/tenants", "platform.tenants.read", func(w http.ResponseWriter, r *http.Request) error {
		return s.List(w, r, `SELECT t.tenant_id::text,`+TenantJSON+` FROM iam.tenant t WHERE t.tenant_id::text>$1 AND ($3='' OR t.name ILIKE '%'||$3||'%' OR t.code ILIKE '%'||$3||'%') ORDER BY t.tenant_id::text LIMIT $2`)
	})
	for _, prefix := range []string{"/admin/tenants", "/tenants"} {
		permission := "platform.tenants.read"
		if prefix == "/tenants" {
			permission = "tenant.settings.read"
		}
		s.Route(m, "GET /api/v1"+prefix+"/{tenant_id}", permission, func(w http.ResponseWriter, r *http.Request) error {
			id, e := ID(r, "tenant_id")
			if e != nil {
				return e
			}
			return s.One(w, r, `SELECT `+TenantJSON+` FROM iam.tenant t WHERE tenant_id=$1`, id)
		})
	}
	s.Route(m, "POST /api/v1/admin/tenants", "platform.tenants.manage", s.saveTenant)
	s.Route(m, "PATCH /api/v1/admin/tenants/{tenant_id}", "platform.tenants.manage", s.saveTenant)
	for _, action := range []string{"suspend", "activate"} {
		s.Route(m, "POST /api/v1/admin/tenants/{tenant_id}/"+action, "platform.tenants.manage", func(w http.ResponseWriter, r *http.Request) error {
			id, e := ID(r, "tenant_id")
			if e != nil {
				return e
			}
			status := "active"
			if action == "suspend" {
				status = "suspended"
			}
			e = s.Transaction(r, "tenant."+action, id.String(), func(tx pgx.Tx) error {
				tag, e := tx.Exec(r.Context(), `UPDATE iam.tenant SET status=$1,revision=revision+1 WHERE tenant_id=$2`, status, id)
				if e = Changed(tag.RowsAffected(), e); e != nil {
					return e
				}
				if action == "suspend" {
					_, e = tx.Exec(r.Context(), `DELETE FROM iam.session WHERE tenant_id=$1`, id)
				}
				return e
			})
			if e == nil {
				OK(w)
			}
			return e
		})
	}
	s.Route(m, "GET /api/v1/admin/users", "platform.users.read", func(w http.ResponseWriter, r *http.Request) error {
		return s.List(w, r, `SELECT u.user_id::text,`+UserJSON+` FROM iam.app_user u WHERE u.user_id::text>$1 AND ($3='' OR u.display_name ILIKE '%'||$3||'%' OR u.username ILIKE '%'||$3||'%' OR u.email ILIKE '%'||$3||'%') ORDER BY u.user_id::text LIMIT $2`)
	})
	s.Route(m, "GET /api/v1/admin/users/{user_id}", "platform.users.read", func(w http.ResponseWriter, r *http.Request) error {
		id, e := ID(r, "user_id")
		if e != nil {
			return e
		}
		return s.One(w, r, `SELECT `+UserJSON+` FROM iam.app_user u WHERE user_id=$1`, id)
	})
	s.Route(m, "PATCH /api/v1/admin/users/{user_id}", "platform.users.manage", func(w http.ResponseWriter, r *http.Request) error {
		var in api.UserWrite
		if Decode(r, &in) != nil || strings.TrimSpace(in.DisplayName) == "" {
			return Invalid
		}
		if _, e := mail.ParseAddress(string(in.Email)); e != nil {
			return Invalid
		}
		id, e := ID(r, "user_id")
		if e != nil {
			return e
		}
		rev, e := Revision(r)
		if e != nil {
			return e
		}
		Audit(r, nil, map[string]any{"display_name": in.DisplayName, "email": in.Email})
		e = s.Transaction(r, "user.update", id.String(), func(tx pgx.Tx) error {
			tag, e := tx.Exec(r.Context(), `UPDATE iam.app_user SET display_name=$1,email=$2,revision=revision+1 WHERE user_id=$3 AND revision=$4`, in.DisplayName, in.Email, id, rev)
			return Changed(tag.RowsAffected(), e)
		})
		if e != nil {
			return e
		}
		return s.One(w, r, `SELECT `+UserJSON+` FROM iam.app_user u WHERE user_id=$1`, id)
	})
	s.Route(m, "GET /api/v1/admin/users/{user_id}/tenants", "platform.users.read", func(w http.ResponseWriter, r *http.Request) error {
		id, e := ID(r, "user_id")
		if e != nil {
			return e
		}
		return s.List(w, r, `SELECT t.tenant_id::text,`+TenantJSON+` FROM iam.tenant t JOIN iam.membership m USING(tenant_id) WHERE m.user_id=$4 AND t.tenant_id::text>$1 AND ($3='' OR t.name ILIKE '%'||$3||'%') ORDER BY t.tenant_id::text LIMIT $2`, id)
	})
	s.Route(m, "GET /api/v1/admin/users/{user_id}/sessions", "platform.users.read", func(w http.ResponseWriter, r *http.Request) error {
		id, e := ID(r, "user_id")
		if e != nil {
			return e
		}
		return s.sessions(w, r, id)
	})
	for _, action := range []string{"activate", "deactivate", "sessions/revoke"} {
		s.Route(m, "POST /api/v1/admin/users/{user_id}/"+action, "platform.users.manage", func(w http.ResponseWriter, r *http.Request) error {
			id, e := ID(r, "user_id")
			if e != nil {
				return e
			}
			e = s.Transaction(r, "user."+action, id.String(), func(tx pgx.Tx) error {
				return ProtectAdmins(r.Context(), tx, func() error {
					if action != "sessions/revoke" {
						status := "active"
						if action == "deactivate" {
							status = "inactive"
						}
						tag, e := tx.Exec(r.Context(), `UPDATE iam.app_user SET status=$1,revision=revision+1 WHERE user_id=$2 AND status<>'invited'`, status, id)
						if e = Changed(tag.RowsAffected(), e); e != nil {
							return e
						}
					}
					if action != "activate" {
						_, e := tx.Exec(r.Context(), `DELETE FROM iam.session WHERE user_id=$1`, id)
						return e
					}
					return nil
				})
			})
			if e == nil {
				OK(w)
			}
			return e
		})
	}
	s.Route(m, "POST /api/v1/admin/users/invitations", "platform.users.manage", s.invite)
	s.registerRoles(m)
	for _, prefix := range []string{"/admin/tenants", "/tenants"} {
		s.Route(m, "GET /api/v1"+prefix+"/{tenant_id}/members", "tenant.members.read", s.members)
		s.Route(m, "POST /api/v1"+prefix+"/{tenant_id}/members", "tenant.members.manage", s.addMember)
		s.Route(m, "DELETE /api/v1"+prefix+"/{tenant_id}/members/{user_id}", "tenant.members.manage", s.removeMember)
	}
	s.Route(m, "GET /api/v1/admin/audit-events", "platform.audit.read", func(w http.ResponseWriter, r *http.Request) error {
		query := `SELECT ` + AuditCursor + `,` + AuditJSON + ` FROM platform.audit_event e WHERE ($1='' OR ` + AuditCursor + `<$1) AND ($3='' OR action ILIKE '%'||$3||'%' OR request_id=$3 OR target_id=$3)`
		args := []any{}
		for _, key := range []string{"actor_user_id", "tenant_id", "action", "outcome", "target_type", "target_id", "request_id"} {
			if value := r.URL.Query().Get(key); value != "" {
				args = append(args, value)
				query += fmt.Sprintf(" AND e.%s::text=$%d", key, len(args)+3)
			}
		}
		for _, bound := range []struct{ key, operator string }{{"from", ">="}, {"to", "<="}} {
			if value := r.URL.Query().Get(bound.key); value != "" {
				date, err := time.Parse(time.RFC3339Nano, value)
				if err != nil {
					return Invalid
				}
				args = append(args, date)
				query += fmt.Sprintf(" AND e.occurred_at%s$%d", bound.operator, len(args)+3)
			}
		}
		return s.List(w, r, query+` ORDER BY occurred_at DESC,event_id DESC LIMIT $2`, args...)
	})
	s.Route(m, "GET /api/v1/admin/audit-events/{event_id}", "platform.audit.read", func(w http.ResponseWriter, r *http.Request) error {
		id, e := ID(r, "event_id")
		if e != nil {
			return e
		}
		return s.One(w, r, `SELECT `+AuditJSON+` FROM platform.audit_event e WHERE event_id=$1`, id)
	})
}
func ProtectAdmins(ctx context.Context, tx pgx.Tx, fn func() error) error {
	if _, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(71001)`); e != nil {
		return e
	}
	counts := func() (map[string]int, error) {
		rows, e := tx.Query(ctx, `SELECT coalesce(b.tenant_id::text,'platform'),count(DISTINCT b.user_id) FROM iam.role_binding b JOIN iam.app_user u USING(user_id) JOIN iam.role ro USING(role_id) JOIN iam.role_permission rp USING(role_id) WHERE u.status='active' AND ((ro.scope='platform' AND b.tenant_id IS NULL AND rp.permission_code='platform.roles.manage') OR (ro.scope='tenant' AND rp.permission_code='tenant.members.manage' AND EXISTS(SELECT 1 FROM iam.membership m WHERE m.user_id=b.user_id AND m.tenant_id=b.tenant_id))) GROUP BY b.tenant_id`)
		if e != nil {
			return nil, e
		}
		defer rows.Close()
		out := map[string]int{}
		for rows.Next() {
			var key string
			var n int
			if e = rows.Scan(&key, &n); e != nil {
				return nil, e
			}
			out[key] = n
		}
		return out, rows.Err()
	}
	before, e := counts()
	if e != nil {
		return e
	}
	if e = fn(); e != nil {
		return e
	}
	after, e := counts()
	if e != nil {
		return e
	}
	for scope, n := range before {
		if n > 0 && after[scope] == 0 {
			return &Failure{409, "LAST_ADMIN", "Keep at least one active administrator in this scope"}
		}
	}
	return nil
}
func (s *Service) saveTenant(w http.ResponseWriter, r *http.Request) error {
	var in api.TenantWrite
	if Decode(r, &in) != nil || strings.TrimSpace(in.Name) == "" || len(in.Name) > 120 || !regexp.MustCompile(`^[a-z][a-z0-9_-]{1,62}$`).MatchString(in.Code) {
		return Invalid
	}
	id := uuid.New()
	rev := int64(0)
	var e error
	if r.Method == "PATCH" {
		id, e = ID(r, "tenant_id")
		if e != nil {
			return e
		}
		rev, e = Revision(r)
		if e != nil {
			return e
		}
	}
	Audit(r, nil, map[string]any{"name": in.Name, "code": in.Code})
	e = s.Transaction(r, "tenant.save", id.String(), func(tx pgx.Tx) error {
		if r.Method == "POST" {
			_, e := tx.Exec(r.Context(), `INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1,$2,$3)`, id, in.Name, in.Code)
			if e != nil {
				return e
			}
			tag, e := tx.Exec(r.Context(), `INSERT INTO iam.membership SELECT $1,user_id FROM iam.app_user WHERE user_id=$2 AND status='active'`, id, in.AdminUserId)
			if e = Changed(tag.RowsAffected(), e); e != nil {
				return e
			}
			_, e = tx.Exec(r.Context(), `INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id) SELECT $1,$2,role_id,$3 FROM iam.role WHERE protected AND scope='tenant' AND name='Tenant Admin'`, uuid.New(), in.AdminUserId, id)
			return e
		}
		tag, e := tx.Exec(r.Context(), `UPDATE iam.tenant SET name=$1,code=$2,revision=revision+1 WHERE tenant_id=$3 AND revision=$4`, in.Name, in.Code, id, rev)
		return Changed(tag.RowsAffected(), e)
	})
	if e != nil {
		return e
	}
	return s.One(w, r, `SELECT `+TenantJSON+` FROM iam.tenant t WHERE tenant_id=$1`, id)
}
func (s *Service) invite(w http.ResponseWriter, r *http.Request) error {
	var in api.InvitationWrite
	if Decode(r, &in) != nil || strings.TrimSpace(in.DisplayName) == "" || len(in.Username) > 254 || len(in.Username) < 2 {
		return Invalid
	}
	if _, e := mail.ParseAddress(in.Email); e != nil {
		return Invalid
	}
	if in.RoleId != nil && !s.Allowed(r.Context(), Current(r).UserID, "platform.roles.manage", nil, nil, nil) {
		return Denied
	}
	token := Random()
	id, user := uuid.New(), uuid.New()
	expires := time.Now().UTC().Add(24 * time.Hour)
	e := s.Transaction(r, "user.invite", user.String(), func(tx pgx.Tx) error {
		_, e := tx.Exec(r.Context(), `INSERT INTO iam.app_user(user_id,username,display_name,email,status) VALUES($1,$2,$3,$4,'invited')`, user, strings.ToLower(strings.TrimSpace(in.Username)), in.DisplayName, in.Email)
		if e != nil {
			return e
		}
		if in.TenantId != nil {
			_, e = tx.Exec(r.Context(), `INSERT INTO iam.membership VALUES($1,$2)`, in.TenantId, user)
			if e != nil {
				return e
			}
		}
		if in.RoleId != nil {
			if e = Grant(r.Context(), tx, user, *in.RoleId, in.TenantId, nil, nil); e != nil {
				return e
			}
		}
		_, e = tx.Exec(r.Context(), `INSERT INTO iam.invitation(invitation_id,user_id,token_hash,expires_at) VALUES($1,$2,$3,$4)`, id, user, Digest(token), expires)
		return e
	})
	if e != nil {
		return e
	}
	JSON(w, 200, map[string]any{"invitation_id": id, "invitation_url": "/accept-invitation#" + token, "expires_at": expires})
	return nil
}
func (s *Service) members(w http.ResponseWriter, r *http.Request) error {
	id, e := ID(r, "tenant_id")
	if e != nil {
		return e
	}
	return s.List(w, r, `SELECT u.user_id::text,jsonb_build_object('user_id',u.user_id,'username',u.username,'display_name',u.display_name,'status',u.status,'roles',coalesce((SELECT jsonb_agg(ro.name ORDER BY ro.name) FROM iam.role_binding b JOIN iam.role ro USING(role_id) WHERE b.user_id=u.user_id AND b.tenant_id=$4 AND b.project_id IS NULL),'[]')) FROM iam.membership m JOIN iam.app_user u USING(user_id) WHERE m.tenant_id=$4 AND u.user_id::text>$1 AND ($3='' OR u.username ILIKE '%'||$3||'%' OR u.display_name ILIKE '%'||$3||'%') ORDER BY u.user_id::text LIMIT $2`, id)
}
func (s *Service) addMember(w http.ResponseWriter, r *http.Request) error {
	id, e := ID(r, "tenant_id")
	if e != nil {
		return e
	}
	var in api.BindingWrite
	if Decode(r, &in) != nil || in.ProjectId != nil || in.DeploymentId != nil || (in.TenantId != nil && *in.TenantId != id) {
		return Invalid
	}
	e = s.Transaction(r, "member.add", in.UserId.String(), func(tx pgx.Tx) error {
		_, e := tx.Exec(r.Context(), `INSERT INTO iam.membership(tenant_id,user_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, id, in.UserId)
		return e
	})
	if e == nil {
		OK(w)
	}
	return e
}
func (s *Service) removeMember(w http.ResponseWriter, r *http.Request) error {
	tenant, e := ID(r, "tenant_id")
	if e != nil {
		return e
	}
	user, e := ID(r, "user_id")
	if e != nil {
		return e
	}
	e = s.Transaction(r, "member.remove", user.String(), func(tx pgx.Tx) error {
		return ProtectAdmins(r.Context(), tx, func() error {
			if s.CheckTenantMemberRemoval != nil {
				if e := s.CheckTenantMemberRemoval(r.Context(), tx, tenant, user); e != nil {
					return e
				}
			}
			if _, e := tx.Exec(r.Context(), `DELETE FROM iam.role_binding WHERE user_id=$1 AND tenant_id=$2`, user, tenant); e != nil {
				return e
			}
			if _, e := tx.Exec(r.Context(), `DELETE FROM iam.session WHERE user_id=$1 AND tenant_id=$2`, user, tenant); e != nil {
				return e
			}
			_, e := tx.Exec(r.Context(), `DELETE FROM iam.membership WHERE user_id=$1 AND tenant_id=$2`, user, tenant)
			return e
		})
	})
	if e == nil {
		OK(w)
	}
	return e
}
