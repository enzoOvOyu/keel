package cmdb

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"keel/services/api/internal/iam"
)

// ValidateExecutionTargets is the CMDB-owned batch authorization boundary for infrastructure jobs.
func (s *Service) ValidateExecutionTargets(ctx context.Context, p iam.Principal, project uuid.UUID, dep *uuid.UUID, ids []uuid.UUID, types []string) error {
	if e := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, project, dep, "cmdb.assets.read", false); e != nil {
		return e
	}
	var n int
	e := s.IAM.Pool.QueryRow(ctx, `SELECT count(DISTINCT a.ci_id) FROM cmdb.project_ci_assignment a JOIN cmdb.asset x USING(tenant_id,ci_id) WHERE a.tenant_id=$1 AND a.project_id=$2 AND ($3::uuid IS NULL OR a.deployment_id=$3) AND a.ci_id=ANY($4::uuid[]) AND a.recorded_to IS NULL AND tstzrange(a.valid_from,a.valid_to,'[)') @> now() AND (cardinality($5::text[])=0 OR x.asset_type=ANY($5::text[]))`, p.TenantID, project, dep, ids, types).Scan(&n)
	if e != nil {
		return e
	}
	unique := map[uuid.UUID]bool{}
	for _, id := range ids {
		unique[id] = true
	}
	if n != len(unique) {
		return iam.Denied
	}
	return nil
}

// ValidateFabricLaunchTargets checks current assignments when Fabric queues a new deployment.
func (s *Service) ValidateFabricLaunchTargets(ctx context.Context, tx pgx.Tx, p iam.Principal, ids []uuid.UUID) error {
	var count int
	// 与备件确认对原归属行的更新互斥，直到本次下发事务提交。
	err := tx.QueryRow(ctx, `SELECT count(*) FROM (
		SELECT ci_id FROM cmdb.project_ci_assignment
		WHERE tenant_id=$1 AND project_id=$2 AND ($3::uuid IS NULL OR deployment_id=$3)
		  AND ci_id=ANY($4::uuid[]) AND assignment_role<>'spare' AND recorded_to IS NULL
		  AND tstzrange(valid_from,valid_to,'[)') @> statement_timestamp()
		ORDER BY ci_id FOR SHARE
	) targets`, p.TenantID, p.ProjectID, p.DeploymentID, ids).Scan(&count)
	if err != nil {
		return err
	}
	if count != len(ids) {
		return failure(409, "FABRIC_EXECUTION_TARGETS_CHANGED", "所选设备中有设备已转为备件或移出当前实施范围。请调整目标后再提交。")
	}
	return nil
}

// ResolveProvisionHardwareDeployment returns the current authorized assignment's
// deployment even when the request came from a project-wide device list.
func (s *Service) ResolveProvisionHardwareDeployment(ctx context.Context, p iam.Principal, asset uuid.UUID) (*uuid.UUID, error) {
	if p.ProjectID == nil || p.TenantID == nil {
		return nil, iam.Invalid
	}
	if err := s.ValidateExecutionTargets(ctx, p, *p.ProjectID, p.DeploymentID, []uuid.UUID{asset},
		[]string{"server", "management_server", "storage", "storage_appliance", "compute_tray"}); err != nil {
		return nil, err
	}
	var dep *uuid.UUID
	err := s.IAM.Pool.QueryRow(ctx, `SELECT deployment_id FROM cmdb.project_ci_assignment
	 WHERE tenant_id=$1 AND project_id=$2 AND ci_id=$3 AND ($4::uuid IS NULL OR deployment_id=$4)
	  AND recorded_to IS NULL AND tstzrange(valid_from,valid_to,'[)') @> now()`,
		p.TenantID, p.ProjectID, asset, p.DeploymentID).Scan(&dep)
	return dep, err
}
