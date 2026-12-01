package project

import (
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"net/http"
	"time"
)

func (s *Service) deployments(w http.ResponseWriter, r *http.Request) error {
	p, e := s.access(r, "project.read")
	if e != nil {
		return e
	}
	return s.IAM.List(w, r, `SELECT deployment_id::text,to_jsonb(d) FROM project.deployment d WHERE project_id=$4 AND deployment_id::text>$1 AND ($3='' OR name ILIKE '%'||$3||'%' OR code ILIKE '%'||$3||'%') ORDER BY deployment_id::text LIMIT $2`, p.ID)
}
func (s *Service) deploymentScope(r *http.Request, permission string) (record, uuid.UUID, error) {
	id, e := iam.ID(r, "deployment_id")
	if e != nil {
		return record{}, id, e
	}
	var project uuid.UUID
	e = s.IAM.Pool.QueryRow(r.Context(), `SELECT project_id FROM project.deployment WHERE deployment_id=$1`, id).Scan(&project)
	if e != nil {
		return record{}, id, iam.Missing
	}
	r.SetPathValue("project_id", project.String())
	p, e := s.access(r, permission)
	iam.EngineeringAudit(r, &project, &id)
	return p, id, e
}
func (s *Service) getDeployment(w http.ResponseWriter, r *http.Request) error {
	_, id, e := s.deploymentScope(r, "project.read")
	if e != nil {
		return e
	}
	return s.IAM.One(w, r, `SELECT to_jsonb(d) FROM project.deployment d WHERE deployment_id=$1`, id)
}

type deploymentWrite struct {
	Code, Name, Status string
	Type               string     `json:"deployment_type"`
	Architecture       string     `json:"target_architecture"`
	Site               *uuid.UUID `json:"site_id"`
	Start              *time.Time `json:"start_at"`
	End                *time.Time `json:"end_at"`
}

