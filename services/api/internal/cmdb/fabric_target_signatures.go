package cmdb

import (
	"context"
	"github.com/google/uuid"
	"keel/services/api/internal/iam"
)

// Only a target's network engineering inputs participate. Labels, unrelated
// racks, timestamps and observation freshness cannot stale another target.
func (s *Service) FabricTargetInputSignatures(ctx context.Context, p iam.Principal, revision uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	if _, e := s.ReadRevision(ctx, p, revision); e != nil {
		return nil, e
	}
	rows, e := s.IAM.Pool.Query(ctx, `WITH members AS MATERIALIZED(SELECT * FROM cmdb.revision_member WHERE tenant_id=$1 AND revision_id=$2),facts AS(
 SELECT a.ci_id asset,jsonb_build_array('asset',a.asset_type,a.attributes->>'device_role',a.attributes#>>'{reviewed_import,engineering,device.role}')::text value FROM members m JOIN cmdb.asset_version a ON a.tenant_id=m.tenant_id AND a.ci_id=m.assets_ref AND a.revision=m.version_number WHERE m.section='assets'AND a.ci_id=ANY($3::uuid[])
 UNION ALL SELECT x.ci_id,jsonb_build_array('identity',x.identifier_type,x.normalized_value)::text FROM members m JOIN cmdb.external_ref x ON x.tenant_id=m.tenant_id AND x.external_ref_id=m.external_refs_ref WHERE m.section='external_refs'AND x.identifier_type IN('serial_number','mac_address')AND x.ci_id=ANY($3)
 UNION ALL SELECT b.asset_id,jsonb_build_array('model',b.model_revision_id)::text FROM members m JOIN cmdb.model_binding_period b ON b.tenant_id=m.tenant_id AND b.period_id=m.bindings_ref WHERE m.section='bindings'AND b.asset_id=ANY($3)
 UNION ALL SELECT p.owner_asset_id,jsonb_build_array('port',p.ci_id,p.component_id,p.name,p.port_kind,p.supported_speed_bps)::text FROM members m JOIN cmdb.network_port_period p ON p.tenant_id=m.tenant_id AND p.period_id=m.ports_ref WHERE m.section='ports'AND p.fact_state='planned'AND p.owner_asset_id=ANY($3)
 UNION ALL SELECT p.owner_asset_id,jsonb_build_array('interface',p.ci_id,p.name,p.port_id,p.network_purpose)::text FROM members m JOIN cmdb.network_interface_period p ON p.tenant_id=m.tenant_id AND p.period_id=m.interfaces_ref WHERE m.section='interfaces'AND p.fact_state='planned'AND p.owner_asset_id=ANY($3)
 UNION ALL SELECT target.asset,jsonb_build_array('connection',c.ci_id,c.endpoint_a_id,c.endpoint_b_id,c.physical_port_a_id,c.physical_port_b_id,c.cable_id,c.technology)::text FROM members m JOIN cmdb.connection_period cp ON cp.tenant_id=m.tenant_id AND cp.period_id=m.connections_ref JOIN cmdb.physical_connection c ON c.tenant_id=cp.tenant_id AND c.ci_id=cp.connection_id CROSS JOIN LATERAL(SELECT cp.owner_asset_a_id asset UNION SELECT cp.owner_asset_b_id)target WHERE m.section='connections'AND cp.fact_state='planned'AND target.asset=ANY($3)
 )SELECT asset,string_agg(value,E'\n'ORDER BY value)FROM(SELECT DISTINCT asset,value FROM facts)f GROUP BY asset`, p.TenantID, revision, ids)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := map[uuid.UUID]string{}
	for rows.Next() {
		var id uuid.UUID
		var value string
		if e = rows.Scan(&id, &value); e != nil {
			return nil, e
		}
		out[id] = value
	}
	return out, rows.Err()
}
