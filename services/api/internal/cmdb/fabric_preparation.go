package cmdb

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/google/uuid"
	c "keel/services/api/internal/cmdbclient"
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

type FabricPlanningDevice struct {
	AssetID               uuid.UUID
	DisplayName           string
	AssetType             string
	ModelName             string
	Role                  string
	PlaneName             string
	LifecycleState        string
	KickoffSourceRevision string
}

type FabricPlanningEndpoint struct {
	FabricPlanningDevice
	EndpointID         uuid.UUID
	PortID             uuid.UUID
	PortName           string
	Purpose            string
	Purposes           []string
	ConfiguredSpeedBPS int64
	PortFactState      string
	PlannedTopology    *c.CmdbPlannedPortTopology
}

type FabricPlanningLink struct {
	ID                   uuid.UUID
	A, B                 FabricPlanningEndpoint
	Technology           string
	PlanningFabricID     uuid.UUID
	PlanningFabricType   string
	PlanningPurpose      string
	PlanningRoceVersion  *int
	PlanningPlaneID      uuid.UUID
	PlanningNetworkGroup string
	PlanningPlane        string
	PlanningRail         string
	PlanningUnit         string
	ComputePod           string
	PlanningLineRateBPS  int64
	BondID, BondOwnerID  uuid.UUID
	BondMemberCount      int
}

type FabricPlanningFacts struct {
	BondLinks          []FabricPlanningLink
	Links              []FabricPlanningLink
	Devices            map[uuid.UUID]FabricPlanningDevice
	Purposes           map[uuid.UUID][]string
	ArchitectureModels []string
}

