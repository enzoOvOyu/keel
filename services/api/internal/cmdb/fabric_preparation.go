package cmdb

import (
	"context"
	"github.com/google/uuid"
	"keel/services/api/internal/iam"
)

// Preparation coverage is a read projection, not a new ready state or a fact writer.
type FabricPreparationCoverage struct{ PortCount, ConnectionCount int }

func (s *Service) FabricPreparationCoverage(ctx context.Context, p iam.Principal, revision uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]FabricPreparationCoverage, error) {
	if _, e := s.ReadRevision(ctx, p, revision); e != nil {
		return nil, e
	}
	rows, e := s.IAM.Pool.Query(ctx, `WITH endpoints AS MATERIALIZED(
 SELECT rm.object_id id,p.owner_asset_id owner,true physical FROM cmdb.revision_member rm JOIN cmdb.network_port_period p ON p.period_id=rm.ports_ref AND p.tenant_id=rm.tenant_id WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='ports' AND p.owner_asset_id=ANY($3)
 UNION ALL
 SELECT rm.object_id,p.owner_asset_id,false FROM cmdb.revision_member rm JOIN cmdb.network_interface_period p ON p.period_id=rm.interfaces_ref AND p.tenant_id=rm.tenant_id WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='interfaces' AND p.owner_asset_id=ANY($3)),
 cables AS(SELECT DISTINCT ep.owner,c.ci_id FROM cmdb.revision_member rm JOIN cmdb.connection_period cp ON cp.tenant_id=rm.tenant_id AND cp.period_id=rm.connections_ref JOIN cmdb.physical_connection c ON c.tenant_id=cp.tenant_id AND c.ci_id=cp.connection_id JOIN endpoints ep ON ep.id IN(c.endpoint_a_id,c.endpoint_b_id) WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='connections')
 SELECT id,(SELECT count(DISTINCT id) FROM endpoints WHERE owner=devices.id AND physical),(SELECT count(*) FROM cables WHERE owner=devices.id) FROM unnest($3::uuid[])devices(id)`, p.TenantID, revision, ids)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := map[uuid.UUID]FabricPreparationCoverage{}
	for rows.Next() {
		var id uuid.UUID
		var v FabricPreparationCoverage
		if e = rows.Scan(&id, &v.PortCount, &v.ConnectionCount); e != nil {
			return nil, e
		}
		out[id] = v
	}
	return out, rows.Err()
}
