package flows

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
)

// ValidateLifecycleReference checks persisted execution identity without contacting Kestra.
func (s *Service) ValidateLifecycleReference(ctx context.Context, p iam.Principal, kind string, id uuid.UUID) error {
	if p.ProjectID == nil {
		return iam.Denied
	}
	if err := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, *p.ProjectID, p.DeploymentID, "autojobs.execution.read", false); err != nil {
		return err
	}
	var query string
	switch kind {
	case "flows_execution":
		query = `SELECT keel_execution_id FROM flows.execution WHERE project_id=$1 AND deployment_id IS NOT DISTINCT FROM $2::uuid AND keel_execution_id=$3`
	case "flows_script_batch":
		query = `SELECT batch_id FROM flows.script_batch WHERE project_id=$1 AND deployment_id IS NOT DISTINCT FROM $2::uuid AND batch_id=$3`
	default:
		return iam.Invalid
	}
	err := s.IAM.Pool.QueryRow(ctx, query, p.ProjectID, p.DeploymentID, id).Scan(&id)
	if err == pgx.ErrNoRows {
		return iam.Missing
	}
	return err
}
