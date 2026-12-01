package cmdb

// 概览只扫描当前Revision的必要section；宽字段在选页后展开。
// 与旧通用子图查询解耦：Global默认不会拼接任何端口/线缆CTE。
const overviewAssetsCTE = `WITH RECURSIVE members AS NOT MATERIALIZED(
 SELECT * FROM cmdb.revision_member WHERE tenant_id=$1 AND revision_id=$2
), placements AS MATERIALIZED(
 SELECT p.period_id,p.placement_id,p.asset_id,p.rack_id,p.u_start,p.u_height,p.mounting_face FROM members m JOIN cmdb.rack_placement_period p ON p.tenant_id=m.tenant_id AND p.period_id=m.placements_ref WHERE m.section='placements' AND p.fact_state=$3
), assets AS MATERIALIZED(
 SELECT v.tenant_id,v.ci_id,v.revision asset_revision,v.display_name,v.asset_type,v.parent_asset_id,v.fact_state,
 v.attributes#>>'{reviewed_import,rack_id}' reviewed_rack_ref,v.attributes#>>'{reviewed_import,engineering,device.role}' reviewed_role,
 coalesce(` + capturedDeviceRole + `,'') source_role,b.model_revision_id
 FROM members m JOIN cmdb.asset_version v ON v.tenant_id=m.tenant_id AND v.ci_id=m.assets_ref AND v.revision=m.version_number
 LEFT JOIN members bm ON bm.section='bindings' AND bm.object_id=v.ci_id LEFT JOIN cmdb.model_binding_period b ON b.tenant_id=bm.tenant_id AND b.period_id=bm.bindings_ref WHERE m.section='assets' AND v.asset_type<>'cable'
)` + topologyAssemblyLocations + `, aliases AS MATERIALIZED(
 SELECT x.ci_id,x.raw_value,x.normalized_value FROM members m JOIN cmdb.external_ref x ON x.tenant_id=m.tenant_id AND x.external_ref_id=m.external_refs_ref WHERE m.section='external_refs' AND x.identifier_type IN('hostname','serial_number')
)`
const overviewScopeAssets = `, scoped_assets AS MATERIALIZED(
 SELECT a.*,p.rack_id FROM assets a LEFT JOIN asset_locations p ON p.asset_id=a.ci_id
 WHERE ($4='00000000-0000-0000-0000-000000000000'::uuid OR a.ci_id=$4 OR p.rack_id=$4)
 AND ($5::text='' OR a.display_name ILIKE '%'||$5||'%' OR a.ci_id::text=$5 OR EXISTS(SELECT 1 FROM cmdb.model_revision mr JOIN cmdb.product_model pm ON pm.model_id=mr.model_id WHERE mr.model_revision_id=a.model_revision_id AND pm.model_name ILIKE '%'||$5||'%') OR EXISTS(SELECT 1 FROM aliases x WHERE x.ci_id=a.ci_id AND (x.raw_value ILIKE '%'||$5||'%' OR x.normalized_value ILIKE '%'||$5||'%')))
)`

// Structured input avoids guessing a plane or merging different project rails.
const topologyPlannedNetworkScopeSQL = `p.planning_plane IS NOT NULL THEN
 'planned:'||jsonb_build_array(c.technology,coalesce(p.planning_network_group,''),p.planning_plane,coalesce(p.planning_rail,''))::text`

// 复用固定版本、同事实层的端口用途索引，确保概览与精确成员下钻一致。
const topologyPurposeIndex = `, purpose_index AS MATERIALIZED (
 SELECT endpoint_kind,endpoint_id,owner_asset_id,array_agg(DISTINCT network_purpose) FILTER(WHERE network_purpose<>'') purposes,
 array_agg(DISTINCT CASE WHEN interface_kind='bmc' THEN 'bmc' ELSE network_purpose END) endpoint_purposes
 FROM (
 SELECT 'interface' endpoint_kind,ci_id endpoint_id,owner_asset_id,network_purpose,interface_kind FROM interfaces WHERE network_purpose<>'' OR interface_kind='bmc'
 UNION ALL SELECT 'port',port_id,owner_asset_id,network_purpose,interface_kind FROM interfaces WHERE port_id IS NOT NULL AND (network_purpose<>'' OR interface_kind='bmc')
 ) p GROUP BY endpoint_kind,endpoint_id,owner_asset_id
)`

