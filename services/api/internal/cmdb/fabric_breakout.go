package cmdb

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"keel/services/api/internal/iam"
)

// FabricBreakoutCage identifies the observed parent that can implement a fixed
// planning channel. The child remains a planning CI until discovery sees it.
type FabricBreakoutCage struct {
	ParentPortID uuid.UUID
	ChannelCount int
}

func (s *Service) ReadFabricBreakoutCages(ctx context.Context, p iam.Principal, revision uuid.UUID, requests []NetworkConfigurationRequest) (map[uuid.UUID]map[uuid.UUID]FabricBreakoutCage, error) {
	assets := make([]uuid.UUID, 0, len(requests))
	for _, request := range requests {
		assets = append(assets, request.AssetID)
	}
	if p.ProjectID == nil {
		return nil, iam.Denied
	}
	if err := s.ValidateExecutionTargets(ctx, p, *p.ProjectID, p.DeploymentID, assets, []string{"switch", "router"}); err != nil {
		return nil, err
	}
	payload, err := json.Marshal(requests)
	if err != nil {
		return nil, err
	}
	rows, err := s.IAM.Pool.Query(ctx, `
WITH selected AS MATERIALIZED (
 SELECT w.asset_id, unnest(w.ports) AS port_id
 FROM jsonb_to_recordset($3::jsonb) AS w(asset_id uuid,ports uuid[])
), fixed_ports AS MATERIALIZED (
 SELECT p.ci_id,p.owner_asset_id,p.planning_topology
 FROM cmdb.revision_member m JOIN cmdb.network_port_period p ON p.tenant_id=m.tenant_id AND p.period_id=m.ports_ref
 WHERE m.tenant_id=$1 AND m.revision_id=$2 AND m.section='ports' AND p.fact_state='planned'
   AND p.planning_topology IS NOT NULL AND p.owner_asset_id IN (SELECT asset_id FROM selected)
)
SELECT s.asset_id,s.port_id,parent.ci_id,mode.child_count
FROM selected s
JOIN fixed_ports child ON child.owner_asset_id=s.asset_id AND child.ci_id=s.port_id
JOIN cmdb.revision_member bm ON bm.tenant_id=$1 AND bm.revision_id=$2 AND bm.section='bindings' AND bm.object_id=s.asset_id
JOIN cmdb.model_binding_period b ON b.tenant_id=bm.tenant_id AND b.period_id=bm.bindings_ref
JOIN cmdb.model_binding_period active ON active.tenant_id=b.tenant_id AND active.asset_id=b.asset_id
 AND active.model_revision_id=b.model_revision_id AND active.recorded_to IS NULL AND active.valid_to IS NULL
JOIN cmdb.infrastructure_profile infra ON infra.model_revision_id=b.model_revision_id AND infra.switch_asic LIKE 'NVIDIA Spectrum%'
JOIN cmdb.port_template t ON t.model_revision_id=b.model_revision_id AND t.template_path=child.planning_topology->>'template_path'
 AND t.component_template_ref IS NULL AND t.port_kind='ethernet' AND t.template_path ~ '^ports/[1-9][0-9]*$'
JOIN cmdb.port_breakout_mode mode ON mode.model_revision_id=t.model_revision_id AND mode.template_path=t.template_path
 AND mode.mode_name=child.planning_topology->>'port_mode' AND mode.child_count IN (2,4,8)
JOIN cmdb.network_port_period parent ON parent.tenant_id=$1 AND parent.owner_asset_id=s.asset_id AND parent.component_id IS NULL
 AND parent.name='swp'||split_part(t.template_path,'/',2) AND parent.port_kind='ethernet'
 AND parent.fact_state='observed' AND parent.recorded_to IS NULL AND parent.valid_to IS NULL
WHERE nullif(child.planning_topology->>'channel_path','') IS NOT NULL
  AND NOT EXISTS (
   SELECT 1 FROM fixed_ports other
   WHERE other.owner_asset_id=s.asset_id AND other.planning_topology->>'template_path'=t.template_path
    AND nullif(other.planning_topology->>'port_mode','') IS DISTINCT FROM mode.mode_name
  )
  AND NOT EXISTS (
   SELECT 1 FROM fixed_ports other
   WHERE other.owner_asset_id=s.asset_id
    AND other.planning_topology->>'template_path'=ANY(mode.requires_disabled_template_paths)
  )
  AND NOT EXISTS (
   SELECT 1 FROM cmdb.connection_port_occupancy live
   WHERE live.tenant_id=$1 AND live.port_id=parent.ci_id
     AND live.fact_state='observed' AND live.recorded_to IS NULL AND live.valid_to IS NULL
  )`, p.TenantID, revision, payload)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[uuid.UUID]map[uuid.UUID]FabricBreakoutCage)
	for rows.Next() {
		var asset, child uuid.UUID
		var cage FabricBreakoutCage
		if err := rows.Scan(&asset, &child, &cage.ParentPortID, &cage.ChannelCount); err != nil {
			return nil, err
		}
		if out[asset] == nil {
			out[asset] = make(map[uuid.UUID]FabricBreakoutCage)
		}
		out[asset][child] = cage
	}
	return out, rows.Err()
}
