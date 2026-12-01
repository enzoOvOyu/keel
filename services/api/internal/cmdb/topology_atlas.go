package cmdb

import (
	"encoding/json"
	"net/http"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	api "keel/services/api/internal/platform/httpapi"
)

type atlasScope struct{ plane, pod, rail, unit string }

func requestAtlasScope(r *http.Request) atlasScope {
	q := r.URL.Query()
	return atlasScope{plane: q.Get("atlas_plane"), pod: q.Get("atlas_pod"), rail: q.Get("atlas_rail"), unit: q.Get("atlas_unit")}
}

// Fabric identities and planning Pod/SU assignments come from the pinned members.
// A unique explicit connection declaration may fill an endpoint's missing assignment.
func atlasSQL(t topologyRead, scope atlasScope) string {
	legacyScope := "true"
	if t.NetworkScope != "" {
		legacyScope = topologyNetworkScopeFilter(topologyLiteral(t.NetworkScope))
	}
	return overviewAssetsCTE + overviewLinksCTE + `, atlas_asset_facts AS MATERIALIZED (
 SELECT a.*,p.rack_id,ra.display_name rack_label,
 nullif(v.attributes#>>'{reviewed_import,engineering,network.group}','') declared_group,
 nullif(v.attributes#>>'{reviewed_import,engineering,network.compute_pod}','') declared_pod,
 nullif(v.attributes#>>'{reviewed_import,engineering,network.compute_unit}','') declared_unit,
 CASE WHEN regexp_replace(lower(a.source_role),'[^a-z0-9]+','_','g') ~ '(^|_)(super_spine|superspine|core)($|_)' THEN 'core'
      WHEN regexp_replace(lower(a.source_role),'[^a-z0-9]+','_','g') ~ '(^|_)spine($|_)' THEN 'spine'
      WHEN regexp_replace(lower(a.source_role),'[^a-z0-9]+','_','g') ~ '(^|_)(leaf|tor|access|border|gateway|aggregation|router)($|_)' THEN 'edge'
      WHEN a.asset_type IN('server','compute_tray','management_server','storage','rack_scale_system','power_shelf') THEN 'endpoints'
      WHEN a.asset_type IN('switch','switch_tray') THEN 'switches' ELSE 'other' END tier
 FROM assets a JOIN cmdb.asset_version v ON v.tenant_id=a.tenant_id AND v.ci_id=a.ci_id AND v.revision=a.asset_revision
 LEFT JOIN asset_locations p ON p.asset_id=a.ci_id LEFT JOIN assets ra ON ra.ci_id=p.rack_id
 WHERE $5::text IS NOT NULL AND a.asset_type<>'rack'
 ), atlas_wire_facts AS MATERIALIZED (
 SELECT l.*,
 CASE WHEN upper(l.planning_plane) IN ('A','B') THEN upper(l.planning_plane)
      WHEN l.network_scope='reviewed:nvl72:compute_pa' THEN 'A'
      WHEN l.network_scope='reviewed:nvl72:compute_pb' THEN 'B'
      ELSE l.planning_plane END plane_side,
 regexp_replace(lower(coalesce(nullif(l.planning_network_purpose,''),
 CASE WHEN l.network_scope LIKE 'purpose:%' THEN substring(l.network_scope FROM 9)
      WHEN l.network_scope='role:oob' THEN 'oob'
      WHEN l.network_scope LIKE 'reviewed:nvl72:%' THEN split_part(l.network_scope,':',3) END,
 l.planning_plane,roles.purpose,'')),'[^a-z0-9]+','_','g') purpose,
 regexp_replace(lower(coalesce(l.planning_fabric_type,'')),'[^a-z0-9]+','_','g') fabric_kind
 FROM raw_links l LEFT JOIN LATERAL (
 SELECT min(kind) AS purpose FROM (
   SELECT CASE regexp_replace(lower(role),'[^a-z0-9]+','_','g')
     WHEN 'compute_leaf' THEN 'compute' WHEN 'compute_spine' THEN 'compute'
     WHEN 'gpu_leaf' THEN 'compute' WHEN 'gpu_spine' THEN 'compute'
     WHEN 'cpu_switch' THEN 'cpu' WHEN 'cpu_leaf' THEN 'cpu' WHEN 'cpu_spine' THEN 'cpu'
     WHEN 'storage_switch' THEN 'storage' WHEN 'storage_leaf' THEN 'storage' WHEN 'storage_spine' THEN 'storage'
     WHEN 'management_switch' THEN 'inband' WHEN 'management_leaf' THEN 'inband' WHEN 'management_spine' THEN 'inband'
     WHEN 'oob_switch' THEN 'oob' WHEN 'oob_leaf' THEN 'oob' WHEN 'oob_spine' THEN 'oob' END AS kind
   FROM (VALUES (l.a_source_role),(l.b_source_role)) r(role)
 ) kinds HAVING count(DISTINCT kind)=1
 ) roles ON l.planning_fabric_type IS NULL AND l.planning_network_purpose IS NULL AND l.planning_plane IS NULL
 WHERE ` + legacyScope + `
 ), atlas_classified_wires AS (
 SELECT f.*,
 CASE WHEN purpose IN ('storage_inband','inband_storage','storage_management') THEN 'storage_shared'
      WHEN fabric_kind IN ('compute','gpu_compute') THEN 'compute'
      WHEN fabric_kind IN ('cpu','cpu_compute','cpu_fabric') OR purpose IN ('cpu','cpu_compute','cpu_fabric') THEN 'cpu'
      WHEN fabric_kind IN ('storage','dedicated_storage') OR purpose IN ('storage','dedicated_storage','storage_fabric') THEN 'storage'
      WHEN fabric_kind IN ('oob','out_of_band') OR purpose IN ('oob','bmc','out_of_band','out_of_band_management','power_management') THEN 'oob'
      WHEN fabric_kind IN ('management','inband','in_band','host_management') OR purpose IN ('management','inband','in_band','in_band_management','inband_management','host_management') THEN 'inband'
      WHEN plane_side IN ('A','B','compute') OR purpose IN ('compute','gpu_compute','compute_pa','compute_pb') THEN 'compute'
      WHEN technology IN ('infiniband','nvlink') THEN technology
      ELSE 'unclassified' END net_kind
 FROM atlas_wire_facts f
 ), atlas_wires AS MATERIALIZED (
 SELECT w.*,
 CASE WHEN planning_fabric_id IS NOT NULL THEN jsonb_build_array('fabric',planning_fabric_id,technology,coalesce(plane_side,''))::text
      WHEN planning_plane IS NOT NULL THEN jsonb_build_array('plane',technology,coalesce(planning_network_group,''),plane_side)::text
      WHEN network_scope LIKE 'multi-purpose:%' THEN 'multi_purpose'
      WHEN net_kind NOT IN ('unclassified','infiniband','nvlink') AND coalesce(network_scope,'') NOT LIKE 'reviewed:%' THEN 'purpose:'||net_kind
      ELSE coalesce(network_scope,'unclassified') END atlas_plane,
 CASE WHEN planning_fabric_id IS NOT NULL THEN jsonb_build_array('fabric',planning_fabric_id,technology)::text
      WHEN nullif(planning_network_group,'') IS NOT NULL THEN jsonb_build_array('plane',technology,planning_network_group)::text END fabric_key,
 CASE WHEN plane_side IS NOT NULL THEN concat_ws(' · ',nullif(planning_network_group,''),plane_side)
      ELSE coalesce(network_scope,'unclassified') END plane_label
 FROM atlas_classified_wires w
 ), atlas_compute_ports AS (
 SELECT w.fabric_key, w.plane_side, e.ci_id, e.port_id
 FROM atlas_wires w CROSS JOIN LATERAL (
   VALUES (w.owner_asset_a_id,w.physical_port_a_id),(w.owner_asset_b_id,w.physical_port_b_id)
 ) e(ci_id,port_id)
 JOIN atlas_asset_facts a ON a.ci_id=e.ci_id AND a.tier='endpoints'
 WHERE w.net_kind='compute' AND w.plane_side IN ('A','B') AND w.fabric_key IS NOT NULL AND w.integrity='complete'
 ), atlas_dual_access AS (
 SELECT fabric_key,ci_id FROM atlas_compute_ports GROUP BY fabric_key,ci_id
 HAVING count(DISTINCT plane_side)=2 AND count(DISTINCT (plane_side,port_id))=count(DISTINCT port_id)
 ), atlas_endpoints AS (
 SELECT l.atlas_plane,l.fabric_key,l.plane_side,l.planning_network_group network_group,l.owner_asset_a_id device_id,l.planning_compute_pod pod,l.planning_unit unit FROM atlas_wires l
 UNION ALL SELECT l.atlas_plane,l.fabric_key,l.plane_side,l.planning_network_group,l.owner_asset_b_id,l.planning_compute_pod,l.planning_unit FROM atlas_wires l
 ), atlas_endpoint_declarations AS MATERIALIZED (
 SELECT atlas_plane,device_id,min(network_group) network_group,min(fabric_key) fabric_key,min(plane_side) plane_side,
 CASE WHEN count(DISTINCT pod)=1 THEN min(pod) END pod,
 CASE WHEN count(DISTINCT unit)=1 THEN min(unit) END unit
 FROM atlas_endpoints GROUP BY atlas_plane,device_id
 ), atlas_registered_interfaces AS MATERIALIZED (
 SELECT DISTINCT i.owner_asset_id device_id,'purpose:'||i.network_purpose atlas_plane
 FROM interfaces i JOIN atlas_asset_facts a ON a.ci_id=i.owner_asset_id
 WHERE i.network_purpose<>'' AND ($4='00000000-0000-0000-0000-000000000000'::uuid OR $4 IN(a.ci_id,a.rack_id))
 AND NOT EXISTS(SELECT 1 FROM atlas_endpoint_declarations d WHERE d.device_id=i.owner_asset_id)
 ), atlas_member_base AS MATERIALIZED (
 SELECT e.atlas_plane,a.*,
  coalesce(CASE WHEN a.declared_group IS NOT DISTINCT FROM nullif(e.network_group,'') THEN a.declared_pod END,
    CASE WHEN a.tier NOT IN('core','spine') THEN e.pod END) pod,
  coalesce(CASE WHEN a.declared_group IS NOT DISTINCT FROM nullif(e.network_group,'') THEN a.declared_unit END,
    CASE WHEN a.tier NOT IN('core','spine') THEN e.unit END) unit,
  CASE WHEN d.ci_id IS NOT NULL AND e.plane_side IN ('A','B') THEN e.fabric_key END shared_fabric
 FROM atlas_endpoint_declarations e JOIN atlas_asset_facts a ON a.ci_id=e.device_id
 LEFT JOIN atlas_dual_access d ON d.fabric_key=e.fabric_key AND d.ci_id=e.device_id
 UNION ALL
 SELECT e.atlas_plane,a.*,NULL,NULL,NULL FROM atlas_registered_interfaces e JOIN atlas_asset_facts a ON a.ci_id=e.device_id
 ), atlas_members AS MATERIALIZED (
 SELECT b.*,(jsonb_build_array(atlas_plane,tier,coalesce(pod,''),CASE WHEN pod IS NOT NULL OR ` + topologyLiteral(scope.plane) + `<>'' THEN coalesce(unit,'') ELSE '' END,
  asset_type,source_role,CASE WHEN ` + topologyLiteral(scope.plane) + `<>'' AND (pod IS NULL OR ` + topologyLiteral(scope.pod) + `<>'') AND tier='endpoints' AND unit IS NULL THEN rack_id END)
  ||CASE WHEN shared_fabric IS NOT NULL THEN jsonb_build_array('dual_access') ELSE '[]'::jsonb END)::text group_id
 FROM atlas_member_base b
 ), atlas_focus_wires AS MATERIALIZED (
 SELECT w.*,least(a.group_id,b.group_id) source_group_id,greatest(a.group_id,b.group_id) target_group_id
 FROM atlas_wires w JOIN atlas_members a ON a.atlas_plane=w.atlas_plane AND a.ci_id=w.owner_asset_a_id
 JOIN atlas_members b ON b.atlas_plane=w.atlas_plane AND b.ci_id=w.owner_asset_b_id
 WHERE (` + topologyLiteral(scope.plane) + `='' OR w.atlas_plane=` + topologyLiteral(scope.plane) + `)
 AND (` + topologyLiteral(scope.rail) + `='' OR w.planning_rail=` + topologyLiteral(scope.rail) + `)
 AND (` + topologyLiteral(scope.pod) + `='' OR ` + topologyLiteral(scope.pod) + ` IN(a.pod,b.pod))
 AND (` + topologyLiteral(scope.unit) + `='' OR ` + topologyLiteral(scope.unit) + ` IN(a.unit,b.unit))
 ), atlas_focus_devices AS (
 SELECT atlas_plane,owner_asset_a_id device_id FROM atlas_focus_wires
 UNION SELECT atlas_plane,owner_asset_b_id FROM atlas_focus_wires
 UNION SELECT atlas_plane,device_id FROM atlas_registered_interfaces
 WHERE ` + topologyLiteral(scope.pod) + `='' AND ` + topologyLiteral(scope.unit) + `='' AND ` + topologyLiteral(scope.rail) + `='' AND (` + topologyLiteral(scope.plane) + `='' OR atlas_plane=` + topologyLiteral(scope.plane) + `)
 ), atlas_focus_members AS MATERIALIZED (
 SELECT m.* FROM atlas_members m JOIN atlas_focus_devices d ON d.atlas_plane=m.atlas_plane AND d.device_id=m.ci_id
 )`
}

