package cmdb

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"keel/services/api/internal/iam"
	"keel/services/api/internal/lifecycle/evidence"
)

// ReadLifecycleFacilitySubjects resolves only recorded facility equipment CIs
// in the chosen rack populations, with the same model regardless of platform.
func (s *Service) ReadLifecycleFacilitySubjects(ctx context.Context, p iam.Principal, revision uuid.UUID, racks []uuid.UUID) ([]evidence.DeliveryTarget, error) {
	if len(racks) == 0 {
		return nil, nil
	}
	if p.ProjectID == nil || p.TenantID == nil {
		return nil, iam.Invalid
	}
	manifest, err := s.ReadRevision(ctx, p, revision)
	if err != nil {
		return nil, err
	}
	if *p.ProjectID != manifest.ProjectId || !sameID(p.DeploymentID, manifest.DeploymentId) {
		return nil, iam.Missing
	}
	rows, err := s.IAM.Pool.Query(ctx, `WITH assets AS MATERIALIZED (
 SELECT a.ci_id,a.display_name,a.asset_type,a.parent_asset_id
 FROM cmdb.revision_member rm
 JOIN cmdb.asset_version a ON a.tenant_id=rm.tenant_id AND a.ci_id=rm.assets_ref AND a.revision=rm.version_number
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='assets'
 AND a.asset_type IN('rack','rack_scale_system','server','management_server','storage','storage_appliance','compute_tray','switch_tray','power_shelf','pdu','cdu','cooling_distribution_unit')
), placements AS MATERIALIZED (
 SELECT DISTINCT ON (p.asset_id) p.asset_id,p.rack_id FROM cmdb.revision_member rm
 JOIN cmdb.rack_placement_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.placements_ref
 JOIN assets a ON a.ci_id=p.asset_id
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='placements'
 ORDER BY p.asset_id,CASE p.fact_state WHEN 'verified' THEN 0 WHEN 'observed' THEN 1 ELSE 2 END,p.period_id
)
SELECT a.ci_id,a.display_name,a.asset_type,r.ci_id,r.display_name
FROM assets a
LEFT JOIN assets parent ON parent.ci_id=a.parent_asset_id
LEFT JOIN placements p ON p.asset_id=a.ci_id
LEFT JOIN placements containing ON containing.asset_id=parent.ci_id
JOIN assets r ON r.asset_type='rack' AND r.ci_id=coalesce(p.rack_id,containing.rack_id,
 CASE WHEN parent.asset_type='rack' THEN parent.ci_id WHEN parent.asset_type='rack_scale_system' THEN parent.parent_asset_id END)
WHERE a.asset_type NOT IN ('rack','rack_scale_system') AND r.ci_id=ANY($3::uuid[])
ORDER BY r.ci_id,a.asset_type,a.ci_id`, p.TenantID, revision, racks)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (out evidence.DeliveryTarget, err error) {
		out.Group = "facility"
		err = row.Scan(&out.ID, &out.Label, &out.AssetType, &out.RackID, &out.RackLabel)
		return
	})
}
