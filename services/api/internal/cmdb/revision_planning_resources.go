package cmdb

// Fabric membership uses the imported, fixed Connection period. A shared
// storage link remains a single member of the physical management fabric.
const planningFabricsSQL = `WITH ` + computeFixedAssets + `,
 clusters AS (
   SELECT network_group,jsonb_agg(DISTINCT md5(jsonb_build_array($5::text,'cluster',cluster_key)::text)::uuid) ids
   FROM fixed_members WHERE cluster_key IS NOT NULL GROUP BY network_group
 ), storage_plans AS (
   SELECT eng->>'network.group' AS network_group, role,
     CASE WHEN count(DISTINCT eng->>'network.storage_plan')=1
       THEN min(eng->>'network.storage_plan')::jsonb END AS plan
   FROM fixed_assets WHERE asset_type='switch' AND eng ? 'network.storage_plan'
   GROUP BY eng->>'network.group',role
 )
 SELECT p.planning_fabric_id,jsonb_strip_nulls(jsonb_build_object(
 'fabric_id',p.planning_fabric_id,'network_group',coalesce(p.planning_network_group,''),
 'fabric_type',p.planning_fabric_type,'technology',CASE
   WHEN count(DISTINCT c.technology) FILTER (WHERE c.technology<>'unknown')=1
   THEN min(c.technology) FILTER (WHERE c.technology<>'unknown') ELSE 'unknown' END,
 'connection_count',count(*),'fact_state','planned',
 'cluster_ids',coalesce(cl.ids,'[]'),'storage_plan',sp.plan,
 'plane_ids',coalesce(jsonb_agg(DISTINCT md5(jsonb_build_array($5::text,'plane',
     coalesce(p.planning_network_group,''),p.planning_plane)::text)::uuid)
     FILTER (WHERE p.planning_fabric_type='compute' AND p.planning_plane IS NOT NULL),'[]')))
 FROM cmdb.revision_member rm JOIN cmdb.connection_period p
   ON p.tenant_id=rm.tenant_id AND p.period_id=rm.connections_ref
 JOIN cmdb.physical_connection c ON c.tenant_id=p.tenant_id AND c.ci_id=p.connection_id
 LEFT JOIN clusters cl ON cl.network_group=coalesce(p.planning_network_group,'')
 LEFT JOIN storage_plans sp ON sp.network_group=coalesce(p.planning_network_group,'')
   AND (p.planning_fabric_type='storage' AND sp.role='storage_switch'
     OR p.planning_fabric_type='management' AND sp.role='management_switch')
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='connections'
   AND p.fact_state='planned' AND p.planning_fabric_id>$3
 GROUP BY p.planning_fabric_id,p.planning_network_group,p.planning_fabric_type,cl.ids,sp.plan
 ORDER BY p.planning_fabric_id LIMIT $4`

// Rack resources are declarations pinned with the asset. Feed keys are scoped
// to their rack while a declared facility zone can cover multiple racks.
const planningRackResourcesSQL = `WITH ` + computeFixedAssets + `,
 page AS MATERIALIZED (
   SELECT f.* FROM fixed_assets f WHERE f.asset_type='rack' AND f.ci_id>$3
     AND ($6::uuid IS NULL OR f.ci_id=$6) ORDER BY f.ci_id LIMIT $4
 ), feed_facts AS MATERIALIZED (
   SELECT r.ci_id rack_id, f,
     md5(jsonb_build_array($5::text,'feed',r.ci_id,f->>'feed_key')::text)::uuid feed_id
   FROM page r CROSS JOIN LATERAL jsonb_array_elements(
     CASE WHEN r.eng->>'power.declared_feeds' LIKE '[%' THEN (r.eng->>'power.declared_feeds')::jsonb ELSE '[]'::jsonb END
   ) f
 ), rack_pdus AS MATERIALIZED (
   SELECT r.ci_id rack_id,p.ci_id,p.eng
   FROM page r JOIN fixed_assets p ON p.asset_type='pdu' AND (
      p.parent_asset_id=r.ci_id OR p.eng->>'location.rack_resource_key'=r.eng->>'location.rack_resource_key')
 ), device_supplies AS MATERIALIZED (
   SELECT r.ci_id rack_id,d.ci_id asset_id,f.feed_key,f.ordinal,ff.feed_id
   FROM page r
   JOIN fixed_assets d ON d.eng->>'location.rack_resource_key'=r.eng->>'location.rack_resource_key'
      AND d.eng ? 'power.planned_psu_feeds'
   CROSS JOIN LATERAL jsonb_array_elements_text((d.eng->>'power.planned_psu_feeds')::jsonb)
      WITH ORDINALITY f(feed_key,ordinal)
   JOIN feed_facts ff ON ff.rack_id=r.ci_id AND ff.f->>'feed_key'=f.feed_key
 )
 SELECT r.ci_id,jsonb_strip_nulls(jsonb_build_object('rack_id',r.ci_id,'rack_name',r.display_name,'fact_state','planned',
 'power_coverage',r.eng->>'power.planning_coverage',
 'planned_psu_assignments',coalesce((SELECT jsonb_agg(jsonb_build_object(
   'asset_id',s.asset_id,'feed_id',s.feed_id,'feed_key',s.feed_key,'psu_ordinal',s.ordinal)
   ORDER BY s.asset_id,s.ordinal) FROM device_supplies s WHERE s.rack_id=r.ci_id),'[]'),
 'zones',coalesce((SELECT jsonb_agg(jsonb_strip_nulls(jsonb_build_object(
   'zone_id',md5(jsonb_build_array($5::text,'facility',split_part(z.key,'.',2),z.value)::text)::uuid,
   'kind',split_part(z.key,'.',2),'label',z.value,
   'capacity_w',nullif(r.eng->>(z.key||'.zone_capacity_w'),'')::numeric,
   'failover_capacity_w',nullif(r.eng->>(z.key||'.zone_failover_capacity_w'),'')::numeric)) ORDER BY z.key)
  FROM jsonb_each_text(r.eng) z WHERE z.key IN ('facility.power.'||z.value,'facility.liquid_cooling.'||z.value)),'[]'),
 'feeds',coalesce((SELECT jsonb_agg(jsonb_strip_nulls(ff.f||jsonb_build_object('feed_id',ff.feed_id,
    'projected_load_w',(r.eng->>'power.planned_feed_loads_w')::jsonb->(ff.f->>'feed_key'),
    'projected_failover_load_w',(r.eng->>'power.planned_feed_failover_loads_w')::jsonb->(ff.f->>'feed_key'))) ORDER BY ff.feed_id)
  FROM feed_facts ff WHERE ff.rack_id=r.ci_id),'[]'),
 'pdus',coalesce((SELECT jsonb_agg(jsonb_strip_nulls(jsonb_build_object('asset_id',p.ci_id,
  'feed_id',ff.feed_id,'feed_key',p.eng->>'power.feed_reference',
  'available_outlets',nullif(p.eng->>'power.available_outlets','')::integer,
  'existing_load_w',nullif(p.eng->>'power.existing_load_w','')::numeric)) ORDER BY p.ci_id)
  FROM rack_pdus p LEFT JOIN feed_facts ff ON ff.rack_id=p.rack_id AND ff.f->>'feed_key'=p.eng->>'power.feed_reference'
  WHERE p.rack_id=r.ci_id),'[]')))
 FROM page r ORDER BY r.ci_id`
