package project

import (
	"context"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"net/http"
	"regexp"
	"strings"
)

type Service struct {
	IAM            *iam.Service
	PurgeResources PurgeResourceHandler
}
type record struct {
	ID, Tenant, Owner uuid.UUID
	Status            string
	Revision          int64
}

const projectJSON = `to_jsonb(p)||jsonb_build_object('owner_name',u.display_name,'member_count',(SELECT count(*) FROM project.member WHERE project_id=p.project_id AND status='active'))`
const memberJSON = `jsonb_build_object('member_id',m.member_id,'user_id',m.user_id,'display_name',u.display_name,'username',u.username,'user_status',u.status,'role_id',ro.role_id,'role_name',ro.name,'status',m.status,'joined_at',m.joined_at,'owner',m.user_id=p.owner_user_id)`
const memberFrom = ` FROM project.member m JOIN project.project p USING(project_id) JOIN iam.app_user u ON u.user_id=m.user_id JOIN iam.role_binding b ON b.user_id=m.user_id AND b.project_id=p.project_id AND b.deployment_id IS NULL JOIN iam.role ro USING(role_id) `

var codePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,62}$`)

func validStatus(s string) bool {
	return s == "draft" || s == "active" || s == "on_hold" || s == "completed"
}
func (s *Service) tenant(r *http.Request) (uuid.UUID, error) {
	p := iam.Current(r)
	if p.TenantID == nil {
		return uuid.Nil, &iam.Failure{Status: 409, Code: "PROJECT_WORKSPACE_UNAVAILABLE", Message: "This account has no available project workspace"}
	}
	var yes bool
	e := s.IAM.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM iam.membership m JOIN iam.tenant t USING(tenant_id) WHERE m.user_id=$1 AND m.tenant_id=$2 AND t.status='active')`, p.UserID, p.TenantID).Scan(&yes)
	if e != nil {
		return uuid.Nil, e
	}
	if !yes {
		return uuid.Nil, iam.Denied
	}
	return *p.TenantID, nil
}
func (s *Service) access(r *http.Request, permission string) (record, error) {
	var p record
	t, e := s.tenant(r)
	if e != nil {
		return p, e
	}
	id, e := iam.ID(r, "project_id")
	if e != nil {
		return p, e
	}
	if scoped := iam.Current(r).ProjectID; scoped != nil && *scoped != id {
		return p, iam.Denied
	}
	e = s.IAM.Pool.QueryRow(r.Context(), `SELECT project_id,tenant_id,owner_user_id,status,revision FROM project.project WHERE project_id=$1 AND tenant_id=$2`, id, t).Scan(&p.ID, &p.Tenant, &p.Owner, &p.Status, &p.Revision)
	if e != nil {
		return p, iam.Missing
	}
	if !s.IAM.Allowed(r.Context(), iam.Current(r).UserID, permission, &t, &id, nil) {
		return p, iam.Missing
	}
	iam.EngineeringAudit(r, &id, nil)
	return p, nil
}
func (s *Service) writable(r *http.Request, p *record, tx pgx.Tx) error {
	return s.writableState(r, p, tx, false)
}
func (s *Service) writableState(r *http.Request, p *record, tx pgx.Tx, restore bool) error {
	var status string
	var revision int64
	if e := tx.QueryRow(r.Context(), `SELECT status,revision,owner_user_id FROM project.project WHERE project_id=$1 FOR UPDATE`, p.ID).Scan(&status, &revision, &p.Owner); e != nil {
		return e
	}
	if status == "archived" && !restore {
		return &iam.Failure{Status: 409, Code: "PROJECT_ARCHIVED", Message: "Archived projects are read-only"}
	}
	if r.Method == "PATCH" {
		rev, e := iam.Revision(r)
		if e != nil {
			return e
		}
		if rev != revision {
			return iam.Conflict
		}
	}
	return nil
}
func (s *Service) bump(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	_, e := tx.Exec(ctx, `UPDATE project.project SET revision=revision+1,updated_at=now() WHERE project_id=$1`, id)
	return e
}
func (s *Service) get(w http.ResponseWriter, r *http.Request, id uuid.UUID) error {
	return s.IAM.One(w, r, `SELECT `+projectJSON+` FROM project.project p JOIN iam.app_user u ON u.user_id=p.owner_user_id WHERE p.project_id=$1`, id)
}
func (s *Service) Register(m *http.ServeMux) {
	s.IAM.CheckTenantMemberRemoval = func(ctx context.Context, tx pgx.Tx, tenant, user uuid.UUID) error {
		var id uuid.UUID
		err := tx.QueryRow(ctx, `SELECT project_id FROM project.project WHERE tenant_id=$1 AND owner_user_id=$2 AND status<>'archived' ORDER BY project_id LIMIT 1 FOR UPDATE`, tenant, user).Scan(&id)
		if err == pgx.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		return &iam.Failure{Status: 409, Code: "PROJECT_OWNER_REQUIRED", Message: "Transfer active project ownership before removing tenant membership"}
	}

	route := func(method, path string, h iam.Handler) { s.IAM.Route(m, method+" /api/v1"+path, "", h) }
	route("GET", "/projects", s.list)
	route("POST", "/projects", s.save)
	route("GET", "/projects/owner-candidates", s.candidates)
	route("GET", "/projects/{project_id}", func(w http.ResponseWriter, r *http.Request) error {
		p, e := s.access(r, "project.read")
		if e != nil {
			return e
		}
		return s.get(w, r, p.ID)
	})
	route("PATCH", "/projects/{project_id}", s.save)
	s.IAM.Route(m, "DELETE /api/v1/projects/{project_id}", "platform.projects.delete", s.purge)
	s.IAM.Route(m, "GET /api/v1/projects/{project_id}/deletion", "platform.projects.delete", s.deletionStatus)
	route("POST", "/projects/{project_id}/archive", s.archive)
	route("GET", "/projects/{project_id}/deployments", s.deployments)
	route("POST", "/projects/{project_id}/deployments", s.saveDeployment)
	route("GET", "/deployments/{deployment_id}", s.getDeployment)
	route("PATCH", "/deployments/{deployment_id}", s.saveDeployment)
	route("POST", "/deployments/{deployment_id}/archive", s.archiveDeployment)
	route("GET", "/projects/{project_id}/members", s.members)
	route("POST", "/projects/{project_id}/members", s.saveMember)
	route("PATCH", "/projects/{project_id}/members/{member_id}", s.saveMember)
	route("DELETE", "/projects/{project_id}/members/{member_id}", s.removeMember)
	route("GET", "/projects/{project_id}/member-candidates", s.candidates)
	route("GET", "/projects/{project_id}/roles", s.roles)
	route("GET", "/auth/engineering-context", s.context)
	route("POST", "/auth/engineering-context", s.switchContext)
	route("GET", "/projects/{project_id}/context", s.context)
	route("GET", "/projects/{project_id}/delivery-overview", s.overview)
}
func (s *Service) list(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	sort := q.Get("sort")
	if sort != "" && sort != "updated_desc" && sort != "name_asc" {
		return iam.Invalid
	}
	key := `(to_char(p.updated_at AT TIME ZONE 'UTC','YYYY-MM-DD HH24:MI:SS.US')||'|'||p.project_id::text)`
	compare, order := "<", "p.updated_at DESC,p.project_id DESC"
	if sort == "name_asc" {
		key = `(lower(p.name)||'|'||p.project_id::text)`
		compare, order = ">", "lower(p.name),p.project_id"
	}
	return s.IAM.List(w, r, `SELECT `+key+`,`+projectJSON+` FROM project.project p JOIN iam.app_user u ON u.user_id=p.owner_user_id JOIN project.member m ON m.project_id=p.project_id AND m.user_id=$4 AND m.status='active' WHERE EXISTS(SELECT 1 FROM iam.membership tm JOIN iam.tenant t USING(tenant_id) WHERE tm.user_id=$4 AND tm.tenant_id=p.tenant_id AND t.status='active') AND ($1='' OR `+key+compare+`$1) AND ($3='' OR p.name ILIKE '%'||$3||'%' OR p.code ILIKE '%'||$3||'%' OR p.customer_name ILIKE '%'||$3||'%') AND ($5='' OR p.status=$5) AND ($6='' OR p.owner_user_id::text=$6) AND ($7<>'owner' OR p.owner_user_id=$4) AND EXISTS(SELECT 1 FROM iam.role_binding b JOIN iam.role_permission rp USING(role_id) WHERE b.project_id=p.project_id AND b.user_id=$4 AND rp.permission_code='project.read') ORDER BY `+order+` LIMIT $2`, iam.Current(r).UserID, q.Get("status"), q.Get("owner_user_id"), q.Get("membership"))
}

