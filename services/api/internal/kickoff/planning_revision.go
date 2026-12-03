package kickoff

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
)

func (s *Service) captureCommittedInput(ctx context.Context, tx pgx.Tx, actor iam.Principal, project uuid.UUID, dep *uuid.UUID, source uuid.UUID, cutoff time.Time) (uuid.UUID, error) {
	var generation uuid.UUID
	err := tx.QueryRow(ctx, `SELECT generation_id FROM kickoff.planning_run WHERE staging_import_id=$1`, source).Scan(&generation)
	if err == pgx.ErrNoRows {
		return s.captureScenarioInput(ctx, tx, actor, project, dep, source, cutoff)
	}
	if err != nil {
		return uuid.Nil, err
	}
	capture, ok := s.CMDB.(interface {
		CaptureSelectedPlanning(context.Context, pgx.Tx, iam.Principal, cm.CmdbRevisionCreate, []uuid.UUID) (uuid.UUID, error)
	})
	if !ok {
		return uuid.Nil, iam.Unavailable
	}
	var assets, connections []uuid.UUID
	err = tx.QueryRow(ctx, `WITH written AS MATERIALIZED (
 SELECT DISTINCT c.content->>'entity_type' kind,c.result_ci_id id FROM kickoff.candidate c
 WHERE c.import_id=$1 AND c.planning_generation_id=$2 AND c.committed_at IS NOT NULL AND c.result_ci_id IS NOT NULL
 AND coalesce(c.content#>>'{attributes,relationship_action}','')<>'remove')
 SELECT ARRAY(SELECT id FROM written WHERE kind='device' ORDER BY id),
 ARRAY(SELECT id FROM written WHERE kind='physical_connection' ORDER BY id)`, source, generation).Scan(&assets, &connections)
	if err != nil {
		return uuid.Nil, err
	}
	return capture.CaptureSelectedPlanning(ctx, tx, actor, cm.CmdbRevisionCreate{ProjectId: project, DeploymentId: dep, ValidAt: cutoff, SourceRevisionIds: []string{source.String()}, AssetIds: &assets}, connections)
}
