package cmdb

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/lifecycle/evidence"
)

// ReadLifecyclePlanningAddressBindings resolves explicit interface names to
// stable CIs inside the authorized, fixed CMDB input to Fabric.
func (s *Service) ReadLifecyclePlanningAddressBindings(ctx context.Context, p iam.Principal, revision uuid.UUID, assetIDs []uuid.UUID) ([]evidence.DeliveryNetworkInterface, error) {
	if len(assetIDs) == 0 {
		return nil, nil
	}
	m, err := s.lifecycleEngineeringRevision(ctx, p, revision)
	if err != nil {
		return nil, err
	}
	rows, err := s.IAM.Pool.Query(ctx, `
 SELECT i.owner_asset_id,i.ci_id,i.name,v.display_name
 FROM cmdb.revision_member rm
 JOIN cmdb.network_interface_period i ON i.tenant_id=rm.tenant_id AND i.period_id=rm.interfaces_ref
 JOIN cmdb.revision_member a ON a.tenant_id=rm.tenant_id AND a.revision_id=rm.revision_id
    AND a.section='assets' AND a.object_id=i.owner_asset_id
 JOIN cmdb.asset_version v ON v.tenant_id=a.tenant_id AND v.ci_id=a.assets_ref AND v.revision=a.version_number
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='interfaces' AND i.owner_asset_id=ANY($3::uuid[])
 ORDER BY i.owner_asset_id,i.name,i.ci_id`, m.TenantId, revision, assetIDs)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (item evidence.DeliveryNetworkInterface, err error) {
		err = row.Scan(&item.AssetID, &item.ID, &item.Name, &item.Label)
		return
	})
}

func (s *Service) lifecycleEngineeringRevision(ctx context.Context, p iam.Principal, revision uuid.UUID) (c.CmdbRevisionManifest, error) {
	if p.TenantID == nil || p.ProjectID == nil || revision == uuid.Nil {
		return c.CmdbRevisionManifest{}, iam.Invalid
	}
	m, err := s.ReadRevision(ctx, p, revision)
	if err != nil {
		return m, err
	}
	if m.TenantId != *p.TenantID || m.ProjectId != *p.ProjectID || !sameID(m.DeploymentId, p.DeploymentID) {
		return c.CmdbRevisionManifest{}, iam.Missing
	}
	return m, nil
}

const lifecycleRackAssemblySQL = `
 WITH assets AS MATERIALIZED (
   SELECT v.ci_id,v.display_name,v.asset_type,v.parent_asset_id,v.fact_state,v.provenance
   FROM cmdb.revision_member rm
   JOIN cmdb.asset_version v ON v.tenant_id=rm.tenant_id AND v.ci_id=rm.assets_ref AND v.revision=rm.version_number
   WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='assets'
     AND v.asset_type IN('rack','rack_scale_system','compute_tray','switch_tray','power_shelf','switch')
 ), placements AS (
   SELECT DISTINCT ON (p.asset_id) p.asset_id,p.rack_id
   FROM cmdb.revision_member rm
   JOIN cmdb.rack_placement_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.placements_ref
   JOIN assets system ON system.ci_id=p.asset_id AND system.asset_type='rack_scale_system'
   WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='placements'
   ORDER BY p.asset_id,(p.fact_state='observed') DESC,p.period_id
 ), systems AS (
   SELECT a.ci_id,a.display_name,rack.ci_id AS rack_id,b.model_revision_id
   FROM assets a
   LEFT JOIN placements p ON p.asset_id=a.ci_id
   JOIN assets rack ON rack.asset_type='rack' AND rack.ci_id=coalesce(p.rack_id,a.parent_asset_id)
                   AND rack.ci_id=ANY($3::uuid[])
   LEFT JOIN cmdb.revision_member rm ON rm.tenant_id=$1 AND rm.revision_id=$2
     AND rm.section='bindings' AND rm.object_id=a.ci_id
   LEFT JOIN cmdb.model_binding_period b ON b.tenant_id=rm.tenant_id AND b.period_id=rm.bindings_ref
   WHERE a.asset_type='rack_scale_system'
 ), templates AS MATERIALIZED (
   SELECT a.model_revision_id,a.asset_type,sum(a.quantity)::integer AS quantity
   FROM cmdb.assembly_template a
   WHERE a.model_revision_id IN (SELECT model_revision_id FROM systems)
   AND a.asset_type IN('compute_tray','switch_tray','power_shelf','switch')
   GROUP BY a.model_revision_id,a.asset_type
 ), legacy_templates AS (
   SELECT a.model_revision_id,
     CASE a.template_path WHEN 'compute-trays' THEN 'compute_tray' ELSE 'switch_tray' END AS asset_type,
     a.quantity
   FROM cmdb.component_template a
   WHERE a.model_revision_id IN (SELECT model_revision_id FROM systems) AND a.component_type='tray_module'
     AND a.template_path IN ('compute-trays','switch-trays')
 ), members AS (
   SELECT a.parent_asset_id,a.asset_type,
     count(*) FILTER (WHERE a.fact_state IN ('planned','expected'))::integer AS planned,
     count(*) FILTER (WHERE a.fact_state IN ('observed','verified'))::integer AS observed,
     jsonb_agg(jsonb_build_object('id',a.ci_id,'state',a.fact_state,'provenance',a.provenance)
       ORDER BY a.ci_id) AS evidence
   FROM assets a
   JOIN systems s ON s.ci_id=a.parent_asset_id
   WHERE a.asset_type IN('compute_tray','switch_tray','power_shelf','switch')
   GROUP BY a.parent_asset_id,a.asset_type
 )
 SELECT s.rack_id,s.ci_id,k.asset_type,s.model_revision_id,s.display_name,
   coalesce(t.quantity,l.quantity,
     CASE WHEN k.asset_type='power_shelf' AND jsonb_typeof(m.extensions->'power_shelf_count')='number'
          THEN (m.extensions->>'power_shelf_count')::numeric::integer END) AS expected,
   coalesce(a.planned,0),coalesce(a.observed,0),coalesce(a.evidence,'[]')
 FROM systems s
 CROSS JOIN (VALUES ('compute_tray'),('switch_tray'),('power_shelf'),('switch')) k(asset_type)
 LEFT JOIN cmdb.model_revision m ON m.model_revision_id=s.model_revision_id
 LEFT JOIN templates t ON t.model_revision_id=s.model_revision_id AND t.asset_type=k.asset_type
 LEFT JOIN legacy_templates l ON l.model_revision_id=s.model_revision_id AND l.asset_type=k.asset_type
 LEFT JOIN members a ON a.parent_asset_id=s.ci_id AND a.asset_type=k.asset_type
 ORDER BY s.rack_id,s.ci_id,k.asset_type`

