package cmdb

import (
	"context"
	"slices"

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

type FabricPlanningEndpoint struct {
	AssetID   uuid.UUID
	PortID    uuid.UUID
	AssetType string
	ModelName string
	Role      string
	Purpose   string
}

type FabricPlanningLink struct {
	A, B       FabricPlanningEndpoint
	Technology string
}

// ReadFabricPlanningFacts reads the fixed release once without per-page totals, display names or evidence blobs.
func (s *Service) ReadFabricPlanningFacts(ctx context.Context, p iam.Principal, project uuid.UUID, deployment *uuid.UUID, revision, release uuid.UUID, ip *uuid.UUID, selected []uuid.UUID) ([]FabricPlanningLink, map[uuid.UUID][]string, error) {
	_, allowed, _, err := s.fabricInputMembership(ctx, p, project, deployment, revision, release, ip, selected)
	if err != nil {
		return nil, nil, err
	}
	if _, err = s.scope(importContext(ctx, &p), "cmdb.assets.read"); err != nil {
		return nil, nil, err
	}
	// 固定基数的关系、设备和端点分开窄读。这样不会把同一 Revision 的
	// 数千资产与连接交叉再过滤，也不会为每页重新计算总量。
	rows, err := s.IAM.Pool.Query(ctx, `SELECT DISTINCT ON (c.ci_id) c.technology,
		l.owner_asset_a_id,c.physical_port_a_id,c.endpoint_a_id,l.owner_asset_b_id,c.physical_port_b_id,c.endpoint_b_id
		FROM cmdb.revision_member m
		JOIN cmdb.connection_period l ON l.tenant_id=m.tenant_id AND l.period_id=m.connections_ref
		JOIN cmdb.physical_connection c ON c.tenant_id=m.tenant_id AND c.ci_id=l.connection_id
		WHERE m.tenant_id=$1 AND m.revision_id=$2 AND m.section='connections'
		AND l.owner_asset_a_id=ANY($3) AND l.owner_asset_b_id=ANY($3)
		AND (l.owner_asset_a_id=ANY($4) OR l.owner_asset_b_id=ANY($4))
		ORDER BY c.ci_id,(l.fact_state='planned') DESC,l.valid_from DESC,l.period_id`, p.TenantID, revision, allowed, selected)
	if err != nil {
		return nil, nil, err
	}
	type wire struct {
		link FabricPlanningLink
		a, b uuid.UUID
	}
	wires := []wire{}
	participants := map[uuid.UUID]bool{}
	for _, id := range selected {
		participants[id] = true
	}
	for rows.Next() {
		var w wire
		if err = rows.Scan(&w.link.Technology, &w.link.A.AssetID, &w.link.A.PortID, &w.a, &w.link.B.AssetID, &w.link.B.PortID, &w.b); err != nil {
			rows.Close()
			return nil, nil, err
		}
		wires = append(wires, w)
		participants[w.link.A.AssetID], participants[w.link.B.AssetID] = true, true
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return nil, nil, err
	}
	ids := make([]uuid.UUID, 0, len(participants))
	for id := range participants {
		ids = append(ids, id)
	}
	devices, err := s.fabricPlanningDevices(ctx, p, revision, ids)
	if err != nil {
		return nil, nil, err
	}
	endpoints, uses, purposes, err := s.fabricPlanningEndpoints(ctx, p, revision, ids)
	if err != nil {
		return nil, nil, err
	}
	links := make([]FabricPlanningLink, 0, len(wires))
	for _, w := range wires {
		a, b := w.link.A, w.link.B
		if !endpoints[planningEndpointKey{a.AssetID, w.a}] || !endpoints[planningEndpointKey{b.AssetID, w.b}] {
			continue
		}
		deviceA, okA := devices[a.AssetID]
		deviceB, okB := devices[b.AssetID]
		if !okA || !okB {
			continue
		}
		deviceA.PortID, deviceB.PortID = a.PortID, b.PortID
		deviceA.Purpose, deviceB.Purpose = uses[planningEndpointKey{a.AssetID, w.a}], uses[planningEndpointKey{b.AssetID, w.b}]
		links = append(links, FabricPlanningLink{A: deviceA, B: deviceB, Technology: w.link.Technology})
	}
	return links, purposes, nil
}

func (s *Service) fabricPlanningDevices(ctx context.Context, p iam.Principal, revision uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]FabricPlanningEndpoint, error) {
	rows, err := s.IAM.Pool.Query(ctx, `SELECT DISTINCT ON (m.object_id) m.object_id,v.asset_type,coalesce(model.model_name,''),
		coalesce(nullif(v.attributes->>'device_role',''),v.attributes#>>'{reviewed_import,device_role}','')
		FROM cmdb.revision_member m JOIN cmdb.asset_version v ON v.tenant_id=m.tenant_id AND v.ci_id=m.assets_ref AND v.revision=m.version_number
		LEFT JOIN LATERAL (
			SELECT pm.model_name FROM cmdb.revision_member bm
			JOIN cmdb.model_binding_period b ON b.tenant_id=bm.tenant_id AND b.period_id=bm.bindings_ref
			JOIN cmdb.model_revision mr ON mr.model_revision_id=b.model_revision_id
			JOIN cmdb.product_model pm ON pm.model_id=mr.model_id
			WHERE bm.tenant_id=$1 AND bm.revision_id=$2 AND bm.section='bindings' AND bm.object_id=m.object_id
			ORDER BY b.valid_from DESC,b.period_id LIMIT 1
		) model ON true
		WHERE m.tenant_id=$1 AND m.revision_id=$2 AND m.section='assets' AND m.object_id=ANY($3)
		ORDER BY m.object_id,(v.fact_state='planned') DESC,v.revision DESC`, p.TenantID, revision, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	devices := make(map[uuid.UUID]FabricPlanningEndpoint, len(ids))
	for rows.Next() {
		var device FabricPlanningEndpoint
		if err = rows.Scan(&device.AssetID, &device.AssetType, &device.ModelName, &device.Role); err != nil {
			return nil, err
		}
		devices[device.AssetID] = device
	}
	return devices, rows.Err()
}

type planningEndpointKey struct{ owner, endpoint uuid.UUID }

func (s *Service) fabricPlanningEndpoints(ctx context.Context, p iam.Principal, revision uuid.UUID, ids []uuid.UUID) (map[planningEndpointKey]bool, map[planningEndpointKey]string, map[uuid.UUID][]string, error) {
	rows, err := s.IAM.Pool.Query(ctx, `SELECT i.owner_asset_id,m.object_id,i.port_id,coalesce(i.network_purpose,'')
		FROM cmdb.revision_member m JOIN cmdb.network_interface_period i ON i.tenant_id=m.tenant_id AND i.period_id=m.interfaces_ref
		WHERE m.tenant_id=$1 AND m.revision_id=$2 AND m.section='interfaces' AND i.owner_asset_id=ANY($3)
		UNION ALL
		SELECT p.owner_asset_id,m.object_id,NULL::uuid,''
		FROM cmdb.revision_member m JOIN cmdb.network_port_period p ON p.tenant_id=m.tenant_id AND p.period_id=m.ports_ref
		WHERE m.tenant_id=$1 AND m.revision_id=$2 AND m.section='ports' AND p.owner_asset_id=ANY($3)`, p.TenantID, revision, ids)
	if err != nil {
		return nil, nil, nil, err
	}
	defer rows.Close()
	members := map[planningEndpointKey]bool{}
	uses := map[planningEndpointKey]string{}
	purposes := map[uuid.UUID][]string{}
	setUse := func(key planningEndpointKey, purpose string) {
		if previous, exists := uses[key]; exists && previous != purpose {
			uses[key] = ""
		} else {
			uses[key] = purpose
		}
	}
	for rows.Next() {
		var key planningEndpointKey
		var port *uuid.UUID
		var purpose string
		if err = rows.Scan(&key.owner, &key.endpoint, &port, &purpose); err != nil {
			return nil, nil, nil, err
		}
		members[key] = true
		if purpose == "" || purpose == "unknown" {
			continue
		}
		setUse(key, purpose)
		if port != nil {
			setUse(planningEndpointKey{key.owner, *port}, purpose)
		}
		if !slices.Contains(purposes[key.owner], purpose) {
			purposes[key.owner] = append(purposes[key.owner], purpose)
		}
	}
	for _, values := range purposes {
		slices.Sort(values)
	}
	return members, uses, purposes, rows.Err()
}