const overviewLinksCTE = topologyPortIdentityCTE + `, interfaces AS MATERIALIZED(
 SELECT i.ci_id,i.port_id,i.owner_asset_id,i.network_purpose,i.interface_kind FROM members m JOIN cmdb.network_interface_period i ON i.tenant_id=m.tenant_id AND i.period_id=m.interfaces_ref WHERE m.section='interfaces' AND i.fact_state=$3
)` + topologyPurposeIndex + `, base_links AS MATERIALIZED(
 SELECT p.tenant_id,p.period_id connection_period_id,p.connection_id,c.endpoint_a_id,c.endpoint_b_id,c.physical_port_a_id,c.physical_port_b_id,p.owner_asset_a_id,p.owner_asset_b_id,c.cable_id,c.technology,p.planning_plane,p.planning_network_group,p.planning_network_purpose,p.planning_roce_version,p.planning_fabric_id,p.planning_fabric_type,p.planning_compute_pod,p.planning_unit,p.planning_rail,
 CASE WHEN  ` + topologyPlannedNetworkScopeSQL + ` WHEN ns.n>1 THEN 'multi-purpose:'||p.connection_id::text WHEN ns.purpose IS NOT NULL THEN 'purpose:'||ns.purpose WHEN lower(a.source_role) IN('oob-leaf','oob-spine','oob switch','oob-switch') OR lower(b.source_role) IN('oob-leaf','oob-spine','oob switch','oob-switch') THEN 'role:oob' WHEN c.technology<>'unknown' THEN 'technology:'||c.technology END network_scope,
 a.display_name a_name,b.display_name b_name,a.asset_type a_type,b.asset_type b_type,a.source_role a_source_role,b.source_role b_source_role,a.source_role a_role,b.source_role b_role,a.reviewed_role a_reviewed_role,b.reviewed_role b_reviewed_role,a.asset_revision a_revision,b.asset_revision b_revision,a.model_revision_id a_model_revision_id,b.model_revision_id b_model_revision_id,
 pa.period_id a_port_period_id,pb.period_id b_port_period_id,pa.name a_port_name,pb.name b_port_name,cp.period_id cable_period_id,coalesce(cp.media_type,'unknown') media,
 la.rack_id a_rack,lb.rack_id b_rack,la.u_start a_u_start,lb.u_start b_u_start,la.u_height a_u_height,lb.u_height b_u_height,la.mounting_face a_face,lb.mounting_face b_face,
 CASE WHEN pa.ci_id IS NULL OR pb.ci_id IS NULL THEN 'incomplete' ELSE 'complete' END integrity
 FROM members m JOIN cmdb.connection_period p ON p.tenant_id=m.tenant_id AND p.period_id=m.connections_ref JOIN cmdb.physical_connection c ON c.tenant_id=p.tenant_id AND c.ci_id=p.connection_id
 JOIN assets a ON a.ci_id=p.owner_asset_a_id JOIN assets b ON b.ci_id=p.owner_asset_b_id
 LEFT JOIN asset_locations la ON la.asset_id=a.ci_id LEFT JOIN asset_locations lb ON lb.asset_id=b.ci_id LEFT JOIN ports pa ON pa.ci_id=c.physical_port_a_id LEFT JOIN ports pb ON pb.ci_id=c.physical_port_b_id
 LEFT JOIN members cm ON cm.section='cables' AND cm.object_id=c.cable_id LEFT JOIN cmdb.cable_period cp ON cp.tenant_id=cm.tenant_id AND cp.period_id=cm.cables_ref
 LEFT JOIN purpose_index ia ON ia.endpoint_kind='interface' AND ia.endpoint_id=c.endpoint_a_id AND ia.owner_asset_id=p.owner_asset_a_id
 LEFT JOIN purpose_index ib ON ib.endpoint_kind='interface' AND ib.endpoint_id=c.endpoint_b_id AND ib.owner_asset_id=p.owner_asset_b_id
 LEFT JOIN purpose_index ipa ON ipa.endpoint_kind='port' AND ipa.endpoint_id=c.physical_port_a_id AND ipa.owner_asset_id=p.owner_asset_a_id
 LEFT JOIN purpose_index ipb ON ipb.endpoint_kind='port' AND ipb.endpoint_id=c.physical_port_b_id AND ipb.owner_asset_id=p.owner_asset_b_id
 LEFT JOIN LATERAL(SELECT count(DISTINCT purpose) n,min(purpose) purpose FROM unnest(coalesce(ia.purposes,'{}'::text[])||coalesce(ib.purposes,'{}'::text[])||coalesce(ipa.purposes,'{}'::text[])||coalesce(ipb.purposes,'{}'::text[])) purpose) ns ON true
 WHERE m.section='connections' AND p.fact_state=$3 AND ($4='00000000-0000-0000-0000-000000000000'::uuid OR $4 IN(a.ci_id,b.ci_id,la.rack_id,lb.rack_id))
) ` + topologyReviewedNetworkLinks

