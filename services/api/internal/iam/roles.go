package iam

import (
	"context"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	api "keel/services/api/internal/platform/httpapi"
	"net/http"
	"strings"
)

func (s *Service) registerRoles(m *http.ServeMux) {
	s.Route(m, "GET /api/v1/tenants/{tenant_id}/roles/{role_id}", "tenant.roles.read", func(w http.ResponseWriter, r *http.Request) error {
		role, e := ID(r, "role_id")
		if e != nil {
			return e
		}
		tenant, e := ID(r, "tenant_id")
		if e != nil {
			return e
		}
		return s.One(w, r, `SELECT `+RoleJSON+` FROM iam.role ro WHERE role_id=$1 AND scope='tenant' AND (tenant_id=$2 OR protected)`, role, tenant)
	})
	for _, route := range []struct{ path, permission string }{{"/admin/users/{user_id}/role-bindings", "platform.users.read"}, {"/tenants/{tenant_id}/members/{user_id}/role-bindings", "tenant.members.read"}} {
		s.Route(m, "GET /api/v1"+route.path, route.permission, func(w http.ResponseWriter, r *http.Request) error {
			user, e := ID(r, "user_id")
			if e != nil {
				return e
			}
			var tenant *uuid.UUID
			if r.PathValue("tenant_id") != "" {
				id, e := ID(r, "tenant_id")
				if e != nil {
					return e
				}
				tenant = &id
			}
			return s.List(w, r, `SELECT b.binding_id::text,`+BindingJSON+bindingFrom+` WHERE b.user_id=$4 AND b.project_id IS NULL AND b.binding_id::text>$1 AND ($3='' OR ro.name ILIKE '%'||$3||'%') AND ($5::uuid IS NULL OR b.tenant_id=$5) ORDER BY b.binding_id::text LIMIT $2`, user, tenant)
		})
	}

	for _, prefix := range []string{"/admin", "/tenants/{tenant_id}"} {
		global := prefix == "/admin"
		read, write, catalog := "platform.roles.read", "platform.roles.manage", "platform.permissions.read"
		if !global {
			read, write, catalog = "tenant.roles.read", "tenant.roles.manage", "tenant.roles.read"
		}
		s.Route(m, "GET /api/v1"+prefix+"/roles", read, func(w http.ResponseWriter, r *http.Request) error {
			var tenant *uuid.UUID
			if !global {
				id, e := ID(r, "tenant_id")
				if e != nil {
					return e
				}
				tenant = &id
			}
			return s.List(w, r, `SELECT ro.role_id::text,`+RoleJSON+` FROM iam.role ro WHERE ro.role_id::text>$1 AND ($3='' OR ro.name ILIKE '%'||$3||'%') AND (($4::uuid IS NULL AND ro.tenant_id IS NULL) OR ($4::uuid IS NOT NULL AND ro.scope='tenant' AND (ro.tenant_id=$4 OR ro.protected))) ORDER BY ro.role_id::text LIMIT $2`, tenant)
		})
		s.Route(m, "POST /api/v1"+prefix+"/roles", write, s.saveRole)
		s.Route(m, "PATCH /api/v1"+prefix+"/roles/{role_id}", write, s.saveRole)
		s.Route(m, "GET /api/v1"+prefix+"/permissions", catalog, func(w http.ResponseWriter, r *http.Request) error {
			scope := ""
			if !global {
				scope = "tenant"
			}
			return s.List(w, r, `SELECT code,to_jsonb(p) FROM iam.permission p WHERE code>$1 AND ($3='' OR code ILIKE '%'||$3||'%') AND ($4='' OR scope=$4) ORDER BY code LIMIT $2`, scope)
		})
		s.Route(m, "GET /api/v1"+prefix+"/roles/{role_id}/bindings", read, func(w http.ResponseWriter, r *http.Request) error {
			role, e := ID(r, "role_id")
			if e != nil {
				return e
			}
			var tenant *uuid.UUID
			if !global {
				id, e := ID(r, "tenant_id")
				if e != nil {
					return e
				}
				tenant = &id
			}
			return s.List(w, r, `SELECT b.binding_id::text,`+BindingJSON+bindingFrom+` WHERE b.role_id=$4 AND b.binding_id::text>$1 AND ($3='' OR u.display_name ILIKE '%'||$3||'%') AND ($5::uuid IS NULL OR b.tenant_id=$5) ORDER BY b.binding_id::text LIMIT $2`, role, tenant)
		})
		s.Route(m, "POST /api/v1"+prefix+"/roles/{role_id}/bindings", write, s.grantRole)
		s.Route(m, "DELETE /api/v1"+prefix+"/roles/{role_id}/bindings/{binding_id}", write, s.revokeRole)
	}
	s.Route(m, "GET /api/v1/admin/roles/{role_id}", "platform.roles.read", func(w http.ResponseWriter, r *http.Request) error {
		id, e := ID(r, "role_id")
		if e != nil {
			return e
		}
		return s.One(w, r, `SELECT `+RoleJSON+` FROM iam.role ro WHERE role_id=$1`, id)
	})
}
func (s *Service) saveRole(w http.ResponseWriter, r *http.Request) error {
	var in api.RoleWrite
	if Decode(r, &in) != nil || strings.TrimSpace(in.Name) == "" || len(in.Name) > 120 {
		return Invalid
	}
	scope := string(in.Scope)
	if scope != "platform" && scope != "tenant" && scope != "project" && scope != "deployment" {
		return Invalid
	}
	var tenant *uuid.UUID
	if r.PathValue("tenant_id") != "" {
		id, e := ID(r, "tenant_id")
		if e != nil {
			return e
		}
		tenant = &id
		if scope != "tenant" {
			return Denied
		}
	}
	id := uuid.New()
	rev := int64(0)
	var e error
	if r.Method == "PATCH" {
		id, e = ID(r, "role_id")
		if e != nil {
			return e
		}
		rev, e = Revision(r)
		if e != nil {
			return e
		}
	}
	Audit(r, nil, map[string]any{"name": in.Name, "scope": in.Scope, "permissions": in.Permissions})
	e = s.Transaction(r, "role.save", id.String(), func(tx pgx.Tx) error {
		return ProtectAdmins(r.Context(), tx, func() error {
			for _, code := range in.Permissions {
				var permitted bool
				e := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM iam.permission WHERE code=$1 AND scope=$2)`, code, scope).Scan(&permitted)
				if e != nil {
					return e
				}
				if !permitted {
					return Invalid
				}
			}
			if r.Method == "POST" {
				_, e := tx.Exec(r.Context(), `INSERT INTO iam.role(role_id,name,scope,tenant_id,description) VALUES($1,$2,$3,$4,$5)`, id, in.Name, scope, tenant, Text(in.Description))
				if e != nil {
					return e
				}
			} else {
				tag, e := tx.Exec(r.Context(), `UPDATE iam.role SET name=$1,description=$2,revision=revision+1 WHERE role_id=$3 AND revision=$4 AND NOT protected AND scope=$5 AND tenant_id IS NOT DISTINCT FROM $6`, in.Name, Text(in.Description), id, rev, scope, tenant)
				if e = Changed(tag.RowsAffected(), e); e != nil {
					return e
				}
				if _, e = tx.Exec(r.Context(), `DELETE FROM iam.role_permission WHERE role_id=$1`, id); e != nil {
					return e
				}
			}
			for _, code := range in.Permissions {
				if _, e := tx.Exec(r.Context(), `INSERT INTO iam.role_permission VALUES($1,$2) ON CONFLICT DO NOTHING`, id, code); e != nil {
					return e
				}
			}
			return nil
		})
	})
	if e != nil {
		return e
	}
	return s.One(w, r, `SELECT `+RoleJSON+` FROM iam.role ro WHERE role_id=$1`, id)
}
func Grant(ctx context.Context, tx pgx.Tx, user, role uuid.UUID, tenant, project, deployment *uuid.UUID) error {
	var scope string
	var owner *uuid.UUID
	if e := tx.QueryRow(ctx, `SELECT scope,tenant_id FROM iam.role WHERE role_id=$1`, role).Scan(&scope, &owner); e != nil {
		return e
	}
	if project != nil || deployment != nil || scope == "project" || scope == "deployment" {
		return &Failure{409, "SCOPE_UNAVAILABLE", "Project authorization becomes available with the Project phase"}
	}
	if scope == "platform" && tenant != nil {
		return Invalid
	}
	if scope == "tenant" {
		if tenant == nil || (owner != nil && *owner != *tenant) {
			return Invalid
		}
		var member bool
		if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM iam.membership m JOIN iam.tenant t USING(tenant_id) WHERE m.user_id=$1 AND m.tenant_id=$2 AND t.status='active')`, user, tenant).Scan(&member); e != nil {
			return e
		}
		if !member {
			return Denied
		}
	}
	_, e := tx.Exec(ctx, `INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, uuid.New(), user, role, tenant)
	return e
}
func (s *Service) grantRole(w http.ResponseWriter, r *http.Request) error {
	var in api.BindingWrite
	if Decode(r, &in) != nil {
		return Invalid
	}
	role, e := ID(r, "role_id")
	if e != nil {
		return e
	}
	if r.PathValue("tenant_id") != "" {
		tenant, e := ID(r, "tenant_id")
		if e != nil {
			return e
		}
		if in.TenantId == nil || *in.TenantId != tenant {
			return Denied
		}
		var scope string
		if e = s.Pool.QueryRow(r.Context(), `SELECT scope FROM iam.role WHERE role_id=$1`, role).Scan(&scope); e != nil {
			return e
		}
		if scope != "tenant" {
			return Denied
		}
	}
	Audit(r, nil, map[string]any{"user_id": in.UserId, "role_id": role, "tenant_id": in.TenantId})
	e = s.Transaction(r, "role.grant", role.String(), func(tx pgx.Tx) error {
		return Grant(r.Context(), tx, in.UserId, role, in.TenantId, in.ProjectId, in.DeploymentId)
	})
	if e != nil {
		return e
	}
	return s.One(w, r, `SELECT `+BindingJSON+bindingFrom+` WHERE b.user_id=$1 AND b.role_id=$2 AND b.tenant_id IS NOT DISTINCT FROM $3 AND b.project_id IS NULL`, in.UserId, role, in.TenantId)
}
func (s *Service) revokeRole(w http.ResponseWriter, r *http.Request) error {
	role, e := ID(r, "role_id")
	if e != nil {
		return e
	}
	binding, e := ID(r, "binding_id")
	if e != nil {
		return e
	}
	var tenant *uuid.UUID
	if r.PathValue("tenant_id") != "" {
		id, e := ID(r, "tenant_id")
		if e != nil {
			return e
		}
		tenant = &id
	}
	e = s.Transaction(r, "role.revoke", binding.String(), func(tx pgx.Tx) error {
		return ProtectAdmins(r.Context(), tx, func() error {
			tag, e := tx.Exec(r.Context(), `DELETE FROM iam.role_binding WHERE binding_id=$1 AND role_id=$2 AND project_id IS NULL AND ($3::uuid IS NULL OR tenant_id=$3)`, binding, role, tenant)
			return Changed(tag.RowsAffected(), e)
		})
	})
	if e == nil {
		OK(w)
	}
	return e
}