type projectWrite struct {
	Code, Name, Description, Status string
	CustomerName                    string     `json:"customer_name"`
	CustomerReference               string     `json:"customer_reference"`
	Owner                           *uuid.UUID `json:"owner_user_id"`
}

func (s *Service) save(w http.ResponseWriter, r *http.Request) error {
	var in projectWrite
	if iam.Decode(r, &in) != nil || strings.TrimSpace(in.Name) == "" || len(in.Name) > 120 {
		return iam.Invalid
	}
	tenant, e := s.tenant(r)
	if e != nil {
		return e
	}
	p := record{ID: uuid.New(), Tenant: tenant, Owner: iam.Current(r).UserID}
	create := r.Method == "POST"
	if create {
		if !s.IAM.Allowed(r.Context(), iam.Current(r).UserID, "project.create", &tenant, nil, nil) {
			return iam.Denied
		}
		if !codePattern.MatchString(in.Code) {
			return iam.Invalid
		}
		if in.Status == "" {
			in.Status = "draft"
		}
	} else {
		p, e = s.access(r, "project.update")
		if e != nil {
			return e
		}
		if in.Code != "" || in.Owner == nil {
			return iam.Invalid
		}
	}
	if !validStatus(in.Status) {
		return iam.Invalid
	}
	owner := p.Owner
	if in.Owner != nil {
		owner = *in.Owner
	}
	iam.EngineeringAudit(r, &p.ID, nil)
	iam.Audit(r, nil, map[string]any{"name": in.Name, "owner_user_id": owner, "status": in.Status})
	e = s.IAM.Transaction(r, "project.save", p.ID.String(), func(tx pgx.Tx) error {
		if !create {
			if e := s.writableState(r, &p, tx, in.Status != "archived"); e != nil {
				return e
			}
		}
		var active bool
		if e := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM iam.membership m JOIN iam.app_user u USING(user_id) WHERE tenant_id=$1 AND user_id=$2 AND u.status='active')`, tenant, owner).Scan(&active); e != nil {
			return e
		}
		if !active {
			return iam.Invalid
		}
		if create {
			_, e = tx.Exec(r.Context(), `INSERT INTO project.project(project_id,tenant_id,code,name,description,customer_name,customer_reference,owner_user_id,status) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, p.ID, tenant, in.Code, in.Name, in.Description, in.CustomerName, in.CustomerReference, owner, in.Status)
		} else {
			_, e = tx.Exec(r.Context(), `UPDATE project.project SET name=$1,description=$2,customer_name=$3,customer_reference=$4,owner_user_id=$5,status=$6,archived_at=CASE WHEN $6='archived' THEN coalesce(archived_at,now()) ELSE NULL END,revision=revision+1,updated_at=now() WHERE project_id=$7`, in.Name, in.Description, in.CustomerName, in.CustomerReference, owner, in.Status, p.ID)
		}
		if e != nil {
			return e
		}
		if create || owner != p.Owner {
			return s.owner(r, tx, p.ID, tenant, owner)
		}
		return nil
	})
	if e != nil {
		return e
	}
	return s.get(w, r, p.ID)
}
func (s *Service) owner(r *http.Request, tx pgx.Tx, project, tenant, user uuid.UUID) error {
	_, e := tx.Exec(r.Context(), `INSERT INTO project.member(member_id,project_id,user_id,invited_by) VALUES($1,$2,$3,$4) ON CONFLICT(project_id,user_id) DO UPDATE SET status='active'`, uuid.New(), project, user, iam.Current(r).UserID)
	if e != nil {
		return e
	}
	_, e = tx.Exec(r.Context(), `DELETE FROM iam.role_binding WHERE project_id=$1 AND user_id=$2`, project, user)
	if e != nil {
		return e
	}
	_, e = tx.Exec(r.Context(), `INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id,project_id) SELECT $1,$2,role_id,$3,$4 FROM iam.role WHERE protected AND name='DL' AND scope='project'`, uuid.New(), user, tenant, project)
	return e
}
func (s *Service) archive(w http.ResponseWriter, r *http.Request) error {
	p, e := s.access(r, "project.archive")
	if e != nil {
		return e
	}
	e = s.IAM.Transaction(r, "project.archive", p.ID.String(), func(tx pgx.Tx) error {
		if e := s.writable(r, &p, tx); e != nil {
			return e
		}
		_, e := tx.Exec(r.Context(), `UPDATE project.project SET status='archived',archived_at=now(),updated_at=now(),revision=revision+1 WHERE project_id=$1`, p.ID)
		return e
	})
	if e != nil {
		return e
	}
	return s.get(w, r, p.ID)
}
func (s *Service) candidates(w http.ResponseWriter, r *http.Request) error {
	tenant, e := s.tenant(r)
	if e != nil {
		return e
	}
	if r.PathValue("project_id") != "" {
		if _, e = s.access(r, "project.members.manage"); e != nil {
			return e
		}
	} else if !s.IAM.Allowed(r.Context(), iam.Current(r).UserID, "project.create", &tenant, nil, nil) {
		return iam.Denied
	}
	return s.IAM.List(w, r, `SELECT u.user_id::text,jsonb_build_object('user_id',u.user_id,'display_name',u.display_name,'username',u.username,'status',u.status) FROM iam.app_user u JOIN iam.membership m USING(user_id) WHERE m.tenant_id=$4 AND u.status IN('active','invited') AND u.user_id::text>$1 AND ($3='' OR u.display_name ILIKE '%'||$3||'%' OR u.username ILIKE '%'||$3||'%') ORDER BY u.user_id::text LIMIT $2`, tenant)
}
func (s *Service) roles(w http.ResponseWriter, r *http.Request) error {
	p, e := s.access(r, "project.members.read")
	if e != nil {
		return e
	}
	return s.IAM.List(w, r, `SELECT ro.role_id::text,jsonb_build_object('role_id',ro.role_id,'name',ro.name,'permissions',coalesce((SELECT jsonb_agg(permission_code) FROM iam.role_permission WHERE role_id=ro.role_id),'[]')) FROM iam.role ro WHERE ro.scope='project' AND (ro.tenant_id IS NULL OR ro.tenant_id=$4) AND ro.role_id::text>$1 AND ($3='' OR ro.name ILIKE '%'||$3||'%') ORDER BY ro.role_id::text LIMIT $2`, p.Tenant)
}
func (s *Service) members(w http.ResponseWriter, r *http.Request) error {
	p, e := s.access(r, "project.members.read")
	if e != nil {
		return e
	}
	return s.IAM.List(w, r, `SELECT m.member_id::text,`+memberJSON+memberFrom+` WHERE p.project_id=$4 AND m.member_id::text>$1 AND ($3='' OR u.display_name ILIKE '%'||$3||'%' OR u.username ILIKE '%'||$3||'%') ORDER BY m.member_id::text LIMIT $2`, p.ID)
}
func (s *Service) saveMember(w http.ResponseWriter, r *http.Request) error {
	p, e := s.access(r, "project.members.manage")
	if e != nil {
		return e
	}
	var in struct {
		User   uuid.UUID `json:"user_id"`
		Role   uuid.UUID `json:"role_id"`
		Status string    `json:"status"`
	}
	if iam.Decode(r, &in) != nil {
		return iam.Invalid
	}
	if in.Status == "" {
		in.Status = "active"
	}
	if in.Status != "active" && in.Status != "inactive" {
		return iam.Invalid
	}
	id := uuid.New()
	if r.Method == "PATCH" {
		id, e = iam.ID(r, "member_id")
		if e != nil {
			return e
		}
	}
	e = s.IAM.Transaction(r, "project.member.save", id.String(), func(tx pgx.Tx) error {
		if e := s.writable(r, &p, tx); e != nil {
			return e
		}
		if r.Method == "PATCH" {
			if e := tx.QueryRow(r.Context(), `SELECT user_id FROM project.member WHERE project_id=$1 AND member_id=$2`, p.ID, id).Scan(&in.User); e != nil {
				return iam.Missing
			}
		}
		if in.User == p.Owner {
			return &iam.Failure{Status: 409, Code: "PROJECT_OWNER_REQUIRED", Message: "Transfer ownership in settings before changing the owner membership"}
		}
		if r.Method == "POST" && s.IAM.AllowedWithDB(r.Context(), tx, iam.Current(r).UserID, "platform.users.manage", nil, nil, nil) {
			// 首次授权时由项目确定账号的内部归属。已有组织归属的账号继续走原有范围校验。
			var userID uuid.UUID
			err := tx.QueryRow(r.Context(), `SELECT user_id FROM iam.app_user WHERE user_id=$1 AND status IN('active','invited') FOR UPDATE`, in.User).Scan(&userID)
			if err != nil && err != pgx.ErrNoRows {
				return err
			}
			if err == nil {
				if _, err = tx.Exec(r.Context(), `INSERT INTO iam.membership (tenant_id,user_id) SELECT $1,$2 WHERE NOT EXISTS(SELECT 1 FROM iam.membership WHERE user_id=$2)`, p.Tenant, userID); err != nil {
					return err
				}
			}
		}
		var allowed bool
		if e := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM iam.membership WHERE tenant_id=$1 AND user_id=$2) AND EXISTS(SELECT 1 FROM iam.role ro JOIN iam.role_permission rp USING(role_id) WHERE ro.role_id=$3 AND ro.scope='project' AND (ro.tenant_id IS NULL OR ro.tenant_id=$1) AND rp.permission_code='project.read')`, p.Tenant, in.User, in.Role).Scan(&allowed); e != nil {
			return e
		}
		if !allowed {
			return iam.Invalid
		}
		if r.Method == "POST" {
			_, e = tx.Exec(r.Context(), `INSERT INTO project.member(member_id,project_id,user_id,status,invited_by) VALUES($1,$2,$3,$4,$5)`, id, p.ID, in.User, in.Status, iam.Current(r).UserID)
		} else {
			_, e = tx.Exec(r.Context(), `UPDATE project.member SET status=$1 WHERE member_id=$2`, in.Status, id)
		}
		if e != nil {
			return e
		}
		if _, e = tx.Exec(r.Context(), `DELETE FROM iam.role_binding WHERE project_id=$1 AND user_id=$2 AND deployment_id IS NULL`, p.ID, in.User); e != nil {
			return e
		}
		_, e = tx.Exec(r.Context(), `INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id,project_id) VALUES($1,$2,$3,$4,$5)`, uuid.New(), in.User, in.Role, p.Tenant, p.ID)
		if e != nil {
			return e
		}
		return s.bump(r.Context(), tx, p.ID)
	})
	if e != nil {
		return e
	}
	return s.IAM.One(w, r, `SELECT `+memberJSON+memberFrom+` WHERE m.member_id=$1`, id)
}
func (s *Service) removeMember(w http.ResponseWriter, r *http.Request) error {
	p, e := s.access(r, "project.members.manage")
	if e != nil {
		return e
	}
	id, e := iam.ID(r, "member_id")
	if e != nil {
		return e
	}
	e = s.IAM.Transaction(r, "project.member.remove", id.String(), func(tx pgx.Tx) error {
		if e := s.writable(r, &p, tx); e != nil {
			return e
		}
		var user uuid.UUID
		if e := tx.QueryRow(r.Context(), `SELECT user_id FROM project.member WHERE member_id=$1 AND project_id=$2`, id, p.ID).Scan(&user); e != nil {
			return iam.Missing
		}
		if user == p.Owner {
			return &iam.Failure{Status: 409, Code: "PROJECT_OWNER_REQUIRED", Message: "Transfer ownership first"}
		}
		if _, e := tx.Exec(r.Context(), `DELETE FROM iam.role_binding WHERE project_id=$1 AND user_id=$2`, p.ID, user); e != nil {
			return e
		}
		if _, e := tx.Exec(r.Context(), `DELETE FROM project.member WHERE member_id=$1`, id); e != nil {
			return e
		}
		return s.bump(r.Context(), tx, p.ID)
	})
	if e == nil {
		iam.OK(w)
	}
	return e
}
