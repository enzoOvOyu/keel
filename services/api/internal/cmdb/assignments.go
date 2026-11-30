package cmdb

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
)

func (s *Service) assign(w http.ResponseWriter, r *http.Request) error {
	id, e := nonzeroID(r, "ciId")
	if e != nil {
		return e
	}
	var in contract.CmdbProjectCIAssignmentCreate
	if iam.Decode(r, &in) != nil || in.ProjectId == uuid.Nil || in.ValidFrom.IsZero() || in.DeploymentId != nil && *in.DeploymentId == uuid.Nil {
		return iam.Invalid
	}
	iam.EngineeringAudit(r, &in.ProjectId, in.DeploymentId)
	payload := struct {
		ID    uuid.UUID
		Input contract.CmdbProjectCIAssignmentCreate
	}{id, in}
	result, e := s.command(r, "cmdb.asset.assign", payload, func(tx pgx.Tx, _ uuid.UUID) error { _, e := s.authorize(r, tx, id, "cmdb.assets.update"); return e }, func(tx pgx.Tx) (commandResult, error) {
		return s.applyAssignment(r, tx, id, 0, in)
	})
	if e != nil {
		return e
	}
	iam.JSON(w, result.Status, result.Body)
	return nil
}

func (s *Service) closeAssignment(w http.ResponseWriter, r *http.Request) error {
	id, e := nonzeroID(r, "ciId")
	if e != nil {
		return e
	}
	assignment, e := nonzeroID(r, "assignmentId")
	if e != nil {
		return e
	}
	var in contract.CmdbTemporalClose
	if iam.Decode(r, &in) != nil {
		return iam.Invalid
	}
	expected, e := iam.Revision(r)
	if e != nil {
		return e
	}
	payload := struct {
		ID, Assignment uuid.UUID
		Input          contract.CmdbTemporalClose
		Revision       int64
	}{id, assignment, in, expected}
	result, e := s.command(r, "cmdb.asset.unassign", payload, func(tx pgx.Tx, _ uuid.UUID) error {
		// 关闭后不恢复创建者权限；重试仅通过原关联项目的当前权限读取原回执。
		var pr uuid.UUID
		var dep *uuid.UUID
		e := tx.QueryRow(r.Context(), `SELECT project_id,deployment_id FROM cmdb.project_ci_assignment WHERE tenant_id=$1 AND ci_id=$2 AND assignment_id=$3 ORDER BY revision DESC LIMIT 1`, iam.Current(r).TenantID, id, assignment).Scan(&pr, &dep)
		if e != nil {
			return e
		}
		return s.Projects.CheckEngineeringScope(r.Context(), tx, iam.Current(r), pr, dep, "cmdb.assets.update", false)
	}, func(tx pgx.Tx) (commandResult, error) {
		q := database.New(tx)
		c, e := q.CMDBLockCI(r.Context(), database.CMDBLockCIParams{TenantID: *iam.Current(r).TenantID, CiID: id})
		if e != nil {
			return commandResult{}, e
		}
		if _, e = s.authorize(r, tx, id, "cmdb.assets.update"); e != nil {
			return commandResult{}, e
		}
		var a contract.CmdbProjectCIAssignment
		e = tx.QueryRow(r.Context(), `SELECT assignment_id,ci_id,project_id,deployment_id,assignment_role,valid_from,valid_to,recorded_from,revision FROM cmdb.project_ci_assignment WHERE tenant_id=$1 AND ci_id=$2 AND assignment_id=$3 AND recorded_to IS NULL FOR UPDATE`, iam.Current(r).TenantID, id, assignment).Scan(&a.AssignmentId, &a.CiId, &a.ProjectId, &a.DeploymentId, &a.AssignmentRole, &a.ValidFrom, &a.ValidTo, &a.RecordedFrom, &a.Revision)
		if e != nil {
			return commandResult{}, e
		}
		if int64(a.Revision) != expected {
			return commandResult{}, failure(412, "REVISION_MISMATCH", "Assignment changed")
		}
		if !in.EffectiveAt.After(a.ValidFrom) || a.ValidTo != nil {
			return commandResult{}, iam.Invalid
		}
		if e = s.Projects.CheckEngineeringScope(r.Context(), tx, iam.Current(r), a.ProjectId, a.DeploymentId, "cmdb.assets.update", true); e != nil {
			return commandResult{}, e
		}
		var now time.Time
		if e = tx.QueryRow(r.Context(), `SELECT transaction_timestamp()`).Scan(&now); e != nil {
			return commandResult{}, e
		}
		_, e = tx.Exec(r.Context(), `UPDATE cmdb.project_ci_assignment SET recorded_to=$4 WHERE tenant_id=$1 AND assignment_id=$2 AND revision=$3`, iam.Current(r).TenantID, assignment, a.Revision, now)
		if e != nil {
			return commandResult{}, e
		}
		a.Revision++
		a.ValidTo = &in.EffectiveAt
		a.RecordedFrom = now
		_, e = tx.Exec(r.Context(), `INSERT INTO cmdb.project_ci_assignment(assignment_id,revision,tenant_id,ci_id,project_id,deployment_id,assignment_role,valid_from,valid_to,recorded_from,reason) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, assignment, a.Revision, iam.Current(r).TenantID, id, a.ProjectId, a.DeploymentId, a.AssignmentRole, a.ValidFrom, a.ValidTo, now, in.Reason)
		if e != nil {
			return commandResult{}, e
		}
		_, e = tx.Exec(r.Context(), `UPDATE cmdb.ci SET revision=revision+1,updated_at=now() WHERE tenant_id=$1 AND ci_id=$2`, iam.Current(r).TenantID, id)
		if e != nil {
			return commandResult{}, e
		}
		if e = s.change(r, tx, id, c.Revision+1, "ProjectAssignmentClosed", []string{"project_assignments"}); e != nil {
			return commandResult{}, e
		}
		data, _ := json.Marshal(contract.CmdbProjectCIAssignmentResponse{Data: a})
		return commandResult{ID: id, Status: 200, Body: data}, nil
	})
	if e != nil {
		return e
	}
	iam.JSON(w, result.Status, result.Body)
	return nil
}

func (s *Service) applyAssignment(r *http.Request, tx pgx.Tx, id uuid.UUID, revision int64, in contract.CmdbProjectCIAssignmentCreate) (commandResult, error) {
	return s.applyProjectAssignment(r, tx, id, revision, in, "engineering")
}

func (s *Service) applyProjectAssignment(r *http.Request, tx pgx.Tx, id uuid.UUID, revision int64, in contract.CmdbProjectCIAssignmentCreate, role string) (commandResult, error) {
	q := database.New(tx)
	c, e := q.CMDBLockCI(r.Context(), database.CMDBLockCIParams{TenantID: *iam.Current(r).TenantID, CiID: id})
	if e != nil {
		return commandResult{}, e
	}
	if revision > 0 && c.Revision != revision {
		return commandResult{}, failure(412, "REVISION_MISMATCH", "Reload this asset before assigning")
	}
	if _, e = s.authorize(r, tx, id, "cmdb.assets.update"); e != nil {
		return commandResult{}, e
	}
	if e = s.Projects.CheckEngineeringScope(r.Context(), tx, iam.Current(r), in.ProjectId, in.DeploymentId, "cmdb.assets.update", true); e != nil {
		return commandResult{}, e
	}
	if e = s.writeScope(r, tx, id); e != nil {
		return commandResult{}, e
	}
	a := contract.CmdbProjectCIAssignment{AssignmentId: uuid.New(), CiId: id, ProjectId: in.ProjectId, DeploymentId: in.DeploymentId, AssignmentRole: role, ValidFrom: in.ValidFrom, Revision: 1}
	e = tx.QueryRow(r.Context(), `INSERT INTO cmdb.project_ci_assignment(assignment_id,tenant_id,ci_id,project_id,deployment_id,valid_from,reason,assignment_role) VALUES($1,$2,$3,$4,$5,$6,coalesce($7,''),$8) RETURNING recorded_from`, a.AssignmentId, iam.Current(r).TenantID, id, in.ProjectId, in.DeploymentId, in.ValidFrom, in.Reason, role).Scan(&a.RecordedFrom)
	if e != nil {
		return commandResult{}, e
	}
	_, e = tx.Exec(r.Context(), `UPDATE cmdb.pending_asset_access SET consumed_at=now() WHERE tenant_id=$1 AND ci_id=$2 AND consumed_at IS NULL`, iam.Current(r).TenantID, id)
	if e != nil {
		return commandResult{}, e
	}
	_, e = tx.Exec(r.Context(), `UPDATE cmdb.ci SET revision=revision+1,updated_at=now() WHERE tenant_id=$1 AND ci_id=$2`, iam.Current(r).TenantID, id)
	if e != nil {
		return commandResult{}, e
	}
	if e = s.change(r, tx, id, c.Revision+1, "ProjectAssigned", []string{"project_assignments"}); e != nil {
		return commandResult{}, e
	}
	data, _ := json.Marshal(contract.CmdbProjectCIAssignmentResponse{Data: a})
	return commandResult{ID: id, Body: data, Status: 201}, nil
}
