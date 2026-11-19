package cmdb

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"time"
)

func (s *Service) TopologyProjectAssets(ctx context.Context, p iam.Principal, project uuid.UUID, dep *uuid.UUID) ([]uuid.UUID, error) {
	if e := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, project, dep, "cmdb.assets.read", false); e != nil {
		return nil, e
	}
	rows, e := s.IAM.Pool.Query(ctx, `SELECT DISTINCT a.ci_id FROM cmdb.project_ci_assignment a JOIN cmdb.asset x USING(tenant_id,ci_id) WHERE a.tenant_id=$1 AND a.project_id=$2 AND ($3::uuid IS NULL OR a.deployment_id=$3) AND a.recorded_to IS NULL AND tstzrange(a.valid_from,a.valid_to,'[)') @> now() ORDER BY a.ci_id`, p.TenantID, project, dep)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	ids := []uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		if e = rows.Scan(&id); e != nil {
			return nil, e
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
func (s *Service) CaptureTopologyPreparation(ctx context.Context, tx pgx.Tx, p iam.Principal, project uuid.UUID, dep *uuid.UUID, ids []uuid.UUID, source uuid.UUID) (uuid.UUID, error) {
	result, e := s.applyRevisionCapture(importContext(ctx, &p), tx, c.CmdbRevisionCreate{ProjectId: project, DeploymentId: dep, AssetIds: &ids, ValidAt: time.Now().UTC(), SourceRevisionIds: []string{source.String()}})
	if e != nil {
		return uuid.Nil, e
	}
	var response c.CmdbRevisionResponse
	e = json.Unmarshal(result.Body, &response)
	return response.Data.CmdbRevision.RevisionId, e
}

// CaptureKickoffInput pins the project projection in the same transaction as
// the owning Kickoff import receipt.
func (s *Service) CaptureKickoffInput(ctx context.Context, tx pgx.Tx, p iam.Principal, in c.CmdbRevisionCreate) (uuid.UUID, error) {
	result, err := s.applyRevisionCapture(importContext(ctx, &p), tx, in)
	if err != nil {
		return uuid.Nil, err
	}
	var response c.CmdbRevisionResponse
	err = json.Unmarshal(result.Body, &response)
	return response.Data.CmdbRevision.RevisionId, err
}

func (s *Service) TopologySnapshotAssets(ctx context.Context, p iam.Principal, revision, project uuid.UUID, dep *uuid.UUID) ([]uuid.UUID, error) {
	m, err := s.ReadRevision(ctx, p, revision)
	if err != nil {
		return nil, err
	}
	if m.ProjectId != project || !sameID(m.DeploymentId, dep) {
		return nil, iam.Missing
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT object_id FROM cmdb.revision_member WHERE tenant_id=$1 AND revision_id=$2 AND section='assets' ORDER BY object_id`, p.TenantID, revision)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}