func atlasSummarySQL(scope atlasScope) string {
	return `, atlas_plane_devices AS (
 SELECT atlas_plane,count(*) device_count FROM atlas_members GROUP BY atlas_plane
 ), atlas_plane_facts AS (
 SELECT atlas_plane,
 CASE WHEN count(planning_fabric_id)>0 AND count(DISTINCT planning_network_group)=1
      THEN min(planning_network_group)
      WHEN count(planning_fabric_id)>0 THEN '' ELSE min(plane_label) END label,
 min(planning_fabric_id::text)::uuid fabric_id,min(planning_fabric_type) fabric_type,
 min(plane_side) plane,min(technology) technology,
 CASE WHEN bool_or(net_kind='storage_shared') AND bool_and(net_kind IN ('storage_shared','inband')) THEN 'storage_shared'
      WHEN count(DISTINCT net_kind)=1 THEN min(net_kind) ELSE 'unclassified' END net_kind,
 count(*) FILTER(WHERE planning_roce_version=2) planned_rocev2_links,count(*) connection_count,count(*) FILTER(WHERE integrity='complete') complete_count FROM atlas_wires GROUP BY atlas_plane
 ), atlas_pods AS (
 SELECT atlas_plane,pod key,count(*) n FROM atlas_members WHERE pod IS NOT NULL GROUP BY 1,2
 ), atlas_units AS (
 SELECT atlas_plane,unit key,count(*) n FROM atlas_members WHERE unit IS NOT NULL
 AND (` + topologyLiteral(scope.pod) + `='' OR pod=` + topologyLiteral(scope.pod) + `) GROUP BY 1,2
 ), atlas_rails AS (
 SELECT atlas_plane,planning_rail key,count(*) n FROM atlas_wires WHERE planning_rail IS NOT NULL GROUP BY 1,2
 ), atlas_planes AS (
 SELECT d.atlas_plane key,f.planned_rocev2_links,coalesce(f.label,d.atlas_plane) label,f.fabric_id,f.fabric_type,f.plane,f.technology,
 coalesce(f.net_kind,CASE split_part(d.atlas_plane,':',2)
 WHEN 'storage' THEN 'storage' WHEN 'storage_inband' THEN 'storage_shared' WHEN 'oob' THEN 'oob' WHEN 'bmc' THEN 'oob'
 WHEN 'compute' THEN 'compute' WHEN 'cpu_compute' THEN 'cpu' WHEN 'management' THEN 'inband' WHEN 'inband' THEN 'inband' ELSE 'other' END) network_kind,
 coalesce(f.connection_count,0) connection_count,coalesce(f.complete_count,0) complete_count,d.device_count,
 coalesce((SELECT jsonb_agg(jsonb_build_object('key',p.key,'count',p.n) ORDER BY p.key) FROM atlas_pods p WHERE p.atlas_plane=d.atlas_plane),'[]') pods,
 coalesce((SELECT jsonb_agg(jsonb_build_object('key',p.key,'count',p.n) ORDER BY p.key) FROM atlas_rails p WHERE p.atlas_plane=d.atlas_plane),'[]') rails,
 coalesce((SELECT jsonb_agg(jsonb_build_object('key',u.key,'count',u.n) ORDER BY u.key) FROM atlas_units u WHERE u.atlas_plane=d.atlas_plane),'[]') units
 FROM atlas_plane_devices d LEFT JOIN atlas_plane_facts f USING(atlas_plane)
 UNION ALL
 SELECT 'hardware:nvlink','NVLink / NVSwitch',NULL,NULL,NULL,'nvlink','nvlink',0,0,0,'[]','[]','[]'
 WHERE EXISTS(SELECT 1 FROM members m JOIN cmdb.hardware_relation_period h ON h.tenant_id=m.tenant_id AND h.period_id=m.hardware_relations_ref
 WHERE m.section='hardware_relations' AND h.technology='nvlink' AND h.fact_state=$3)
 )`
}