// ReadLifecycleRackAssembly reads explicit rack-scale assembly children. Model
// requirements, planned assets, and confirmed observed assets remain distinct.
func (s *Service) ReadLifecycleRackAssembly(ctx context.Context, p iam.Principal, revision uuid.UUID, rackIDs []uuid.UUID) ([]evidence.DeliveryRackComponent, error) {
	if len(rackIDs) == 0 {
		return nil, nil
	}
	m, err := s.lifecycleEngineeringRevision(ctx, p, revision)
	if err != nil {
		return nil, err
	}
	source := lifecycleRevisionSource(m)
	rows, err := s.IAM.Pool.Query(ctx, lifecycleRackAssemblySQL, m.TenantId, revision, rackIDs)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (item evidence.DeliveryRackComponent, err error) {
		var raw []byte
		err = row.Scan(&item.RackID, &item.SystemID, &item.Kind, &item.ModelRevisionID, &item.Label,
			&item.Expected, &item.Planned, &item.Recorded, &raw)
		if err != nil {
			return item, err
		}
		if item.Expected != nil && item.ModelRevisionID != nil {
			item.References = append(item.References, evidence.Reference{
				System: "cmdb", Kind: "model_revision", ID: *item.ModelRevisionID,
				SourceRevision: item.ModelRevisionID.String(),
				EvidenceRef:    fmt.Sprintf("keel://cmdb/model-revisions/%s/assembly/%s", item.ModelRevisionID, item.Kind),
			})
			item.Complete = *item.Expected > 0 && item.Recorded >= *item.Expected
		}
		var members []struct {
			ID         uuid.UUID             `json:"id"`
			State      string                `json:"state"`
			Provenance []c.CmdbProvenanceRef `json:"provenance"`
		}
		if err := json.Unmarshal(raw, &members); err != nil {
			return item, err
		}
		for _, member := range members {
			refs := lifecycleRefs(source, "assembly_member", member.ID, member.Provenance)
			if member.State == "observed" || member.State == "verified" {
				item.References = append(item.References, refs...)
			} else {
				item.PlannedReferences = append(item.PlannedReferences, refs...)
			}
		}
		return item, nil
	})
	if err != nil {
		return nil, err
	}
	// 期望由当前型号定义。没有配置带外管理交换机的整柜不人为增加该类检查要求。
	filtered := out[:0]
	for _, item := range out {
		if item.Kind != "switch" || item.Expected != nil || item.Planned > 0 || item.Recorded > 0 {
			filtered = append(filtered, item)
		}
	}
	return filtered, nil
}
