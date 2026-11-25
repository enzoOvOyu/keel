package cmdb

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/lifecycle/evidence"
)

const lifecycleInstallAssetTypes = "('server','management_server','storage','storage_appliance','compute_tray')"

// ReadLifecycleDeliveryTargets enumerates the engineering members of a fixed
// revision using the Fabric and Provision project eligibility rules.
func (s *Service) ReadLifecycleDeliveryTargets(ctx context.Context, p iam.Principal, revision uuid.UUID) ([]evidence.DeliveryTarget, error) {
	if p.ProjectID == nil || p.TenantID == nil || revision == uuid.Nil {
		return nil, iam.Invalid
	}
	manifest, err := s.ReadRevision(ctx, p, revision)
	if err != nil {
		return nil, err
	}
	if manifest.ProjectId != *p.ProjectID || !sameID(manifest.DeploymentId, p.DeploymentID) {
		return nil, iam.Missing
	}
	rows, err := s.IAM.Pool.Query(ctx, `WITH spare_assignments AS MATERIALIZED (
 SELECT assignment_id,revision FROM cmdb.project_ci_assignment
 WHERE tenant_id=$1 AND project_id=$3 AND ($4::uuid IS NULL OR deployment_id=$4) AND assignment_role='spare'
), spares AS MATERIALIZED (
 SELECT rm.object_id FROM cmdb.revision_member rm JOIN spare_assignments spare
 ON spare.assignment_id=rm.assignments_ref AND spare.revision=rm.version_number
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='assignments'
), eligible AS MATERIALIZED (
 SELECT rm.tenant_id,rm.revision_id,rm.object_id,rm.assets_ref,rm.version_number
 FROM cmdb.revision_member rm
 JOIN cmdb.asset_version v ON v.tenant_id=rm.tenant_id AND v.ci_id=rm.assets_ref AND v.revision=rm.version_number
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='assets'
 AND v.ci_id NOT IN (SELECT object_id FROM spares)
 AND CASE WHEN v.asset_type IN `+lifecycleInstallAssetTypes+` THEN true ELSE (`+fabricImplementationDevice+`) END
), placements AS MATERIALIZED (
 SELECT DISTINCT ON (p.asset_id) p.asset_id,p.rack_id FROM cmdb.revision_member rm
 JOIN cmdb.rack_placement_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.placements_ref
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='placements'
 ORDER BY p.asset_id,(p.fact_state='planned') DESC,p.period_id
), racks AS MATERIALIZED (
 SELECT v.ci_id,v.display_name FROM cmdb.revision_member rm
 JOIN cmdb.asset_version v ON v.tenant_id=rm.tenant_id AND v.ci_id=rm.assets_ref AND v.revision=rm.version_number
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='assets' AND v.asset_type='rack'
), parents AS MATERIALIZED (
 SELECT v.ci_id,v.display_name,v.asset_type,v.parent_asset_id FROM cmdb.revision_member rm
 JOIN cmdb.asset_version v ON v.tenant_id=rm.tenant_id AND v.ci_id=rm.assets_ref AND v.revision=rm.version_number
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='assets' AND v.asset_type IN('rack','rack_scale_system')
)
SELECT v.ci_id,v.display_name,v.asset_type,
 coalesce(nullif(v.attributes->>'device_role',''),nullif(v.attributes#>>'{reviewed_import,engineering,device.role}',''),v.attributes#>>'{reviewed_import,device_role}',''),
 coalesce(mb.model_revision_id,compatibility.model_revision_id),
 CASE WHEN v.asset_type IN `+lifecycleInstallAssetTypes+` THEN 'compute' ELSE 'network' END,
 CASE WHEN mb.model_revision_id IS NOT NULL THEN direct_gpu.quantity ELSE compatibility.gpu_quantity END,
 v.parent_asset_id,coalesce(parent.display_name,''),rack.ci_id,coalesce(rack.display_name,''),
 coalesce(product.model_name,inherited_product.model_name,''),coalesce(family.name,'')
FROM eligible rm `+provisionAssetJoin+provisionExpectationJoins+`
LEFT JOIN cmdb.model_revision inherited_model ON inherited_model.model_revision_id=compatibility.model_revision_id AND (inherited_model.tenant_id IS NULL OR inherited_model.tenant_id=$1)
LEFT JOIN cmdb.product_model inherited_product ON inherited_product.model_id=inherited_model.model_id
LEFT JOIN cmdb.product_family family ON family.family_id=coalesce(product.family_id,inherited_product.family_id)
LEFT JOIN placements placed ON placed.asset_id=v.ci_id
LEFT JOIN placements containing ON containing.asset_id=v.parent_asset_id
LEFT JOIN parents parent ON parent.ci_id=v.parent_asset_id
LEFT JOIN racks rack ON rack.ci_id=coalesce(placed.rack_id,containing.rack_id,
 CASE WHEN parent.asset_type='rack' THEN parent.ci_id ELSE parent.parent_asset_id END)
ORDER BY v.ci_id`, p.TenantID, revision, p.ProjectID, p.DeploymentID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (out evidence.DeliveryTarget, err error) {
		err = row.Scan(&out.ID, &out.Label, &out.AssetType, &out.Role, &out.ModelRevisionID, &out.Group, &out.ExpectedGPUCount,
			&out.ParentID, &out.ParentLabel, &out.RackID, &out.RackLabel, &out.ModelLabel, &out.ModelFamily)
		return
	})
}

// ReadLifecycleDeliveryRacks exposes the fixed rack population, including racks
// without installed targets. It uses the same revision membership as Topology.
func (s *Service) ReadLifecycleDeliveryRacks(ctx context.Context, p iam.Principal, revision uuid.UUID) ([]evidence.DeliveryTarget, error) {
	if p.ProjectID == nil || p.TenantID == nil {
		return nil, iam.Invalid
	}
	m, err := s.ReadRevision(ctx, p, revision)
	if err != nil {
		return nil, err
	}
	if m.ProjectId != *p.ProjectID || !sameID(m.DeploymentId, p.DeploymentID) {
		return nil, iam.Missing
	}
	assets, err := readLifecycleRevisionAssets(ctx, s.IAM.Pool, m, evidence.Scope{AssetTypes: []string{"rack"}}, "recorded")
	if err != nil {
		return nil, err
	}
	var out []evidence.DeliveryTarget
	for _, rack := range assets {
		out = append(out, evidence.DeliveryTarget{ID: rack.ID, Label: rack.Label, AssetType: "rack",
			Group: "facility", RackID: &rack.ID, RackLabel: rack.Label, ModelRevisionID: rack.Model})
	}
	return out, nil
}
