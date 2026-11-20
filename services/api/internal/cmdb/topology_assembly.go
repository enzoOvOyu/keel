package cmdb

// 固定快照内的显式装配归属提供位置范围；不能把它伪装成U位落位。
// 实际Placement优先，未声明U位保持NULL。只在当前事实层继承，避免planned冒充observed。
const topologyAssemblyRacks = `, assembly_racks(asset_id,rack_id) AS (
 SELECT ci_id,ci_id FROM assets WHERE asset_type='rack' AND parent_asset_id IS NULL
 UNION ALL
 SELECT a.ci_id,p.rack_id FROM assets a JOIN assembly_racks p ON a.parent_asset_id=p.asset_id WHERE a.fact_state=$3
)`

const topologyAssemblyLocations = topologyAssemblyRacks + `, asset_locations AS MATERIALIZED(
 SELECT a.ci_id asset_id,coalesce(p.rack_id,parent.rack_id) rack_id,p.period_id,p.placement_id,p.u_start,p.u_height,p.mounting_face
 FROM assets a LEFT JOIN placements p ON p.asset_id=a.ci_id LEFT JOIN assembly_racks parent ON parent.asset_id=a.ci_id
)`

// 普通机柜从同一快照的审核来源补齐机柜归属，不生成正式落位。
const topologyRackLocations = topologyAssemblyRacks + `, asset_locations AS MATERIALIZED(
 SELECT a.ci_id asset_id,coalesce(p.rack_id,parent.rack_id,reviewed.ci_id) rack_id,p.period_id,p.placement_id,p.u_start,p.u_height,p.mounting_face
 FROM assets a LEFT JOIN placements p ON p.asset_id=a.ci_id LEFT JOIN assembly_racks parent ON parent.asset_id=a.ci_id
 LEFT JOIN cmdb.asset_version av ON $3='planned' AND a.fact_state='planned' AND a.parent_asset_id IS NULL
  AND p.rack_id IS NULL AND parent.rack_id IS NULL AND av.tenant_id=a.tenant_id AND av.ci_id=a.ci_id AND av.revision=a.asset_revision
 LEFT JOIN assets reviewed ON reviewed.asset_type='rack' AND reviewed.ci_id=nullif(av.attributes#>>'{reviewed_import,rack_id}','')::uuid
)`