const atlasGroupsSQL = `, atlas_groups AS MATERIALIZED (
 SELECT group_id,atlas_plane,min(tier) tier,min(pod) pod,
 CASE WHEN count(DISTINCT unit)=1 THEN min(unit) END unit,min(asset_type) asset_type,nullif(min(source_role),'') role,
 CASE WHEN count(DISTINCT rack_id)=1 AND count(rack_id)=count(*) THEN min(rack_id::text)::uuid END rack_id,
 CASE WHEN count(DISTINCT rack_id)=1 AND count(rack_id)=count(*) THEN min(rack_label) END rack_label,
 CASE WHEN count(*)=1 THEN min(ci_id::text)::uuid END singleton_id,
 CASE WHEN count(*)=1 THEN min(display_name) END singleton_name,
 count(*) asset_count,count(DISTINCT rack_id) rack_count,
 CASE WHEN min(shared_fabric) IS NOT NULL THEN md5(min(shared_fabric)||':'||string_agg(ci_id::text,',' ORDER BY ci_id)) END shared_endpoint_key
 FROM atlas_focus_members GROUP BY group_id,atlas_plane
 ), atlas_group_index AS (
 SELECT *,lpad(row_number() OVER(PARTITION BY atlas_plane ORDER BY tier='other',tier='switches',tier='endpoints',pod,unit,group_id)::text,12,'0')||atlas_plane||group_id sort_key FROM atlas_groups
 ), atlas_edges AS (
 SELECT atlas_plane,source_group_id,target_group_id,technology,media,
 count(*) connection_count,count(DISTINCT cable_id) cable_count,
 jsonb_build_array(atlas_plane,source_group_id,target_group_id,technology,media)::text id
 FROM atlas_focus_wires WHERE integrity='complete'
 GROUP BY 1,2,3,4,5
 ), atlas_edge_index AS (
 SELECT *,lpad(row_number() OVER(PARTITION BY atlas_plane ORDER BY source_group_id=target_group_id, connection_count DESC,id)::text,12,'0')||id sort_key FROM atlas_edges
 ), group_page AS MATERIALIZED (
 SELECT * FROM atlas_group_index WHERE sort_key>$6 ORDER BY sort_key LIMIT $7
 ), edge_page AS MATERIALIZED (
 SELECT * FROM atlas_edge_index WHERE sort_key>$8 ORDER BY sort_key LIMIT $9
 ), rendered_groups AS (
 SELECT group_id FROM group_page ORDER BY sort_key LIMIT ($7::int-1)
 ), rendered_edges AS (
 SELECT source_group_id,target_group_id FROM edge_page ORDER BY sort_key LIMIT ($9::int-1)
 ), shown AS MATERIALIZED (
 SELECT a.* FROM atlas_group_index a WHERE group_id IN(SELECT group_id FROM rendered_groups
 UNION SELECT source_group_id FROM rendered_edges UNION SELECT target_group_id FROM rendered_edges)
 )
 SELECT
 (SELECT count(DISTINCT ci_id) FROM atlas_focus_members),
 (SELECT count(DISTINCT m.ci_id) FROM atlas_focus_members m JOIN shown g USING(group_id)),
 (SELECT count(*) FROM atlas_focus_wires),
 (SELECT count(*) FROM atlas_focus_wires WHERE integrity='complete'),
 coalesce((SELECT jsonb_agg(jsonb_strip_nulls(to_jsonb(p)) ORDER BY CASE network_kind WHEN 'compute' THEN 0 WHEN 'infiniband' THEN 1 WHEN 'storage' THEN 2 WHEN 'storage_shared' THEN 3 WHEN 'inband' THEN 4 WHEN 'oob' THEN 5 WHEN 'nvlink' THEN 6 ELSE 7 END,label,key) FROM atlas_planes p),'[]'),
 coalesce((SELECT jsonb_agg(jsonb_build_object('group_id',group_id,'atlas_plane',atlas_plane,'atlas_tier',tier,
 'compute_pod',pod,'compute_unit',unit,'atlas_shared_endpoint_key',shared_endpoint_key,'label',coalesce(singleton_name,CASE WHEN tier='endpoints' THEN rack_label END,nullif(role,''),asset_type),'role',role,'asset_type',asset_type,'asset_count',asset_count,'rack_count',rack_count,
 'kind',CASE WHEN tier='endpoints' THEN 'host_group' ELSE 'role_group' END,'ci_id',singleton_id,
 'parent_ci_id',rack_id,'parent_group_id',NULL,'location_state',CASE WHEN rack_id IS NOT NULL THEN 'rack_only' ELSE 'unknown' END,
 'expandable',true) ORDER BY sort_key) FROM shown),'[]'),
 coalesce((SELECT jsonb_agg(jsonb_build_object('bundle_id',sort_key,'source_group_id',source_group_id,'target_group_id',target_group_id,'internal',source_group_id=target_group_id,
 'network_scope',atlas_plane,'fact_state',$3,'media_type',media,'technology',technology,'connection_count',connection_count,
 'cable_count',cable_count,'member_query_ref',id) ORDER BY sort_key) FROM edge_page),'[]'),
 coalesce((SELECT jsonb_agg(jsonb_build_array(group_id,sort_key) ORDER BY sort_key) FROM group_page),'[]')`

