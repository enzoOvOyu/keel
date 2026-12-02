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
	rows, err := s.IAM.Pool.Query(ctx, `SELECT sides.owner,sides.peer,c.ci_id,sides.local_port,sides.peer_port,c.technology,
 l.planning_network_group,l.planning_network_purpose,l.planning_fabric_id,l.planning_plane,l.planning_rail,l.planning_unit,l.planning_compute_pod,l.planning_line_rate_bps,
 l.planning_bond_id,l.planning_bond_owner_id,l.planning_bond_member_count,l.planning_fabric_type,
 l.planning_roce_version,av.display_name,nearport.name,farport.name,identity.mac,sides.local_gpu_affinity
 FROM cmdb.revision_member m JOIN cmdb.connection_period l ON l.tenant_id=m.tenant_id AND l.period_id=m.connections_ref
 JOIN cmdb.physical_connection c ON c.tenant_id=m.tenant_id AND c.ci_id=l.connection_id
 CROSS JOIN LATERAL(VALUES(l.owner_asset_a_id,l.owner_asset_b_id,c.physical_port_a_id,c.physical_port_b_id,l.planning_endpoint_a_affinity),
 (l.owner_asset_b_id,l.owner_asset_a_id,c.physical_port_b_id,c.physical_port_a_id,NULL::jsonb)) sides(owner,peer,local_port,peer_port,local_gpu_affinity)
 JOIN cmdb.revision_member peer ON peer.tenant_id=m.tenant_id AND peer.revision_id=m.revision_id AND peer.section='assets' AND peer.object_id=sides.peer
 JOIN cmdb.asset_version av ON av.tenant_id=peer.tenant_id AND av.ci_id=peer.assets_ref AND av.revision=peer.version_number
 LEFT JOIN LATERAL(SELECT p.name FROM cmdb.revision_member rm JOIN cmdb.network_port_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.ports_ref
 WHERE rm.tenant_id=m.tenant_id AND rm.revision_id=m.revision_id AND rm.section='ports' AND rm.object_id=sides.local_port ORDER BY (p.fact_state='planned') DESC,p.revision DESC LIMIT 1) nearport ON true
 LEFT JOIN LATERAL(SELECT p.name FROM cmdb.revision_member rm JOIN cmdb.network_port_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.ports_ref
 WHERE rm.tenant_id=m.tenant_id AND rm.revision_id=m.revision_id AND rm.section='ports' AND rm.object_id=sides.peer_port ORDER BY (p.fact_state='planned') DESC,p.revision DESC LIMIT 1) farport ON true
 LEFT JOIN LATERAL(SELECT CASE WHEN count(DISTINCT i.mac_address)=1 THEN min(i.mac_address::text) END mac
 FROM cmdb.network_interface_period i JOIN cmdb.revision_member im ON im.tenant_id=i.tenant_id AND im.revision_id=m.revision_id AND im.section='interfaces' AND im.interfaces_ref=i.period_id
 WHERE i.tenant_id=m.tenant_id AND i.owner_asset_id=sides.owner AND i.port_id=sides.local_port) identity ON true
 WHERE m.tenant_id=$1 AND m.revision_id=$2 AND m.section='connections' AND l.fact_state='planned'
 AND sides.owner IN (`+provisionHostMembers+` AND rm.object_id=ANY($3))
 ORDER BY sides.owner,c.ci_id`, p.TenantID, revision, ids)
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
