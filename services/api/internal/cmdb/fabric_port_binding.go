package cmdb

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
)

// ReadFabricPortNames resolves catalog sockets through observed ports of the same
// device. The fixed port ID stays the identity used by the configuration artifact.
func (s *Service) ReadFabricPortNames(ctx context.Context, p iam.Principal, revision uuid.UUID, requests []NetworkConfigurationRequest) (map[uuid.UUID]map[uuid.UUID]string, error) {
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
	return fabricPortNames(ctx, s.IAM.Pool, *p.TenantID, revision, requests)
}

func fabricPortNames(ctx context.Context, db database.DBTX, tenant, revision uuid.UUID, requests []NetworkConfigurationRequest) (map[uuid.UUID]map[uuid.UUID]string, error) {
	payload, err := json.Marshal(requests)
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(ctx, `
WITH selected AS MATERIALIZED (
 SELECT s.asset_id, s.naming, unnest(s.ports) AS port_id
 FROM jsonb_to_recordset($3::jsonb) AS s(asset_id uuid,naming text,ports uuid[])
), candidates AS MATERIALIZED (
 SELECT s.asset_id,s.port_id,
  CASE
   WHEN s.naming='cumulus-nvue-5.16.v1' AND infra.switch_asic LIKE 'NVIDIA Spectrum%'
     AND template.connector='RJ45' AND template.template_path ~ '^ports/[1-9][0-9]*$'
    THEN 'swp'||split_part(template.template_path,'/',2)
   WHEN s.naming='cisco-nxos-10.4.v1' AND template.name ~ '^(Ethernet[0-9]+/[0-9]+(/[0-9]+)?|mgmt0)$'
    THEN template.name
  END AS native_name
 FROM selected s
 JOIN cmdb.revision_member m ON m.tenant_id=$1 AND m.revision_id=$2 AND m.section='ports' AND m.object_id=s.port_id
 JOIN cmdb.network_port_period planned ON planned.tenant_id=m.tenant_id AND planned.period_id=m.ports_ref
    AND planned.owner_asset_id=s.asset_id AND planned.fact_state='planned' AND planned.port_kind='ethernet'
 JOIN cmdb.revision_member bm ON bm.tenant_id=$1 AND bm.revision_id=$2 AND bm.section='bindings' AND bm.object_id=s.asset_id
 JOIN cmdb.model_binding_period binding ON binding.tenant_id=bm.tenant_id AND binding.period_id=bm.bindings_ref
 JOIN cmdb.port_template template ON template.model_revision_id=binding.model_revision_id
    AND template.template_path=planned.planning_topology->>'template_path'
    AND template.name=planned.name AND template.port_kind IN ('physical','ethernet') AND template.component_template_ref IS NULL
 LEFT JOIN cmdb.infrastructure_profile infra ON infra.model_revision_id=binding.model_revision_id
 WHERE planned.component_id IS NULL AND planned.planning_topology->>'channel_path' IS NULL
  AND EXISTS (
    SELECT 1 FROM cmdb.model_binding_period active WHERE active.tenant_id=$1 AND active.asset_id=s.asset_id
     AND active.model_revision_id=binding.model_revision_id AND active.recorded_to IS NULL AND active.valid_to IS NULL
  )
), matched AS (
 SELECT c.asset_id,c.port_id,c.native_name,observed.ci_id AS observed_id,
   count(*) OVER (PARTITION BY c.asset_id,c.port_id) AS matches,
   count(*) OVER (PARTITION BY c.asset_id,c.native_name) AS claims
 FROM candidates c
 JOIN cmdb.network_port_period observed ON observed.tenant_id=$1 AND observed.owner_asset_id=c.asset_id
   AND observed.name=c.native_name AND observed.port_kind='ethernet' AND observed.component_id IS NULL
   AND observed.fact_state='observed' AND observed.recorded_to IS NULL AND observed.valid_to IS NULL
)
SELECT m.asset_id,m.port_id,m.native_name
FROM matched m
WHERE m.matches=1 AND m.claims=1
 AND NOT EXISTS (
   SELECT 1 FROM cmdb.revision_member fixed
   WHERE fixed.tenant_id=$1 AND fixed.revision_id=$2 AND fixed.section='ports'
     AND fixed.object_id=m.observed_id AND fixed.object_id<>m.port_id
 )
 AND NOT EXISTS (
   SELECT 1 FROM cmdb.network_port_period conflicting
   WHERE conflicting.tenant_id=$1 AND conflicting.ci_id=m.port_id AND conflicting.fact_state='observed'
     AND conflicting.recorded_to IS NULL AND conflicting.valid_to IS NULL AND conflicting.name<>m.native_name
 )`, tenant, revision, payload)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]map[uuid.UUID]string{}
	for rows.Next() {
		var asset, port uuid.UUID
		var name string
		if err := rows.Scan(&asset, &port, &name); err != nil {
			return nil, err
		}
		if out[asset] == nil {
			out[asset] = map[uuid.UUID]string{}
		}
		out[asset][port] = name
	}
	return out, rows.Err()
}