func (s *Service) topologyNetworkAtlas(w http.ResponseWriter, r *http.Request, t topologyRead, directory bool) error {
	scope := requestAtlasScope(r)
	base := atlasSQL(t, scope)
	if directory {
		return s.topologyAtlasDirectory(w, r, t, base)
	}
	edgeLimit, err := topologyLimit(r, "bundle_limit", 36, 48)
	if err != nil {
		return err
	}
	edgeCursor, binding, err := topologyWindow(r, t, "bundle_cursor", edgeLimit)
	if err != nil {
		return err
	}
	limit := min(56, t.Limit)
	args := append(append([]any{}, t.Args...), t.Cursor.Key, limit+1, edgeCursor.Key, edgeLimit+1)
	var nodes, assetsVisible, total, complete int
	var planeJSON, groupJSON, bundleJSON, pageJSON []byte
	if err := s.readTopologyProjection(r.Context(), base+atlasSummarySQL(scope)+atlasGroupsSQL, args, &nodes, &assetsVisible, &total, &complete, &planeJSON, &groupJSON, &bundleJSON, &pageJSON); err != nil {
		return err
	}
	planes := []api.TopologyAtlasPlane{}
	groups := []api.TopologyGroup{}
	bundles := []api.TopologyBundle{}
	page := [][2]string{}
	for _, v := range []struct {
		data []byte
		out  any
	}{{planeJSON, &planes}, {groupJSON, &groups}, {bundleJSON, &bundles}, {pageJSON, &page}} {
		if err := json.Unmarshal(v.data, v.out); err != nil {
			return err
		}
	}
	// All planes are returned even when a specific plane or Pod is expanded.
	for i := range planes {
		p := &planes[i]
		if p.FabricId == nil && p.Plane == nil && p.Key != "hardware:nvlink" {
			p.Label = topologyNetworkDescriptor(p.Key, nil).Label
		}
	}
	hasGroups, hasBundles := len(page) > limit, len(bundles) > edgeLimit
	var nextGroups, nextEdges *string
	if hasGroups {
		nextGroups = nextCatalogCursor(t.Binding, page[limit-1][1], uuid.Nil)
		page = page[:limit]
	}
	if hasBundles {
		nextEdges = nextCatalogCursor(binding, bundles[edgeLimit-1].BundleId, uuid.Nil)
		bundles = bundles[:edgeLimit]
	}
	pageIDs, endpoints := map[string]bool{}, map[string]bool{}
	for _, v := range page {
		pageIDs[v[0]] = true
	}
	visible := 0
	for i := range bundles {
		b := &bundles[i]
		endpoints[b.SourceGroupId], endpoints[b.TargetGroupId] = true, true
		visible += b.ConnectionCount
		plane := derefString(b.NetworkScope)
		b.MemberQueryRef = topologyEncodeMember(topologyMemberRef{
			Binding: topologyMemberBinding(r, t), View: "network_atlas", Network: plane,
			Row: b.SourceGroupId, Column: b.TargetGroupId, Media: b.MediaType, Technology: derefString(b.Technology),
			Group: scope.plane, AtlasPod: scope.pod, AtlasRail: scope.rail, AtlasUnit: scope.unit,
		})
		b.BundleId = revisionHash([]any{t.Context.CmdbRevision.SnapshotHash, b.MemberQueryRef})
	}
	primary, boundary := []api.TopologyGroup{}, []api.TopologyGroup{}
	for _, g := range groups {
		if pageIDs[g.GroupId] {
			primary = append(primary, g)
		} else if endpoints[g.GroupId] {
			boundary = append(boundary, g)
		}
	}
	view := api.TopologySubgraphView("fabric")
	layer := api.TopologySubgraphLayer("physical")
	status := api.TopologySubgraphSupportState("available")
	var incompleteRef *string
	if total > complete {
		ref := topologyEncodeMember(topologyMemberRef{Binding: topologyMemberBinding(r, t), View: "network_atlas", Excluded: true, Group: scope.plane, AtlasPod: scope.pod, AtlasRail: scope.rail, AtlasUnit: scope.unit})
		incompleteRef = &ref
	}
	iam.JSON(w, 200, api.TopologySubgraph{
		Context: t.Context, View: &view, Layer: &layer, SupportState: &status, Nodes: []api.TopologyNode{},
		NetworkPlanes: &planes, AtlasIncompleteRef: incompleteRef, Groups: &primary, BoundaryGroups: &boundary, Bundles: &bundles,
		Coverage:           topologyCoverage(nodes, nodes, assetsVisible, "asset", hasGroups),
		ConnectionCoverage: ptrCoverage(topologyCoverage(total, complete, visible, "connection", hasBundles)),
		HasMore:            hasGroups, NextCursor: nextGroups, BundleHasMore: &hasBundles, BundleNextCursor: nextEdges,
	})
	return nil
}