// Network, the catalogue and point queries share the same captured planning keys.
const topologyReviewedNetworkLinks = `, nvl_systems AS MATERIALIZED (
 SELECT a.ci_id FROM assets a JOIN cmdb.infrastructure_profile ip ON ip.model_revision_id=a.model_revision_id
 WHERE a.asset_type='rack_scale_system' AND ip.compute_platform IN ('gb200','gb300')
 UNION
 SELECT a.ci_id FROM assets a JOIN nvl_systems parent ON a.parent_asset_id=parent.ci_id
), overview_nvl_labels AS (
 SELECT l.*,lower(coalesce(cv.attributes#>>'{reviewed_import,engineering,source.group}','')) source_group,
 lower(concat_ws(' ',l.a_reviewed_role,l.b_reviewed_role)) declared_roles,
 (na.ci_id IS NOT NULL OR nb.ci_id IS NOT NULL) nvl_member
 FROM base_links l
 LEFT JOIN nvl_systems na ON na.ci_id=l.owner_asset_a_id AND $3='planned'
 LEFT JOIN nvl_systems nb ON nb.ci_id=l.owner_asset_b_id AND $3='planned'
 LEFT JOIN members ca ON ca.section='assets' AND ca.object_id=l.cable_id AND (na.ci_id IS NOT NULL OR nb.ci_id IS NOT NULL)
 LEFT JOIN cmdb.asset_version cv ON cv.tenant_id=$1 AND cv.ci_id=ca.assets_ref AND cv.revision=ca.version_number
), raw_links AS MATERIALIZED (
 SELECT l.tenant_id,l.connection_period_id,l.connection_id,l.endpoint_a_id,l.endpoint_b_id,l.physical_port_a_id,l.physical_port_b_id,l.owner_asset_a_id,l.owner_asset_b_id,l.cable_id,l.technology,l.planning_plane,
 CASE WHEN l.planning_plane IS NOT NULL THEN 'planned-plane:'||jsonb_build_array(l.technology,coalesce(l.planning_network_group,''),l.planning_plane)::text END planned_plane_scope,
 CASE WHEN nvl_member AND coalesce(l.network_scope,'') NOT LIKE 'multi-purpose:%' AND coalesce(l.network_scope,'') NOT LIKE 'planned:%' THEN
 CASE WHEN l.a_type='power_shelf' OR l.b_type='power_shelf' OR source_group ~ '(^|[^a-z])oob-power([^a-z]|$)' THEN 'reviewed:nvl72:power_management'
 WHEN source_group ~ '(^|[^a-z])oob([^a-z]|$)' OR l.network_scope IN ('purpose:oob','role:oob') OR ((l.a_type IN ('switch','switch_tray') OR l.b_type IN ('switch','switch_tray')) AND declared_roles ~ '\moob\M') THEN 'reviewed:nvl72:oob'
 WHEN declared_roles ~ '\mpa\M' AND declared_roles !~ '\mpb\M' AND (declared_roles ~ '\mew\M' OR source_group ~ '^pa-') THEN 'reviewed:nvl72:compute_pa'
 WHEN declared_roles ~ '\mpb\M' AND declared_roles !~ '\mpa\M' AND (declared_roles ~ '\mew\M' OR source_group ~ '^pb-') THEN 'reviewed:nvl72:compute_pb'
 WHEN source_group ~ '^(ns-|hdd|ssd|ctrl-cpu|cpu)' OR declared_roles ~ '\mns\M' OR l.network_scope IN ('purpose:storage','purpose:inband','purpose:in_band','purpose:management') THEN 'reviewed:nvl72:north_south'
 ELSE l.network_scope END ELSE l.network_scope END network_scope,l.network_scope registered_network_scope,l.planning_network_purpose,l.planning_roce_version,l.planning_fabric_id,l.planning_fabric_type,l.planning_compute_pod,l.planning_unit,l.planning_rail,l.planning_network_group,
 l.a_name,l.b_name,l.a_type,l.b_type,l.a_source_role,l.b_source_role,l.a_role,l.b_role,l.a_revision,l.b_revision,l.a_model_revision_id,l.b_model_revision_id,
 l.a_port_period_id,l.b_port_period_id,l.a_port_name,l.b_port_name,l.cable_period_id,l.media,l.a_rack,l.b_rack,l.a_u_start,l.b_u_start,l.a_u_height,l.b_u_height,l.a_face,l.b_face,l.integrity
 FROM overview_nvl_labels l
)`

// 平面选择涵盖所属 Rail 和未标 Rail 的端接。精确 Rail 仍使用原键。
func topologyNetworkScopeFilter(key string) string {
	return `(coalesce(network_scope,'unclassified')=` + key + ` OR planned_plane_scope=` + key + ` OR (` + key + `='multi_purpose' AND network_scope LIKE 'multi-purpose:%'))`
}

const topologyNetworkConnectionScopeCounts = `
 SELECT CASE WHEN network_scope LIKE 'multi-purpose:%' THEN 'multi_purpose' ELSE coalesce(network_scope,'unclassified') END key,
 planned_plane_scope parent_key,count(*)::integer n FROM raw_links GROUP BY 1,2
 UNION ALL SELECT planned_plane_scope,NULL,count(*)::integer FROM raw_links WHERE planned_plane_scope IS NOT NULL GROUP BY planned_plane_scope`
