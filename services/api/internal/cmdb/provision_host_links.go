package cmdb

import (
	"context"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ports"
	k "keel/services/api/internal/kickoffclient"
	h "keel/services/api/internal/platform/httpapi"
)

const provisionHostMembers = `SELECT rm.object_id FROM cmdb.revision_member rm
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='assets'` + provisionTargetScope

// 使用快照内的端接时态和设备成员，保留两端顺序与缺少稳定物理端口的记录。
func (s *Service) ProvisionHostLinks(ctx context.Context, p iam.Principal, revision uuid.UUID, ids []uuid.UUID) (map[uuid.UUID][]h.ProvisionHostLink, error) {
	out := map[uuid.UUID][]h.ProvisionHostLink{}
	if len(ids) == 0 {
		return out, nil
	}
	if _, err := s.ReadRevision(ctx, p, revision); err != nil {
		return nil, err
	}
	rows, err := s.IAM.Pool.Query(ctx, `WITH hosts AS MATERIALIZED (`+provisionHostMembers+` AND rm.object_id=ANY($3)),
 host_mac AS MATERIALIZED (
 SELECT i.owner_asset_id,i.port_id,CASE WHEN count(DISTINCT i.mac_address)=1 THEN min(i.mac_address::text) END mac
 FROM cmdb.revision_member im
 JOIN cmdb.network_interface_period i ON i.tenant_id=im.tenant_id AND i.period_id=im.interfaces_ref
 JOIN hosts h ON h.object_id=i.owner_asset_id
 WHERE im.tenant_id=$1 AND im.revision_id=$2 AND im.section='interfaces' AND i.port_id IS NOT NULL
 GROUP BY i.owner_asset_id,i.port_id
 ),
 wires AS MATERIALIZED (
 SELECT sides.owner,sides.peer,c.ci_id,sides.local_port,sides.peer_port,c.technology,
 l.planning_network_group,l.planning_network_purpose,l.planning_fabric_id,l.planning_plane,l.planning_rail,l.planning_unit,l.planning_compute_pod,l.planning_line_rate_bps,
 l.planning_bond_id,l.planning_bond_owner_id,l.planning_bond_member_count,l.planning_fabric_type,
 l.planning_roce_version,sides.local_gpu_affinity
 FROM cmdb.revision_member m JOIN cmdb.connection_period l ON l.tenant_id=m.tenant_id AND l.period_id=m.connections_ref
 JOIN cmdb.physical_connection c ON c.tenant_id=m.tenant_id AND c.ci_id=l.connection_id
 CROSS JOIN LATERAL(VALUES(l.owner_asset_a_id,l.owner_asset_b_id,c.physical_port_a_id,c.physical_port_b_id,l.planning_endpoint_a_affinity),
 (l.owner_asset_b_id,l.owner_asset_a_id,c.physical_port_b_id,c.physical_port_a_id,NULL::jsonb)) sides(owner,peer,local_port,peer_port,local_gpu_affinity)
 JOIN hosts host ON host.object_id=sides.owner
 WHERE m.tenant_id=$1 AND m.revision_id=$2 AND m.section='connections' AND l.fact_state='planned'
 AND (l.owner_asset_a_id=ANY($3) OR l.owner_asset_b_id=ANY($3))
 ),
 port_names AS MATERIALIZED (
 SELECT DISTINCT ON (rm.object_id) rm.object_id,p.name
 FROM (SELECT local_port AS id FROM wires UNION SELECT peer_port FROM wires) ports
 JOIN cmdb.revision_member rm ON rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='ports' AND rm.object_id=ports.id
 JOIN cmdb.network_port_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.ports_ref
 ORDER BY rm.object_id,(p.fact_state='planned') DESC,p.revision DESC
 ),
 peer_names AS MATERIALIZED (
 SELECT peer.object_id,av.display_name
 FROM (SELECT DISTINCT peer FROM wires) peers
 JOIN cmdb.revision_member peer ON peer.tenant_id=$1 AND peer.revision_id=$2 AND peer.section='assets' AND peer.object_id=peers.peer
 JOIN cmdb.asset_version av ON av.tenant_id=peer.tenant_id AND av.ci_id=peer.assets_ref AND av.revision=peer.version_number
 )
 SELECT w.owner,w.peer,w.ci_id,w.local_port,w.peer_port,w.technology,
 w.planning_network_group,w.planning_network_purpose,w.planning_fabric_id,w.planning_plane,w.planning_rail,w.planning_unit,w.planning_compute_pod,w.planning_line_rate_bps,
 w.planning_bond_id,w.planning_bond_owner_id,w.planning_bond_member_count,w.planning_fabric_type,
 w.planning_roce_version,peer.display_name,nearport.name,farport.name,identity.mac,w.local_gpu_affinity
 FROM wires w
 JOIN peer_names peer ON peer.object_id=w.peer
 LEFT JOIN port_names nearport ON nearport.object_id=w.local_port
 LEFT JOIN port_names farport ON farport.object_id=w.peer_port
 LEFT JOIN host_mac identity ON identity.owner_asset_id=w.owner AND identity.port_id=w.local_port
 ORDER BY w.owner,w.ci_id`, p.TenantID, revision, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var owner uuid.UUID
		var v h.ProvisionHostLink
		if err := rows.Scan(&owner, &v.PeerAssetId, &v.ConnectionId, &v.LocalPortId, &v.PeerPortId, &v.Technology, &v.NetworkGroup, &v.Purpose, &v.FabricId, &v.Plane, &v.Rail, &v.Unit, &v.Pod, &v.LineRateBps, &v.BondId, &v.BondOwnerId, &v.BondMemberCount, &v.FabricType, &v.RoceVersion, &v.PeerName, &v.LocalPortName, &v.PeerPortName, &v.PermanentMac, &v.GpuAffinity); err != nil {
			return nil, err
		}
		out[owner] = append(out[owner], v)
	}
	return out, rows.Err()
}

