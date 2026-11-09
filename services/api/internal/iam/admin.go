package iam

import (
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/auth"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const userJSON = `jsonb_build_object('user_id',user_id,'username',username,'display_name',display_name,'email',email,'status',status,'must_change_password',must_change_password,'created_at',created_at,'revision',revision)`
const tenantJSON = `jsonb_build_object('tenant_id',tenant_id,'name',name,'code',code,'status',status,'revision',revision,'created_at',created_at)`
const roleJSON = `jsonb_build_object('role_id',r.role_id,'name',name,'scope',scope,'tenant_id',tenant_id,'protected',protected,'revision',revision,'permissions',coalesce((SELECT jsonb_agg(permission_code ORDER BY permission_code) FROM iam.role_permission WHERE role_id=r.role_id),'[]'))`

func (h *HTTP) one(w http.ResponseWriter, r *http.Request, query string, args ...any) error {
	var b []byte
	if err := h.Service.Pool.QueryRow(r.Context(), query, args...).Scan(&b); err != nil {
		return err
	}
	JSON(w, 200, json.RawMessage(b))
	return nil
}
func (h *HTTP) registerAdmin(mux *http.ServeMux) {
	h.Route(mux, "GET /api/v1/admin/tenants", "platform.tenants.read", func(w http.ResponseWriter, r *http.Request) error {
		return h.List(w, r, `SELECT tenant_id,`+tenantJSON+` FROM iam.tenant WHERE ($3='' OR name ILIKE '%'||$3||'%' OR code ILIKE '%'||$3||'%')`)
	})
	h.Route(mux, "GET /api/v1/admin/tenants/{tenant_id}", "tenant.settings.read", func(w http.ResponseWriter, r *http.Request) error {
		id, e := PathID(r, "tenant_id")
		if e != nil {
			return e
		}
		return h.one(w, r, `SELECT `+tenantJSON+` FROM iam.tenant WHERE tenant_id=$1`, id)
	})
	h.Route(mux, "POST /api/v1/admin/tenants", "platform.tenants.manage", h.writeTenant)
	h.Route(mux, "PATCH /api/v1/admin/tenants/{tenant_id}", "platform.tenants.manage", h.writeTenant)
	for _, action := range []string{"suspend", "activate"} {
		h.Route(mux, "POST /api/v1/admin/tenants/{tenant_id}/"+action, "platform.tenants.manage", func(w http.ResponseWriter, r *http.Request) error {
			id, e := PathID(r, "tenant_id")
			if e != nil {
				return e
			}
			status := "active"
			if action == "suspend" {
				status = "suspended"
			}
			err := h.Service.Mutate(r.Context(), AuditFor(w, r, "tenant."+action, "tenant"), func(tx pgx.Tx) error {
				tag, e := tx.Exec(r.Context(), `UPDATE iam.tenant SET status=$2,revision=revision+1 WHERE tenant_id=$1`, id, status)
				if e != nil {
					return e
				}
				if tag.RowsAffected() != 1 {
					return pgx.ErrNoRows
				}
				if status == "suspended" {
					_, e = tx.Exec(r.Context(), `DELETE FROM iam.session WHERE tenant_id=$1`, id)
				}
				return e
			})
			if err != nil {
				return err
			}
			OK(w)
			return nil
		})
	}
	h.Route(mux, "GET /api/v1/admin/users", "platform.users.read", func(w http.ResponseWriter, r *http.Request) error {
		return h.List(w, r, `SELECT user_id,`+userJSON+` FROM iam.app_user WHERE ($3='' OR username ILIKE '%'||$3||'%' OR display_name ILIKE '%'||$3||'%')`)
	})
	h.Route(mux, "GET /api/v1/admin/users/{user_id}", "platform.users.read", func(w http.ResponseWriter, r *http.Request) error {
		id, e := PathID(r, "user_id")
		if e != nil {
			return e
		}
		return h.one(w, r, `SELECT `+userJSON+` FROM iam.app_user WHERE user_id=$1`, id)
	})
	h.Route(mux, "PATCH /api/v1/admin/users/{user_id}", "platform.users.manage", func(w http.ResponseWriter, r *http.Request) error {
		id, e := PathID(r, "user_id")
		if e != nil {
			return e
		}
		rev, e := Revision(r)
		if e != nil {
			return e
		}
		var in struct {
			Display string `json:"display_name"`
			Email   string `json:"email"`
		}
		if e = Decode(r, &in); e != nil || strings.TrimSpace(in.Display) == "" {
			return ErrInput
		}
		e = h.Service.Mutate(r.Context(), AuditFor(w, r, "user.update", "user"), func(tx pgx.Tx) error {
			tag, e := tx.Exec(r.Context(), `UPDATE iam.app_user SET display_name=$2,email=$3,revision=revision+1 WHERE user_id=$1 AND revision=$4`, id, in.Display, in.Email, rev)
			if e == nil && tag.RowsAffected() != 1 {
				return ErrConflict
			}
			return e
		})
		if e != nil {
			return e
		}
		return h.one(w, r, `SELECT `+userJSON+` FROM iam.app_user WHERE user_id=$1`, id)
	})

	h.Route(mux, "GET /api/v1/admin/users/{user_id}/tenants", "platform.users.read", func(w http.ResponseWriter, r *http.Request) error {
		id, e := PathID(r, "user_id")
		if e != nil {
			return e
		}
		return h.List(w, r, `SELECT tenant_id,`+tenantJSON+` FROM iam.tenant WHERE tenant_id IN(SELECT tenant_id FROM iam.membership WHERE user_id=$4) AND ($3='' OR name ILIKE '%'||$3||'%')`, id)
	})
	h.Route(mux, "GET /api/v1/admin/users/{user_id}/sessions", "platform.users.read", func(w http.ResponseWriter, r *http.Request) error {
		id, e := PathID(r, "user_id")
		if e != nil {
			return e
		}
		return h.List(w, r, `SELECT session_id,jsonb_build_object('session_id',session_id,'created_at',created_at,'expires_at',expires_at,'current',session_id=$5) FROM iam.session WHERE user_id=$4 AND expires_at>now() AND $3=''`, id, Current(r).SessionID)
	})
	h.Route(mux, "POST /api/v1/admin/users/invitations", "platform.users.manage", h.invite)
	for _, action := range []string{"activate", "deactivate", "sessions/revoke"} {
		h.Route(mux, "POST /api/v1/admin/users/{user_id}/"+action, "platform.users.manage", func(w http.ResponseWriter, r *http.Request) error {
			id, e := PathID(r, "user_id")
			if e != nil {
				return e
			}
			e = h.Service.Mutate(r.Context(), AuditFor(w, r, "user."+action, "user"), func(tx pgx.Tx) error {
				if action != "sessions/revoke" {
					status := "active"
					if action == "deactivate" {
						status = "inactive"
					}
					tag, e := tx.Exec(r.Context(), `UPDATE iam.app_user SET status=$2,revision=revision+1 WHERE user_id=$1 AND status<>'invited'`, id, status)
					if e != nil {
						return e
					}
					if tag.RowsAffected() != 1 {
						return ErrConflict
					}
				}
				_, e := tx.Exec(r.Context(), `DELETE FROM iam.session WHERE user_id=$1`, id)
				return e
			})
			if e != nil {
				return e
			}
			OK(w)
			return nil
		})
	}
	h.Route(mux, "GET /api/v1/admin/permissions", "platform.permissions.read", func(w http.ResponseWriter, r *http.Request) error {
		return h.List(w, r, `SELECT md5(code)::uuid,jsonb_build_object('code',code,'scope',scope) FROM iam.permission WHERE ($3='' OR code ILIKE '%'||$3||'%')`)
	})
	h.Route(mux, "GET /api/v1/admin/roles", "platform.roles.read", func(w http.ResponseWriter, r *http.Request) error {
		return h.List(w, r, `SELECT r.role_id,`+roleJSON+` FROM iam.role r WHERE ($3='' OR name ILIKE '%'||$3||'%')`)
	})
	h.Route(mux, "GET /api/v1/admin/roles/{role_id}", "platform.roles.read", func(w http.ResponseWriter, r *http.Request) error {
		id, e := PathID(r, "role_id")
		if e != nil {
			return e
		}
		return h.one(w, r, `SELECT `+roleJSON+` FROM iam.role r WHERE role_id=$1`, id)
	})
	h.Route(mux, "POST /api/v1/admin/roles", "platform.roles.manage", h.writeRole)
	h.Route(mux, "PATCH /api/v1/admin/roles/{role_id}", "platform.roles.manage", h.writeRole)
	h.Route(mux, "GET /api/v1/admin/roles/{role_id}/bindings", "platform.roles.read", h.bindings)
	h.Route(mux, "GET /api/v1/tenants/{tenant_id}/roles/{role_id}/bindings", "tenant.roles.read", h.bindings)
	h.Route(mux, "GET /api/v1/tenants/{tenant_id}/permissions", "tenant.roles.read", func(w http.ResponseWriter, r *http.Request) error {
		return h.List(w, r, `SELECT md5(code)::uuid,jsonb_build_object('code',code,'scope',scope) FROM iam.permission WHERE scope='tenant' AND ($3='' OR code ILIKE '%'||$3||'%')`)
	})
	h.Route(mux, "GET /api/v1/tenants/{tenant_id}", "tenant.members.read", func(w http.ResponseWriter, r *http.Request) error {
		id, e := PathID(r, "tenant_id")
		if e != nil {
			return e
		}
		return h.one(w, r, `SELECT `+tenantJSON+` FROM iam.tenant WHERE tenant_id=$1`, id)
	})
	h.Route(mux, "POST /api/v1/admin/roles/{role_id}/bindings", "platform.roles.manage", h.grantRole)
	h.Route(mux, "DELETE /api/v1/admin/roles/{role_id}/bindings/{binding_id}", "platform.roles.manage", h.revokeRole)
	for _, root := range []string{"/api/v1/admin/tenants/{tenant_id}", "/api/v1/tenants/{tenant_id}"} {
		h.Route(mux, "GET "+root+"/members", "tenant.members.read", h.members)
		h.Route(mux, "POST "+root+"/members", "tenant.members.manage", h.addMember)
		h.Route(mux, "DELETE "+root+"/members/{user_id}", "tenant.members.manage", h.removeMember)
	}
	h.Route(mux, "GET /api/v1/tenants/{tenant_id}/roles", "tenant.roles.read", func(w http.ResponseWriter, r *http.Request) error {
		id, e := PathID(r, "tenant_id")
		if e != nil {
			return e
		}
		return h.List(w, r, `SELECT r.role_id,`+roleJSON+` FROM iam.role r WHERE (tenant_id=$4 OR (tenant_id IS NULL AND scope='tenant')) AND ($3='' OR name ILIKE '%'||$3||'%')`, id)
	})
	h.Route(mux, "POST /api/v1/tenants/{tenant_id}/roles", "tenant.roles.manage", h.writeRole)
	h.Route(mux, "PATCH /api/v1/tenants/{tenant_id}/roles/{role_id}", "tenant.roles.manage", h.writeRole)
	h.Route(mux, "POST /api/v1/tenants/{tenant_id}/roles/{role_id}/bindings", "tenant.roles.manage", h.grantRole)
	h.Route(mux, "DELETE /api/v1/tenants/{tenant_id}/roles/{role_id}/bindings/{binding_id}", "tenant.roles.manage", h.revokeRole)
	h.Route(mux, "GET /api/v1/admin/audit-events", "platform.audit.read", func(w http.ResponseWriter, r *http.Request) error {
		if err := AppendAudit(r.Context(), h.Service.Pool, AuditFor(w, r, "audit.query", "audit")); err != nil {
			return err
		}
		query := `SELECT event_id,to_jsonb(a) FROM platform.audit_event a WHERE ($3='' OR action ILIKE '%'||$3||'%' OR request_id=$3 OR target_id=$3)`
		args := []any{}
		for _, field := range []string{"actor_user_id", "tenant_id", "action", "outcome", "target_type", "target_id", "request_id"} {
			if value := r.URL.Query().Get(field); value != "" {
				args = append(args, value)
				query += fmt.Sprintf(" AND %s::text=$%d", field, len(args)+3)
			}
		}
		for _, field := range []string{"from", "to"} {
			if value := r.URL.Query().Get(field); value != "" {
				at, e := time.Parse(time.RFC3339, value)
				if e != nil {
					return ErrInput
				}
				args = append(args, at)
				op := ">="
				if field == "to" {
					op = "<="
				}
				query += fmt.Sprintf(" AND occurred_at%s$%d", op, len(args)+3)
			}
		}
		return h.List(w, r, query, args...)
	})
	h.Route(mux, "GET /api/v1/admin/audit-events/{event_id}", "platform.audit.read", func(w http.ResponseWriter, r *http.Request) error {
		id, e := PathID(r, "event_id")
		if e != nil {
			return e
		}
		if e = AppendAudit(r.Context(), h.Service.Pool, AuditFor(w, r, "audit.read", "audit")); e != nil {
			return e
		}
		return h.one(w, r, `SELECT to_jsonb(a) FROM platform.audit_event a WHERE event_id=$1`, id)
	})
}
func (h *HTTP) writeTenant(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Name  string    `json:"name"`
		Code  string    `json:"code"`
		Admin uuid.UUID `json:"admin_user_id"`
	}
	if e := Decode(r, &in); e != nil || len(in.Name) < 1 || len(in.Name) > 120 || !regexp.MustCompile(`^[a-z][a-z0-9_-]{1,62}$`).MatchString(in.Code) {
		return ErrInput
	}
	id := uuid.New()
	rev := int64(0)
	if r.Method == "PATCH" {
		var e error
		id, e = PathID(r, "tenant_id")
		if e != nil {
			return e
		}
		rev, e = Revision(r)
		if e != nil {
			return e
		}
	}
	a := AuditFor(w, r, "tenant.save", "tenant")
	a.TargetID = id.String()
	a.After = map[string]string{"name": in.Name, "code": in.Code}
	err := h.Service.Mutate(r.Context(), a, func(tx pgx.Tx) error {
		if rev > 0 {
			tag, e := tx.Exec(r.Context(), `UPDATE iam.tenant SET name=$2,code=$3,revision=revision+1 WHERE tenant_id=$1 AND revision=$4`, id, in.Name, in.Code, rev)
			if e == nil && tag.RowsAffected() != 1 {
				return ErrConflict
			}
			return e
		}
		var active bool
		if e := tx.QueryRow(r.Context(), `SELECT status='active' FROM iam.app_user WHERE user_id=$1`, in.Admin).Scan(&active); e != nil || !active {
			return ErrInput
		}
		if _, e := tx.Exec(r.Context(), `INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1,$2,$3)`, id, in.Name, in.Code); e != nil {
			return e
		}
		if _, e := tx.Exec(r.Context(), `INSERT INTO iam.membership VALUES($1,$2)`, id, in.Admin); e != nil {
			return e
		}
		_, e := tx.Exec(r.Context(), `INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id) SELECT $1,$2,role_id,$3 FROM iam.role WHERE name='Tenant Admin' AND protected`, uuid.New(), in.Admin, id)
		return e
	})
	if err != nil {
		return err
	}
	return h.one(w, r, `SELECT `+tenantJSON+` FROM iam.tenant WHERE tenant_id=$1`, id)
}
func (h *HTTP) invite(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Username string     `json:"username"`
		Email    string     `json:"email"`
		Display  string     `json:"display_name"`
		Tenant   *uuid.UUID `json:"tenant_id"`
		Role     *uuid.UUID `json:"role_id"`
	}
	if e := Decode(r, &in); e != nil || len(in.Username) < 1 || len(in.Username) > 254 || strings.TrimSpace(in.Display) == "" {
		return ErrInput
	}
	user, id, raw := uuid.New(), uuid.New(), auth.Token()
	expires := time.Now().UTC().Add(24 * time.Hour)
	a := AuditFor(w, r, "user.invite", "user")
	a.TargetID = user.String()
	err := h.Service.Mutate(r.Context(), a, func(tx pgx.Tx) error {
		if _, e := tx.Exec(r.Context(), `INSERT INTO iam.app_user(user_id,username,display_name,email,status) VALUES($1,$2,$3,$4,'invited')`, user, strings.ToLower(in.Username), in.Display, in.Email); e != nil {
			return e
		}
		if in.Tenant != nil {
			if _, e := tx.Exec(r.Context(), `INSERT INTO iam.membership VALUES($1,$2)`, in.Tenant, user); e != nil {
				return e
			}
		}
		if in.Role != nil {
			if e := h.Service.Grant(r.Context(), tx, Binding{ID: uuid.New(), UserID: user, RoleID: *in.Role, TenantID: in.Tenant}); e != nil {
				return e
			}
		}
		_, e := tx.Exec(r.Context(), `INSERT INTO iam.invitation(invitation_id,user_id,token_hash,expires_at) VALUES($1,$2,$3,$4)`, id, user, auth.Digest(raw), expires)
		return e
	})
	if err != nil {
		return err
	}
	JSON(w, 200, map[string]any{"invitation_id": id, "invitation_url": h.PublicURL + "/accept-invitation#" + raw, "expires_at": expires})
	return nil
}
func (h *HTTP) writeRole(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Name        string   `json:"name"`
		Scope       string   `json:"scope"`
		Permissions []string `json:"permissions"`
	}
	if e := Decode(r, &in); e != nil || len(in.Name) < 1 || len(in.Name) > 120 || len(in.Permissions) > 200 {
		return ErrInput
	}
	var tenant *uuid.UUID
	if r.PathValue("tenant_id") != "" {
		id, e := PathID(r, "tenant_id")
		if e != nil {
			return e
		}
		tenant = &id
		if in.Scope != "tenant" {
			return ErrDenied
		}
	}
	if in.Scope != "platform" && in.Scope != "tenant" && in.Scope != "project" && in.Scope != "deployment" {
		return ErrInput
	}
	id := uuid.New()
	rev := int64(0)
	if r.Method == "PATCH" {
		var e error
		id, e = PathID(r, "role_id")
		if e != nil {
			return e
		}
		rev, e = Revision(r)
		if e != nil {
			return e
		}
	}
	a := AuditFor(w, r, "role.save", "role")
	a.TargetID = id.String()
	a.After = map[string]any{"permissions": in.Permissions, "scope": in.Scope}
	beforeSnapshot := map[string]any{}
	beforeSnapshot["permissions"] = beforeSnapshot
	err := h.Service.Mutate(r.Context(), a, func(tx pgx.Tx) error {
		for _, code := range in.Permissions {
			var scope string
			if e := tx.QueryRow(r.Context(), `SELECT scope FROM iam.permission WHERE code=$1`, code).Scan(&scope); e != nil {
				return ErrInput
			}
			if scope != in.Scope {
				return ErrDenied
			}
		}
		if rev > 0 {
			var before []string
			if e := tx.QueryRow(r.Context(), `SELECT coalesce(array_agg(permission_code),'{}') FROM iam.role_permission WHERE role_id=$1`, id).Scan(&before); e != nil {
				return e
			}
			beforeSnapshot["permissions"] = before
			tag, e := tx.Exec(r.Context(), `UPDATE iam.role SET name=$2,revision=revision+1 WHERE role_id=$1 AND revision=$3 AND NOT protected AND tenant_id IS NOT DISTINCT FROM $4 AND scope=$5`, id, in.Name, rev, tenant, in.Scope)
			if e != nil {
				return e
			}
			if tag.RowsAffected() != 1 {
				return ErrConflict
			}
			if _, e = tx.Exec(r.Context(), `DELETE FROM iam.role_permission WHERE role_id=$1`, id); e != nil {
				return e
			}
		} else {
			if _, e := tx.Exec(r.Context(), `INSERT INTO iam.role(role_id,name,scope,tenant_id) VALUES($1,$2,$3,$4)`, id, in.Name, in.Scope, tenant); e != nil {
				return e
			}
		}
		for _, code := range in.Permissions {
			if _, e := tx.Exec(r.Context(), `INSERT INTO iam.role_permission VALUES($1,$2)`, id, code); e != nil {
				return e
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return h.one(w, r, `SELECT `+roleJSON+` FROM iam.role r WHERE role_id=$1`, id)
}
func (h *HTTP) grantRole(w http.ResponseWriter, r *http.Request) error {
	var b Binding
	var in struct {
		User       uuid.UUID  `json:"user_id"`
		Tenant     *uuid.UUID `json:"tenant_id"`
		Project    *uuid.UUID `json:"project_id"`
		Deployment *uuid.UUID `json:"deployment_id"`
	}
	if e := Decode(r, &in); e != nil {
		return e
	}
	role, e := PathID(r, "role_id")
	if e != nil {
		return e
	}
	if r.PathValue("tenant_id") != "" {
		id, e := PathID(r, "tenant_id")
		if e != nil || in.Tenant == nil || *in.Tenant != id {
			return ErrDenied
		}
	}
	b = Binding{uuid.New(), in.User, role, in.Tenant, in.Project, in.Deployment}
	e = h.Service.Mutate(r.Context(), AuditFor(w, r, "role.grant", "role"), func(tx pgx.Tx) error { return h.Service.Grant(r.Context(), tx, b) })
	if e != nil {
		return e
	}
	JSON(w, 200, b)
	return nil
}
func (h *HTTP) revokeRole(w http.ResponseWriter, r *http.Request) error {
	id, e := PathID(r, "binding_id")
	if e != nil {
		return e
	}
	role, e := PathID(r, "role_id")
	if e != nil {
		return e
	}
	var tenant *uuid.UUID
	if r.PathValue("tenant_id") != "" {
		t, e := PathID(r, "tenant_id")
		if e != nil {
			return e
		}
		tenant = &t
	}
	e = h.Service.Mutate(r.Context(), AuditFor(w, r, "role.revoke", "role"), func(tx pgx.Tx) error {
		tag, e := tx.Exec(r.Context(), `DELETE FROM iam.role_binding WHERE binding_id=$1 AND role_id=$2 AND ($3::uuid IS NULL OR (tenant_id=$3 AND project_id IS NULL))`, id, role, tenant)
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
}
func (h *HTTP) members(w http.ResponseWriter, r *http.Request) error {
	id, e := PathID(r, "tenant_id")
	if e != nil {
		return e
	}
	return h.List(w, r, `SELECT u.user_id,jsonb_build_object('user_id',u.user_id,'username',username,'display_name',display_name,'status',status,'roles',coalesce((SELECT jsonb_agg(name) FROM iam.role_binding b JOIN iam.role USING(role_id) WHERE b.user_id=u.user_id AND b.tenant_id=$4 AND b.project_id IS NULL),'[]')) FROM iam.app_user u JOIN iam.membership m USING(user_id) WHERE m.tenant_id=$4 AND ($3='' OR username ILIKE '%'||$3||'%')`, id)
}
func (h *HTTP) addMember(w http.ResponseWriter, r *http.Request) error {
	tenant, e := PathID(r, "tenant_id")
	if e != nil {
		return e
	}
	var in struct {
		User       uuid.UUID  `json:"user_id"`
		Tenant     *uuid.UUID `json:"tenant_id"`
		Project    *uuid.UUID `json:"project_id"`
		Deployment *uuid.UUID `json:"deployment_id"`
	}
	if e = Decode(r, &in); e != nil {
		return e
	}
	if in.Tenant != nil && *in.Tenant != tenant || in.Project != nil || in.Deployment != nil {
		return ErrDenied
	}
	e = h.Service.Mutate(r.Context(), AuditFor(w, r, "member.add", "tenant"), func(tx pgx.Tx) error {
		_, e := tx.Exec(r.Context(), `INSERT INTO iam.membership VALUES($1,$2)`, tenant, in.User)
		return e
	})
	if e != nil {
		return e
	}
	OK(w)
	return nil
}
func (h *HTTP) removeMember(w http.ResponseWriter, r *http.Request) error {
	tenant, e := PathID(r, "tenant_id")
	if e != nil {
		return e
	}
	user, e := PathID(r, "user_id")
	if e != nil {
		return e
	}
	e = h.Service.Mutate(r.Context(), AuditFor(w, r, "member.remove", "tenant"), func(tx pgx.Tx) error {
		if _, e := tx.Exec(r.Context(), `DELETE FROM iam.role_binding WHERE user_id=$1 AND tenant_id=$2`, user, tenant); e != nil {
			return e
		}
		if _, e := tx.Exec(r.Context(), `DELETE FROM iam.session WHERE user_id=$1 AND tenant_id=$2`, user, tenant); e != nil {
			return e
		}
		tag, e := tx.Exec(r.Context(), `DELETE FROM iam.membership WHERE user_id=$1 AND tenant_id=$2`, user, tenant)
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
}

func (h *HTTP) bindings(w http.ResponseWriter, r *http.Request) error {
	role, e := PathID(r, "role_id")
	if e != nil {
		return e
	}
	var tenant *uuid.UUID
	if r.PathValue("tenant_id") != "" {
		id, e := PathID(r, "tenant_id")
		if e != nil {
			return e
		}
		tenant = &id
	}
	return h.List(w, r, `SELECT b.binding_id,to_jsonb(b) FROM iam.role_binding b WHERE role_id=$4 AND ($5::uuid IS NULL OR (tenant_id=$5 AND project_id IS NULL)) AND ($3='' OR user_id::text=$3)`, role, tenant)
}