// ReadFabricPlanningFacts reads the fixed release once without per-page totals, display names or evidence blobs.
func (s *Service) ReadFabricPlanningFacts(ctx context.Context, p iam.Principal, project uuid.UUID, deployment *uuid.UUID, revision, release uuid.UUID, ip *uuid.UUID, selected []uuid.UUID, includeArchitecture bool) (FabricPlanningFacts, error) {
	var facts FabricPlanningFacts
	_, allowed, _, err := s.fabricInputMembership(ctx, p, project, deployment, revision, release, ip, selected)
	if err != nil {
		return facts, err
	}
	if _, err = s.scope(importContext(ctx, &p), "cmdb.assets.read"); err != nil {
		return facts, err
	}
	// 接线目标保持所选范围。审查另取同一已固定 Bond 的授权成员，避免把范围外对端当成缺项。
	scopeKey := project.String()
	if deployment != nil {
		scopeKey += "/" + deployment.String()
	}
	passivePeers, err := s.fabricOpticalPeers(ctx, p.TenantID, revision, allowed, selected)
	if err != nil {
		return facts, err
	}
	peers := []byte("[]")
	if len(passivePeers) > 0 {
		peers, err = json.Marshal(passivePeers)
		if err != nil {
			return facts, err
		}
	}

	rows, err := s.IAM.Pool.Query(ctx, `WITH optical_peers AS (
		SELECT * FROM jsonb_to_recordset($7::jsonb) AS p(connection_id uuid,asset_b uuid,port_b uuid,endpoint_b uuid)
	), fixed AS MATERIALIZED (
		SELECT l.tenant_id,l.period_id,l.connection_id,l.fact_state,l.valid_from,l.owner_asset_a_id,
			coalesce(p.asset_b,l.owner_asset_b_id) owner_asset_b_id,p.port_b,p.endpoint_b,
			l.planning_fabric_id,l.planning_fabric_type,l.planning_network_purpose,l.planning_roce_version,l.planning_network_group,
			l.planning_plane,l.planning_rail,l.planning_unit,l.planning_compute_pod,l.planning_line_rate_bps,
			l.planning_bond_id,l.planning_bond_owner_id,l.planning_bond_member_count,
			(l.owner_asset_a_id=ANY($4) OR coalesce(p.asset_b,l.owner_asset_b_id)=ANY($4)) AS selected
		FROM cmdb.revision_member m
		JOIN cmdb.connection_period l ON l.tenant_id=m.tenant_id AND l.period_id=m.connections_ref
		LEFT JOIN optical_peers p ON p.connection_id=l.connection_id AND l.fact_state='planned'
		WHERE m.tenant_id=$1 AND m.revision_id=$2 AND m.section='connections'
		AND l.owner_asset_a_id=ANY($3) AND coalesce(p.asset_b,l.owner_asset_b_id)=ANY($3)
		AND (l.planning_optical_assembly->'passive_path' IS NULL OR p.connection_id IS NOT NULL)
		AND (l.owner_asset_a_id=ANY($4) OR coalesce(p.asset_b,l.owner_asset_b_id)=ANY($4)
		     OR $6::boolean AND l.planning_bond_id IS NOT NULL)
	), selected_bonds AS (
		SELECT DISTINCT planning_bond_id,planning_bond_owner_id
		FROM fixed WHERE selected AND planning_bond_id IS NOT NULL
	)
	SELECT DISTINCT ON (c.ci_id) c.ci_id,c.technology,l.fact_state,
		l.owner_asset_a_id,c.physical_port_a_id,c.endpoint_a_id,l.owner_asset_b_id,
		coalesce(l.port_b,c.physical_port_b_id),coalesce(l.endpoint_b,c.endpoint_b_id),
		coalesce(l.planning_fabric_id,'00000000-0000-0000-0000-000000000000'),
		coalesce(l.planning_fabric_type,''),coalesce(l.planning_network_purpose,''),l.planning_roce_version,
		CASE WHEN l.planning_fabric_type='compute' AND l.planning_plane IS NOT NULL
			THEN md5(jsonb_build_array($5::text,'plane',coalesce(l.planning_network_group,''),l.planning_plane)::text)::uuid
			ELSE '00000000-0000-0000-0000-000000000000'::uuid END,
		coalesce(l.planning_network_group,''),coalesce(l.planning_plane,''),coalesce(l.planning_rail,''),
        coalesce(l.planning_unit,''),coalesce(l.planning_compute_pod,''),coalesce(l.planning_line_rate_bps,0),
		coalesce(l.planning_bond_id,'00000000-0000-0000-0000-000000000000'),coalesce(l.planning_bond_owner_id,'00000000-0000-0000-0000-000000000000'),coalesce(l.planning_bond_member_count,0),l.selected
		FROM fixed l
		JOIN cmdb.physical_connection c ON c.tenant_id=l.tenant_id AND c.ci_id=l.connection_id
		WHERE l.selected OR EXISTS (
			SELECT 1 FROM selected_bonds b WHERE b.planning_bond_id=l.planning_bond_id
			AND b.planning_bond_owner_id=l.planning_bond_owner_id)
		ORDER BY c.ci_id,(l.fact_state='planned') DESC,l.valid_from DESC,l.period_id`, p.TenantID, revision, allowed, selected, scopeKey, includeArchitecture, peers)
	if err != nil {
		return facts, err
	}
	type wire struct {
		id, ownerA, portA, endpointA, ownerB, portB, endpointB uuid.UUID
		fact                                                   FabricPlanningLink
		layer                                                  string
		selected                                               bool
	}
	wires := []wire{}
	participants := map[uuid.UUID]bool{}
	for _, id := range selected {
		participants[id] = true
	}
	for rows.Next() {
		var w wire
		if err = rows.Scan(&w.id, &w.fact.Technology, &w.layer, &w.ownerA, &w.portA, &w.endpointA, &w.ownerB, &w.portB, &w.endpointB,
			&w.fact.PlanningFabricID, &w.fact.PlanningFabricType, &w.fact.PlanningPurpose, &w.fact.PlanningRoceVersion, &w.fact.PlanningPlaneID,
			&w.fact.PlanningNetworkGroup, &w.fact.PlanningPlane, &w.fact.PlanningRail, &w.fact.PlanningUnit, &w.fact.ComputePod, &w.fact.PlanningLineRateBPS, &w.fact.BondID, &w.fact.BondOwnerID, &w.fact.BondMemberCount, &w.selected); err != nil {
			rows.Close()
			return facts, err
		}
		wires = append(wires, w)
		participants[w.ownerA], participants[w.ownerB] = true, true
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return facts, err
	}
	ids := make([]uuid.UUID, 0, len(participants))
	for id := range participants {
		ids = append(ids, id)
	}
	deviceIDs := ids
	if includeArchitecture {
		deviceIDs = allowed
	}
	facts.Devices, err = s.fabricPlanningDevices(ctx, p, revision, deviceIDs)
	if err != nil {
		return facts, err
	}
	if includeArchitecture {
		modelNames := map[string]bool{}
		for _, device := range facts.Devices {
			if device.ModelName != "" {
				modelNames[device.ModelName] = true
			}
		}
		for name := range modelNames {
			facts.ArchitectureModels = append(facts.ArchitectureModels, name)
		}
		slices.Sort(facts.ArchitectureModels)
	}
	endpoints, err := s.fabricPlanningEndpoints(ctx, p, revision, ids)
	if err != nil {
		return facts, err
	}
	facts.Purposes = map[uuid.UUID][]string{}
	for key, endpoint := range endpoints {
		for _, purpose := range endpoint.purposes {
			if !slices.Contains(facts.Purposes[key.owner], purpose) {
				facts.Purposes[key.owner] = append(facts.Purposes[key.owner], purpose)
			}
		}
	}
	for _, purposes := range facts.Purposes {
		slices.Sort(purposes)
	}

	readEndpoint := func(owner, port, endpoint uuid.UUID, layer string) (FabricPlanningEndpoint, bool) {
		device, hasDevice := facts.Devices[owner]
		termination, hasEndpoint := endpoints[planningEndpointKey{owner, endpoint, layer}]
		physical, hasPort := endpoints[planningEndpointKey{owner, port, layer}]
		portLayer := layer
		// 新规划的线缆也可接入同一快照已经观测的端点。
		if layer == "planned" {
			if !hasEndpoint {
				termination, hasEndpoint = endpoints[planningEndpointKey{owner, endpoint, "observed"}]
			}
			if !hasPort {
				portLayer = "observed"
				physical, hasPort = endpoints[planningEndpointKey{owner, port, portLayer}]
			}
		}
		if !hasDevice || !hasEndpoint || !hasPort || (port != endpoint && termination.port != port) {
			return FabricPlanningEndpoint{}, false
		}
		value := FabricPlanningEndpoint{FabricPlanningDevice: device, EndpointID: endpoint, PortID: port, PortName: physical.name, ConfiguredSpeedBPS: physical.speed, PortFactState: portLayer, Purposes: termination.purposes, PlannedTopology: physical.topology}
		if len(value.Purposes) == 1 {
			value.Purpose = value.Purposes[0]
		}
		return value, true
	}
	facts.Links = make([]FabricPlanningLink, 0, len(wires))
	for _, w := range wires {
		a, okA := readEndpoint(w.ownerA, w.portA, w.endpointA, w.layer)
		b, okB := readEndpoint(w.ownerB, w.portB, w.endpointB, w.layer)
		if okA && okB {
			w.fact.ID, w.fact.A, w.fact.B = w.id, a, b
			if w.selected {
				facts.Links = append(facts.Links, w.fact)
			}
			if includeArchitecture && w.fact.BondID != uuid.Nil {
				facts.BondLinks = append(facts.BondLinks, w.fact)
			}
		}
	}
	return facts, nil
}