func (s *Service) ProvisionImplementationScopes(ctx context.Context, p iam.Principal, revision uuid.UUID) (roles []string, networks []k.KickoffHostNetwork, err error) {
	roles = []string{}
	networks = []k.KickoffHostNetwork{}
	if _, err = s.ReadRevision(ctx, p, revision); err != nil {
		return
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT DISTINCT coalesce(`+capturedDeviceRole+`,'') role
 FROM cmdb.revision_member m JOIN cmdb.asset_version v ON v.tenant_id=m.tenant_id AND v.ci_id=m.assets_ref AND v.revision=m.version_number
 WHERE m.tenant_id=$1 AND m.revision_id=$2 AND m.section='assets' AND m.object_id NOT IN (`+fabricSnapshotSpareIDs+`) AND v.asset_type IN ('server','management_server','compute_tray','storage','storage_appliance') ORDER BY 1`, p.TenantID, revision)
	if err != nil {
		return
	}
	for rows.Next() {
		var role string
		if err = rows.Scan(&role); err != nil {
			rows.Close()
			return
		}
		if role != "" {
			roles = append(roles, role)
		}
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return
	}
	rows, err = s.IAM.Pool.Query(ctx, `WITH hosts AS MATERIALIZED (`+provisionHostMembers+`)
 SELECT DISTINCT coalesce(p.planning_network_group,''),coalesce(p.planning_fabric_type,''),coalesce(p.planning_plane,''),coalesce(p.planning_network_purpose,'')
 FROM cmdb.revision_member m JOIN cmdb.connection_period p ON p.tenant_id=m.tenant_id AND p.period_id=m.connections_ref
 JOIN cmdb.physical_connection c ON c.tenant_id=p.tenant_id AND c.ci_id=p.connection_id
 WHERE m.tenant_id=$1 AND m.revision_id=$2 AND m.section='connections' AND p.fact_state='planned' AND c.technology='ethernet'
 AND (p.owner_asset_a_id IN (SELECT object_id FROM hosts) OR p.owner_asset_b_id IN (SELECT object_id FROM hosts))
 ORDER BY 1,2,3,4`, p.TenantID, revision)
	if err != nil {
		return
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var group, family, plane, purpose string
		if err = rows.Scan(&group, &family, &plane, &purpose); err != nil {
			return
		}
		kind := ports.ProvisionNetworkPurpose(family, plane, purpose)
		if kind != "gpu_compute" && kind != "storage" && kind != "inband" {
			continue
		}
		if !seen[kind+"/"+group] {
			seen[kind+"/"+group] = true
			networks = append(networks, k.KickoffHostNetwork{NetworkGroup: group, Purpose: k.KickoffHostNetworkPurpose(kind)})
		}
	}
	err = rows.Err()
	return
}