func (s *Service) saveDeployment(w http.ResponseWriter, r *http.Request) error {
	var in deploymentWrite
	if iam.Decode(r, &in) != nil || in.Name == "" || len(in.Name) > 120 {
		return iam.Invalid
	}
	create := r.Method == "POST"
	var p record
	id := uuid.New()
	var e error
	if create {
		p, e = s.access(r, "project.update")
		if in.Status == "" {
			in.Status = "draft"
		}
		if !codePattern.MatchString(in.Code) {
			return iam.Invalid
		}
	} else {
		p, id, e = s.deploymentScope(r, "project.update")
		if in.Code != "" {
			return iam.Invalid
		}
	}
	if e != nil {
		return e
	}
	if !validStatus(in.Status) || (in.Start != nil && in.End != nil && in.End.Before(*in.Start)) {
		return iam.Invalid
	}
	iam.EngineeringAudit(r, &p.ID, &id)
	iam.Audit(r, nil, map[string]any{"name": in.Name, "status": in.Status, "target_architecture": in.Architecture})
	e = s.IAM.Transaction(r, "deployment.save", id.String(), func(tx pgx.Tx) error {
		var status string
		if e := tx.QueryRow(r.Context(), `SELECT status FROM project.project WHERE project_id=$1 FOR UPDATE`, p.ID).Scan(&status); e != nil {
			return e
		}
		if status == "archived" {
			return iam.Conflict
		}
		if create {
			_, e = tx.Exec(r.Context(), `INSERT INTO project.deployment(deployment_id,project_id,code,name,deployment_type,target_architecture,site_id,start_at,end_at,status) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, id, p.ID, in.Code, in.Name, in.Type, in.Architecture, in.Site, in.Start, in.End, in.Status)
		} else {
			revision, err := iam.Revision(r)
			if err != nil {
				return err
			}
			tag, err := tx.Exec(r.Context(), `UPDATE project.deployment SET name=$1,deployment_type=$2,target_architecture=$3,site_id=$4,start_at=$5,end_at=$6,status=$7,revision=revision+1,updated_at=now() WHERE deployment_id=$8 AND revision=$9 AND status<>'archived'`, in.Name, in.Type, in.Architecture, in.Site, in.Start, in.End, in.Status, id, revision)
			e = iam.Changed(tag.RowsAffected(), err)
		}
		if e != nil {
			return e
		}
		return s.bump(r.Context(), tx, p.ID)
	})
	if e != nil {
		return e
	}
	return s.IAM.One(w, r, `SELECT to_jsonb(d) FROM project.deployment d WHERE deployment_id=$1`, id)
}
func (s *Service) archiveDeployment(w http.ResponseWriter, r *http.Request) error {
	p, id, e := s.deploymentScope(r, "project.archive")
	if e != nil {
		return e
	}
	e = s.IAM.Transaction(r, "deployment.archive", id.String(), func(tx pgx.Tx) error {
		if e := s.writable(r, &p, tx); e != nil {
			return e
		}
		tag, e := tx.Exec(r.Context(), `UPDATE project.deployment SET status='archived',archived_at=now(),updated_at=now(),revision=revision+1 WHERE deployment_id=$1 AND status<>'archived'`, id)
		if e = iam.Changed(tag.RowsAffected(), e); e != nil {
			return e
		}
		return s.bump(r.Context(), tx, p.ID)
	})
	if e != nil {
		return e
	}
	return s.IAM.One(w, r, `SELECT to_jsonb(d) FROM project.deployment d WHERE deployment_id=$1`, id)
}
func (s *Service) contextData(r *http.Request, project, dep *uuid.UUID) (map[string]any, error) {
	p := iam.Current(r)
	var revision int64
	if e := s.IAM.Pool.QueryRow(r.Context(), `SELECT context_revision+coalesce((SELECT revision FROM project.project WHERE project_id=$2),0) FROM iam.session WHERE session_id=$1`, p.SessionID, project).Scan(&revision); e != nil {
		return nil, e
	}
	permissions := []string{}
	if project != nil {
		rows, e := s.IAM.Pool.Query(r.Context(), `SELECT DISTINCT rp.permission_code FROM iam.role_binding b JOIN iam.role_permission rp USING(role_id) WHERE b.user_id=$1 AND b.project_id=$2 AND b.tenant_id=$3 AND (b.deployment_id IS NULL OR b.deployment_id=$4) ORDER BY rp.permission_code`, p.UserID, project, p.TenantID, dep)
		if e != nil {
			return nil, e
		}
		defer rows.Close()
		for rows.Next() {
			var code string
			if e := rows.Scan(&code); e != nil {
				return nil, e
			}
			permissions = append(permissions, code)
		}
		if rows.Err() != nil {
			return nil, rows.Err()
		}
	}
	return map[string]any{"tenant_id": p.TenantID, "project_id": project, "deployment_id": dep, "revision": revision, "permissions": permissions, "can_create_project": p.TenantID != nil && s.IAM.Allowed(r.Context(), p.UserID, "project.create", p.TenantID, nil, nil)}, nil
}
func (s *Service) context(w http.ResponseWriter, r *http.Request) error {
	var project, dep *uuid.UUID
	if r.PathValue("project_id") != "" {
		p, e := s.access(r, "project.read")
		if e != nil {
			return e
		}
		project = &p.ID
	} else if iam.Current(r).ProjectID != nil {
		project, dep = iam.Current(r).ProjectID, iam.Current(r).DeploymentID
	} else {
		if e := s.IAM.Pool.QueryRow(r.Context(), `SELECT project_id,deployment_id FROM iam.session WHERE session_id=$1`, iam.Current(r).SessionID).Scan(&project, &dep); e != nil {
			return e
		}
		if project != nil && !s.IAM.Allowed(r.Context(), iam.Current(r).UserID, "project.read", iam.Current(r).TenantID, project, dep) {
			project, dep = nil, nil
		}
	}
	data, e := s.contextData(r, project, dep)
	if e == nil {
		iam.JSON(w, 200, data)
	}
	return e
}
func (s *Service) switchContext(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Project    *uuid.UUID `json:"project_id"`
		Deployment *uuid.UUID `json:"deployment_id"`
	}
	if iam.Decode(r, &in) != nil || (in.Project == nil && in.Deployment != nil) {
		return iam.Invalid
	}
	if _, e := s.tenant(r); e != nil {
		return e
	}
	p := iam.Current(r)
	if in.Project != nil && !s.IAM.Allowed(r.Context(), p.UserID, "project.read", p.TenantID, in.Project, in.Deployment) {
		return iam.Missing
	}
	iam.EngineeringAudit(r, in.Project, in.Deployment)
	e := s.IAM.Transaction(r, "project.context.switch", p.SessionID.String(), func(tx pgx.Tx) error {
		_, e := tx.Exec(r.Context(), `UPDATE iam.session SET project_id=$1,deployment_id=$2,context_revision=context_revision+1 WHERE session_id=$3`, in.Project, in.Deployment, p.SessionID)
		return e
	})
	if e != nil {
		return e
	}
	data, e := s.contextData(r, in.Project, in.Deployment)
	if e == nil {
		iam.JSON(w, 200, data)
	}
	return e
}
func (s *Service) overview(w http.ResponseWriter, r *http.Request) error {
	p, e := s.access(r, "project.read")
	if e != nil {
		return e
	}
	var dep *uuid.UUID
	if raw := r.URL.Query().Get("deployment_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return iam.Invalid
		}
		if !s.IAM.Allowed(r.Context(), iam.Current(r).UserID, "project.read", &p.Tenant, &p.ID, &id) {
			return iam.Missing
		}
		dep = &id
	}
	ctx, e := s.contextData(r, &p.ID, dep)
	if e != nil {
		return e
	}
	modules := []map[string]any{}
	blockers := []map[string]any{}
	for _, key := range []string{"cmdb", "kickoff", "topology", "fabric", "provision"} {
		route := "/" + key + "?project_id=" + p.ID.String()
		if dep != nil {
			route += "&deployment_id=" + dep.String()
		}
		modules = append(modules, map[string]any{"source_module": key, "source_object_id": nil, "source_revision": nil, "status": "UNKNOWN", "updated_at": nil, "freshness": "unknown", "action_route": route, "explanation": "Source module is not available in this phase"})
	}
	rows, e := s.IAM.Pool.Query(r.Context(), `SELECT jsonb_build_object('event_id',e.event_id,'action',e.action,'occurred_at',e.occurred_at,'actor_name',u.display_name) FROM platform.audit_event e LEFT JOIN iam.app_user u ON u.user_id=e.actor_user_id WHERE e.project_id=$1 AND ($2::uuid IS NULL OR e.deployment_id=$2) ORDER BY occurred_at DESC,event_id DESC LIMIT 10`, p.ID, dep)
	if e != nil {
		return e
	}
	defer rows.Close()
	activity := []json.RawMessage{}
	for rows.Next() {
		var item json.RawMessage
		if e := rows.Scan(&item); e != nil {
			return e
		}
		activity = append(activity, item)
	}
	if rows.Err() != nil {
		return rows.Err()
	}
	iam.JSON(w, 200, map[string]any{"context": ctx, "stage_summary": map[string]string{"status": "UNKNOWN", "explanation": "Project context is ready; engineering source modules are not available yet"}, "modules": modules, "releases": []any{}, "blockers": blockers, "recent_activity": activity})
	return nil
}