func topologyAtlasMembers(r *http.Request, t topologyRead, ref topologyMemberRef, port, asset, candidate uuid.UUID) (string, []any, error) {
	filter, err := topologyIntegrityFilter(r.URL.Query().Get("status"))
	if err != nil {
		return "", nil, err
	}
	cable, err := queryUUID(r, "cable_id")
	if err != nil {
		return "", nil, err
	}
	if cable != uuid.Nil {
		filter += " AND cable_id=" + topologyLiteral(cable.String()) + "::uuid"
	}
	args := append(append([]any{}, t.Args...), t.Cursor.ID, t.Limit+1, port, asset, candidate)
	condition := "integrity='incomplete'"
	if !ref.Excluded {
		args = append(args, ref.Row, ref.Column, ref.Media, ref.Network, ref.Technology)
		condition = "integrity='complete' AND source_group_id=$11 AND target_group_id=$12 AND media=$13 AND atlas_plane=$14 AND technology=$15"
	}
	return atlasSQL(t, atlasScope{plane: ref.Group, pod: ref.AtlasPod, rail: ref.AtlasRail, unit: ref.AtlasUnit}) + `, eligible AS MATERIALIZED (
 SELECT * FROM atlas_focus_wires WHERE ` + condition + `
 AND ($8='00000000-0000-0000-0000-000000000000'::uuid OR $8 IN(physical_port_a_id,physical_port_b_id,endpoint_a_id,endpoint_b_id))
 AND ($9='00000000-0000-0000-0000-000000000000'::uuid OR $9 IN(owner_asset_a_id,owner_asset_b_id))
 AND ($10='00000000-0000-0000-0000-000000000000'::uuid OR connection_id=$10)` + filter + ")", args, nil
}

