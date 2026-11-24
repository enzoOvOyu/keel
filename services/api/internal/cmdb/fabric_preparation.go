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
	// 先读取快照成员，再以端点 ID 等值关联两端。OR/IN 连接会把每个端点和大量线缆逐一比较。
	rows, e := s.IAM.Pool.Query(ctx, `WITH endpoints AS MATERIALIZED(
 SELECT rm.object_id id,p.owner_asset_id owner,true physical FROM cmdb.revision_member rm JOIN cmdb.network_port_period p ON p.period_id=rm.ports_ref AND p.tenant_id=rm.tenant_id WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='ports' AND p.owner_asset_id=ANY($3)
 UNION ALL
 SELECT rm.object_id,p.owner_asset_id,false FROM cmdb.revision_member rm JOIN cmdb.network_interface_period p ON p.period_id=rm.interfaces_ref AND p.tenant_id=rm.tenant_id WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='interfaces' AND p.owner_asset_id=ANY($3)),
 connections AS MATERIALIZED(
  SELECT c.ci_id,c.endpoint_a_id,c.endpoint_b_id FROM cmdb.revision_member rm
  JOIN cmdb.connection_period cp ON cp.tenant_id=rm.tenant_id AND cp.period_id=rm.connections_ref
  JOIN cmdb.physical_connection c ON c.tenant_id=cp.tenant_id AND c.ci_id=cp.connection_id
  WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='connections'),
 port_counts AS(SELECT owner,count(DISTINCT id) AS n FROM endpoints WHERE physical GROUP BY owner),
 connection_counts AS(
  SELECT ep.owner,count(DISTINCT wire.ci_id) AS n FROM endpoints ep
  JOIN (SELECT ci_id,endpoint_a_id AS endpoint_id FROM connections
        UNION ALL SELECT ci_id,endpoint_b_id FROM connections) wire ON wire.endpoint_id=ep.id GROUP BY ep.owner)
 SELECT devices.id,coalesce(p.n,0),coalesce(c.n,0) FROM unnest($3::uuid[]) devices(id)
 LEFT JOIN port_counts p ON p.owner=devices.id LEFT JOIN connection_counts c ON c.owner=devices.id`, p.TenantID, revision, ids)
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
