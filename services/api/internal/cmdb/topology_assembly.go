package cmdb

// 正式落位、装配父链、同快照已审核来源依次提供机柜归属。
// 来源机柜只参与 Planning 分组，不生成 Placement 或柜内占用。
const topologyAssemblyLocations = `, rack_scale_member_locations AS (
 SELECT parent.ci_id AS asset_id,min(p.rack_id::text)::uuid AS rack_id
 FROM assets parent JOIN assets child ON child.parent_asset_id=parent.ci_id
 JOIN placements p ON p.asset_id=child.ci_id
 WHERE parent.asset_type='rack_scale_system'
 GROUP BY parent.ci_id HAVING count(DISTINCT p.rack_id)=1
), rack_inputs AS MATERIALIZED (
 SELECT a.ci_id asset_id,a.parent_asset_id,a.fact_state,
 coalesce(p.rack_id,CASE WHEN a.asset_type='rack' THEN a.ci_id END,member_location.rack_id) direct_rack_id,
 reviewed.ci_id reviewed_rack_id
 FROM assets a LEFT JOIN placements p ON p.asset_id=a.ci_id
 LEFT JOIN rack_scale_member_locations member_location ON member_location.asset_id=a.ci_id
 LEFT JOIN assets reviewed ON $3='planned' AND a.fact_state='planned'
  AND reviewed.asset_type='rack' AND reviewed.ci_id::text=a.reviewed_rack_ref
), assembly_racks(asset_id,rack_id) AS (
 SELECT asset_id,coalesce(direct_rack_id,reviewed_rack_id) FROM rack_inputs
 WHERE parent_asset_id IS NULL OR direct_rack_id IS NOT NULL
 UNION ALL
 SELECT a.asset_id,coalesce(parent.rack_id,a.reviewed_rack_id)
 FROM rack_inputs a JOIN assembly_racks parent ON a.parent_asset_id=parent.asset_id
 WHERE (a.fact_state=$3 OR ($3='observed' AND a.fact_state='planned')) AND a.direct_rack_id IS NULL
), asset_locations AS MATERIALIZED (
 SELECT a.asset_id,coalesce(a.direct_rack_id,ar.rack_id,a.reviewed_rack_id) rack_id,
 p.period_id,p.placement_id,p.u_start,p.u_height,p.mounting_face
 FROM rack_inputs a LEFT JOIN placements p USING(asset_id) LEFT JOIN assembly_racks ar USING(asset_id)
)`

// 在目录结果中保留与同一快照机柜相符的原表坐标，区别于正式落位。
const topologyRackPowerDetails = `CASE WHEN $3='planned' AND av.attributes#>'{reviewed_import,engineering}' IS NOT NULL
 THEN jsonb_build_object('entity_type','device','engineering',(
  SELECT coalesce(jsonb_object_agg(key,value),'{}') FROM jsonb_each(av.attributes#>'{reviewed_import,engineering}')
  WHERE key LIKE 'location.rack_power.%' OR key IN (
   'power.available_power_w','power.input_voltage_v','power.supply_type','power.dual_feed_declared','power.failure_domain'
  )
 ),'units',(
  SELECT coalesce(jsonb_object_agg(key,value),'{}') FROM jsonb_each(av.attributes#>'{reviewed_import,units}')
  WHERE key LIKE 'location.rack_power.%' OR key='power.available_power_w'
 )) END`

const topologyReviewedRackDetails = `CASE
 WHEN a.asset_type='rack_scale_system' THEN ` + topologyRackPowerDetails + `
 WHEN a.fact_state='planned' AND $3='planned' AND p.rack_id IS NOT NULL
  AND (a.reviewed_rack_ref=p.rack_id::text OR (a.reviewed_rack_ref IS NULL AND a.parent_asset_id IS NOT NULL))
 THEN jsonb_strip_nulls(jsonb_build_object('entity_type','device','rack_id',p.rack_id,
  'rack_name',av.attributes#>>'{reviewed_import,rack_name}','u_start',av.attributes#>'{reviewed_import,u_start}',
  'u_height',av.attributes#>'{reviewed_import,u_height}','mounting_face',av.attributes#>'{reviewed_import,mounting_face}'))
 END`