// Restrict the connection scan to the selected asset before resolving a plane,
// unless a Pod or SU needs the complete captured endpoint declarations.
func atlasNeighborBase(r *http.Request, t topologyRead, asset uuid.UUID) (string, []any) {
	scope := requestAtlasScope(r)
	args := append([]any{}, t.Args...)
	if args[3] == uuid.Nil && scope.pod == "" && scope.unit == "" {
		args[3] = asset
	}
	return atlasSQL(t, scope), args
}

func topologyAtlasNeighbors(r *http.Request, t topologyRead, port, asset, candidate uuid.UUID) (string, []any, error) {
	if asset == uuid.Nil {
		return "", nil, iam.Invalid
	}
	base, args := atlasNeighborBase(r, t, asset)
	peer, err := queryUUID(r, "peer_asset_id")
	if err != nil {
		return "", nil, err
	}
	args = append(args, t.Cursor.ID, t.Limit+1, port, asset, candidate, peer)
	integrity, err := topologyIntegrityFilter(r.URL.Query().Get("status"))
	if err != nil {
		return "", nil, err
	}
	cable, err := queryUUID(r, "cable_id")
	if err != nil {
		return "", nil, err
	}
	if cable != uuid.Nil {
		integrity += " AND cable_id=" + topologyLiteral(cable.String()) + "::uuid"
	}
	return base + `, eligible AS MATERIALIZED (
 SELECT * FROM atlas_focus_wires WHERE $9 IN(owner_asset_a_id,owner_asset_b_id)
 AND ($8='00000000-0000-0000-0000-000000000000'::uuid OR $8 IN(physical_port_a_id,physical_port_b_id,endpoint_a_id,endpoint_b_id))
 AND ($10='00000000-0000-0000-0000-000000000000'::uuid OR connection_id=$10)` + ` AND ($11='00000000-0000-0000-0000-000000000000'::uuid OR $11=(CASE WHEN owner_asset_a_id=$9 THEN owner_asset_b_id ELSE owner_asset_a_id END))` + integrity + ")", args, nil
}

