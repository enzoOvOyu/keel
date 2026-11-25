package provision

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
)

// FleetStatus enriches authorized CI rows within the Fleet read transaction.
// Installation, published delivery and later hardware maintenance are independent.
func (s *Service) FleetStatus(ctx context.Context, db database.DBTX, actor iam.Principal, project uuid.UUID, deployment *uuid.UUID, ids []uuid.UUID, at time.Time) (map[uuid.UUID]c.FleetProvision, bool, error) {
	var tenant uuid.UUID
	if err := db.QueryRow(ctx, `SELECT tenant_id FROM project.project WHERE project_id=$1`, project).Scan(&tenant); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, false, nil
		}
		return nil, false, err
	}
	actor.TenantID, actor.ProjectID, actor.DeploymentID = &tenant, &project, deployment
	installAllowed := s.IAM.AllowedWithDB(ctx, db, actor.UserID, "provision.read", &tenant, &project, deployment)
	hardwareAllowed := s.IAM.AllowedWithDB(ctx, db, actor.UserID, "provision.oob.read", &tenant, &project, deployment)
	if !installAllowed && !hardwareAllowed {
		return nil, false, nil
	}
	rows, err := db.Query(ctx, `
SELECT scope.asset_id,install.batch_id,install.target_id,install.state,install.updated_at,
 baseline.baseline_id,baseline.state,baseline.collected_at,delivery.cmdb_revision_id,delivery.delivered_at,
 maintenance.operation_id,maintenance.kind,maintenance.state,maintenance.updated_at
FROM (SELECT DISTINCT unnest($4::uuid[]) AS asset_id) scope
LEFT JOIN LATERAL (
 SELECT t.batch_id,t.target_id,t.state,t.updated_at
 FROM provision.install_target t JOIN provision.install_batch b USING(batch_id)
 JOIN provision.install_manifest m USING(manifest_id)
 WHERE $6 AND t.asset_id=scope.asset_id AND m.tenant_id=$1 AND m.project_id=$2 AND m.deployment_id IS NOT DISTINCT FROM $3
   AND t.updated_at<=$5
 ORDER BY t.updated_at DESC,t.target_id LIMIT 1
) install ON true
LEFT JOIN LATERAL (
 SELECT run.baseline_id,run.result->>'state' AS state,run.collected_at FROM provision.baseline_run run
 WHERE run.target_id=install.target_id AND run.created_at<=$5 AND (run.collected_at IS NULL OR run.collected_at<=$5)
 ORDER BY run.created_at DESC,run.baseline_id LIMIT 1
) baseline ON true
LEFT JOIN LATERAL (
 SELECT d.cmdb_revision_id,d.delivered_at
 FROM provision.install_target t JOIN provision.delivery_member dm USING(target_id)
 JOIN provision.delivery d USING(delivery_id) JOIN provision.install_batch b ON b.batch_id=t.batch_id
 JOIN provision.install_manifest m ON m.manifest_id=b.manifest_id
 WHERE $6 AND t.asset_id=scope.asset_id AND m.tenant_id=$1 AND m.project_id=$2 AND m.deployment_id IS NOT DISTINCT FROM $3
   AND d.delivered_at<=$5
 ORDER BY d.delivered_at DESC,d.delivery_id LIMIT 1
) delivery ON true
LEFT JOIN LATERAL (
 SELECT op.operation_id,op.kind,target.state,target.updated_at
 FROM provision.hardware_target target JOIN provision.hardware_operation op USING(operation_id)
 WHERE $7 AND target.asset_id=scope.asset_id AND op.tenant_id=$1 AND op.project_id=$2 AND op.deployment_id IS NOT DISTINCT FROM $3
  AND target.updated_at<=$5
 ORDER BY target.updated_at DESC,op.operation_id LIMIT 1
) maintenance ON true
WHERE install.target_id IS NOT NULL OR delivery.cmdb_revision_id IS NOT NULL OR maintenance.operation_id IS NOT NULL`,
		tenant, project, deployment, ids, at, installAllowed, hardwareAllowed)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	out := make(map[uuid.UUID]c.FleetProvision)
	for rows.Next() {
		var id uuid.UUID
		var item c.FleetProvision
		if err = rows.Scan(&id, &item.BatchId, &item.TargetId, &item.State, &item.UpdatedAt,
			&item.BaselineId, &item.BaselineState, &item.CollectedAt, &item.DeliveryRevisionId, &item.DeliveredAt,
			&item.LastOperationId, &item.LastOperationKind, &item.LastOperationState, &item.LastOperationAt); err != nil {
			return nil, false, err
		}
		out[id] = item
	}
	return out, installAllowed, rows.Err()
}