func (s *Service) fabricPlanningDevices(ctx context.Context, p iam.Principal, revision uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]FabricPlanningDevice, error) {
	rows, err := s.IAM.Pool.Query(ctx, `WITH models AS (
			SELECT DISTINCT ON (bm.object_id) bm.object_id,pm.model_name FROM cmdb.revision_member bm
			JOIN cmdb.model_binding_period b ON b.tenant_id=bm.tenant_id AND b.period_id=bm.bindings_ref
			JOIN cmdb.model_revision mr ON mr.model_revision_id=b.model_revision_id
			JOIN cmdb.product_model pm ON pm.model_id=mr.model_id
			WHERE bm.tenant_id=$1 AND bm.revision_id=$2 AND bm.section='bindings' AND bm.object_id=ANY($3)
			ORDER BY bm.object_id,b.valid_from DESC,b.period_id
		)
		SELECT DISTINCT ON (m.object_id) m.object_id,v.display_name,v.asset_type,coalesce(model.model_name,''),
		coalesce(`+capturedDeviceRole+`,''),
		coalesce(nullif(v.attributes#>>'{reviewed_import,engineering,network_plane}',''),v.attributes#>>'{reviewed_import,engineering,plane}',''),v.lifecycle_state,
		CASE WHEN v.provenance->0->>'source_system'='kickoff' THEN coalesce(v.provenance->0->>'source_revision_id','') ELSE '' END
		FROM cmdb.revision_member m JOIN cmdb.asset_version v ON v.tenant_id=m.tenant_id AND v.ci_id=m.assets_ref AND v.revision=m.version_number
		LEFT JOIN models model ON model.object_id=m.object_id
		WHERE m.tenant_id=$1 AND m.revision_id=$2 AND m.section='assets' AND m.object_id=ANY($3)
		ORDER BY m.object_id,(v.fact_state='planned') DESC,v.revision DESC`, p.TenantID, revision, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	devices := make(map[uuid.UUID]FabricPlanningDevice, len(ids))
	for rows.Next() {
		var device FabricPlanningDevice
		if err = rows.Scan(&device.AssetID, &device.DisplayName, &device.AssetType, &device.ModelName, &device.Role, &device.PlaneName, &device.LifecycleState, &device.KickoffSourceRevision); err != nil {
			return nil, err
		}
		devices[device.AssetID] = device
	}
	return devices, rows.Err()
}

type planningEndpointKey struct {
	owner, endpoint uuid.UUID
	layer           string
}

type planningEndpointFact struct {
	port     uuid.UUID
	name     string
	speed    int64
	topology *c.CmdbPlannedPortTopology
	purposes []string
}

func (s *Service) fabricPlanningEndpoints(ctx context.Context, p iam.Principal, revision uuid.UUID, ids []uuid.UUID) (map[planningEndpointKey]planningEndpointFact, error) {
	rows, err := s.IAM.Pool.Query(ctx, `SELECT DISTINCT ON (owner,endpoint,layer) owner,endpoint,layer,port,speed,purpose,name,planning_topology FROM (
		SELECT i.owner_asset_id AS owner,m.object_id AS endpoint,i.fact_state AS layer,i.port_id AS port,
		0::bigint AS speed,CASE WHEN i.interface_kind='bmc' THEN 'bmc' ELSE i.network_purpose END AS purpose,i.name,i.valid_from,i.period_id,NULL::jsonb AS planning_topology
		FROM cmdb.revision_member m JOIN cmdb.network_interface_period i ON i.tenant_id=m.tenant_id AND i.period_id=m.interfaces_ref
		WHERE m.tenant_id=$1 AND m.revision_id=$2 AND m.section='interfaces' AND i.owner_asset_id=ANY($3)
		UNION ALL
		SELECT p.owner_asset_id,m.object_id,p.fact_state,NULL::uuid,coalesce(p.configured_speed_bps,0),'' AS purpose,p.name,p.valid_from,p.period_id,p.planning_topology
		FROM cmdb.revision_member m JOIN cmdb.network_port_period p ON p.tenant_id=m.tenant_id AND p.period_id=m.ports_ref
		WHERE m.tenant_id=$1 AND m.revision_id=$2 AND m.section='ports' AND p.owner_asset_id=ANY($3)
		) endpoints ORDER BY owner,endpoint,layer,valid_from DESC,period_id`, p.TenantID, revision, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	endpoints := map[planningEndpointKey]planningEndpointFact{}
	for rows.Next() {
		var key planningEndpointKey
		var port *uuid.UUID
		var endpoint planningEndpointFact
		var purpose string
		if err = rows.Scan(&key.owner, &key.endpoint, &key.layer, &port, &endpoint.speed, &purpose, &endpoint.name, &endpoint.topology); err != nil {
			return nil, err
		}
		if port != nil {
			endpoint.port = *port
		}
		if purpose != "" && purpose != "unknown" {
			endpoint.purposes = []string{purpose}
		}
		endpoints[key] = endpoint
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	// 物理端口直接作为端接时，保留同一事实层明确绑定的接口用途。
	for key, endpoint := range endpoints {
		if endpoint.port == uuid.Nil || len(endpoint.purposes) == 0 {
			continue
		}
		physicalKey := planningEndpointKey{key.owner, endpoint.port, key.layer}
		physical, ok := endpoints[physicalKey]
		if ok && !slices.Contains(physical.purposes, endpoint.purposes[0]) {
			physical.purposes = append(physical.purposes, endpoint.purposes[0])
			endpoints[physicalKey] = physical
		}
	}
	for _, endpoint := range endpoints {
		slices.Sort(endpoint.purposes)
	}
	return endpoints, nil
}