func (s *Service) topologyAtlasPeers(w http.ResponseWriter, r *http.Request, t topologyRead, asset uuid.UUID) error {
	if asset == uuid.Nil {
		return iam.Invalid
	}
	base, args := atlasNeighborBase(r, t, asset)
	limit := min(t.Limit, 32)
	args = append(args, asset, t.Cursor.Key, limit+1)
	query := base + `, peer_counts AS MATERIALIZED (
 SELECT CASE WHEN owner_asset_a_id=$6 THEN owner_asset_b_id ELSE owner_asset_a_id END ci_id,
 count(*) cnt,count(*) FILTER (WHERE integrity='complete') complete
 FROM atlas_focus_wires WHERE $6 IN (owner_asset_a_id,owner_asset_b_id) GROUP BY 1
 ), peer_roles AS (
 SELECT p.*,a.display_name,a.source_role,a.tier,
 CASE a.tier WHEN 'core' THEN 0 WHEN 'spine' THEN 1 WHEN 'edge' THEN 2
 WHEN 'switches' THEN 3 WHEN 'endpoints' THEN 4 ELSE 5 END tier_rank
 FROM peer_counts p JOIN atlas_asset_facts a USING(ci_id) WHERE p.ci_id<>$6
 ), ranked_peers AS (
 SELECT p.*,lpad(row_number() OVER (PARTITION BY tier_rank<4 ORDER BY tier_rank,lower(display_name),ci_id)::text,10,'0')
   ||':'||tier_rank::text||':'||lower(display_name)||':'||ci_id::text sort_key
 FROM peer_roles p
 ), peer_page AS (
 SELECT * FROM ranked_peers WHERE sort_key>$7 ORDER BY sort_key LIMIT $8
 )
 SELECT (SELECT count(*) FROM ranked_peers),
 (SELECT coalesce(sum(cnt),0) FROM peer_counts),
 (SELECT display_name FROM atlas_asset_facts WHERE ci_id=$6),
 coalesce((SELECT jsonb_agg(jsonb_build_object('asset_id',ci_id,'name',display_name,'role',source_role,'tier',tier,'connection_count',cnt,'complete_count',complete) ORDER BY sort_key) FROM peer_page),'[]'),
 coalesce((SELECT jsonb_agg(sort_key ORDER BY sort_key) FROM peer_page),'[]')`
	var peersJSON, keysJSON []byte
	var totalPeers, totalLinks int
	var label *string
	if err := s.readTopologyProjection(r.Context(), query, args, &totalPeers, &totalLinks, &label, &peersJSON, &keysJSON); err != nil {
		return err
	}
	peers := []api.TopologyAtlasPeer{}
	var keys []string
	if err := json.Unmarshal(peersJSON, &peers); err != nil {
		return err
	}
	if err := json.Unmarshal(keysJSON, &keys); err != nil {
		return err
	}
	more := len(peers) > limit
	var next *string
	if more {
		peers = peers[:limit]
		next = nextCatalogCursor(t.Binding, keys[limit-1], uuid.Nil)
	}
	iam.JSON(w, http.StatusOK, api.TopologyConnections{
		Context: t.Context, Items: []api.TopologyConnectionMember{}, AtlasPeers: &peers, AtlasFocusName: label, AtlasConnectionTotal: &totalLinks,
		Coverage: topologyCoverage(totalPeers, totalPeers, len(peers), "asset", more), HasMore: more, NextCursor: next,
	})
	return nil
}

func (s *Service) topologyAtlasDirectory(w http.ResponseWriter, r *http.Request, t topologyRead, base string) error {
	group := r.URL.Query().Get("atlas_group")
	if group == "" && t.Args[4] == "" {
		return iam.Invalid
	}
	args := append(append([]any{}, t.Args...), t.Cursor.ID, t.Limit+1, group)
	asset := topologyAssetBody("v", "page.model_revision_id", "page.source_role", true)
	query := base + `, matches AS MATERIALIZED (
 SELECT DISTINCT ON(a.ci_id) a.* FROM atlas_focus_members a
 WHERE ($8='' OR a.group_id=$8)
 AND ($5='' OR a.display_name ILIKE '%'||$5||'%' OR a.ci_id::text=$5
 OR EXISTS(SELECT 1 FROM aliases x WHERE x.ci_id=a.ci_id AND (x.raw_value ILIKE '%'||$5||'%' OR x.normalized_value ILIKE '%'||$5||'%'))
 OR EXISTS(SELECT 1 FROM cmdb.model_revision m JOIN cmdb.product_model pm ON pm.model_id=m.model_id WHERE m.model_revision_id=a.model_revision_id AND pm.model_name ILIKE '%'||$5||'%'))
 ORDER BY a.ci_id,a.atlas_plane
 ), page AS (
 SELECT * FROM matches WHERE ci_id>$6 ORDER BY ci_id LIMIT $7
 )
 SELECT (SELECT count(*) FROM matches),
 coalesce((SELECT jsonb_agg(jsonb_build_object('atlas_group',page.group_id,'asset',` + asset + `,'placement',
 CASE WHEN pp.period_id IS NOT NULL THEN to_jsonb(pp)||jsonb_build_object('recorded_to',NULL,'rack_name',page.rack_label,'asset_name',page.display_name,
 'dimension_evaluation','not_evaluable','u_validation','not_evaluable') END,
 'model',NULL,'expected_gpu_count',NULL,'details_deferred',true) ORDER BY page.ci_id)
 FROM page JOIN cmdb.asset_version v ON v.tenant_id=page.tenant_id AND v.ci_id=page.ci_id AND v.revision=page.asset_revision
 LEFT JOIN asset_locations p ON p.asset_id=page.ci_id LEFT JOIN cmdb.rack_placement_period pp ON pp.tenant_id=page.tenant_id AND pp.period_id=p.period_id),'[]')`
	var total int
	var raw []byte
	if err := s.readTopologyProjection(r.Context(), query, args, &total, &raw); err != nil {
		return err
	}
	nodes := []api.TopologyNode{}
	if err := json.Unmarshal(raw, &nodes); err != nil {
		return err
	}
	more := len(nodes) > t.Limit
	var next *string
	if more {
		nodes = nodes[:t.Limit]
		next = nextCatalogCursor(t.Binding, "", nodes[len(nodes)-1].Asset.AssetId)
	}
	view := api.TopologySubgraphView("assets")
	iam.JSON(w, 200, api.TopologySubgraph{Context: t.Context, View: &view, Nodes: nodes, Coverage: topologyCoverage(total, total, len(nodes), "asset", more), HasMore: more, NextCursor: next})
	return nil
}
