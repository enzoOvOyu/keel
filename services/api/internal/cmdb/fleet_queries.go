package cmdb

// Current authorization is computed independently of the requested historical
// read. Asset assignment must still be current to remain visible after a move.
const fleetAuthorizedAssets = `
, authorized_assets AS MATERIALIZED (
 SELECT c.tenant_id,c.ci_id,c.display_name,a.asset_type,a.fact_state,a.parent_asset_id,a.assembly_template_path,
        coalesce(nullif(a.attributes->>'device_role',''),a.attributes#>>'{reviewed_import,engineering,device.role}') AS device_role,
        CASE WHEN a.fact_state='planned' THEN nullif(a.attributes#>>'{reviewed_import,rack_id}','') END AS reviewed_rack_id,
        g.project_id,g.name AS project_name,pa.deployment_id,d.name AS deployment_name,g.provision,
        EXISTS(SELECT 1 FROM grants project_grant WHERE project_grant.project_id=g.project_id AND project_grant.deployment_id IS NULL) AS project_wide
 FROM selected_grants g JOIN cmdb.project_ci_assignment pa
   ON pa.tenant_id=g.tenant_id AND pa.project_id=g.project_id
   AND pa.deployment_id IS NOT DISTINCT FROM g.deployment_id
 JOIN cmdb.ci c ON c.tenant_id=pa.tenant_id AND c.ci_id=pa.ci_id
 JOIN cmdb.asset a ON a.ci_id=c.ci_id
 LEFT JOIN project.deployment d ON d.deployment_id=pa.deployment_id
 WHERE pa.recorded_to IS NULL AND tstzrange(pa.valid_from,pa.valid_to,'[)') @> transaction_timestamp()
   AND pa.recorded_from <= $4 AND pa.assignment_role<>'spare'
   AND c.lifecycle_state NOT IN ('retired','replaced') AND c.created_at <= $4
   AND (a.asset_type IN ('server','management_server','compute_tray','rack_scale_system','storage','storage_appliance')
      OR (a.parent_asset_id IS NOT NULL AND a.asset_type IN ('switch_tray','power_shelf','switch')))
)`

const fleetInventorySQL = fleetAuthorizedAssets + `
, assets AS MATERIALIZED (
 SELECT a.*,parent.ci_id AS parent_id,parent.display_name AS parent_name,parent.reviewed_rack_id AS parent_reviewed_rack_id
 FROM authorized_assets a
 LEFT JOIN authorized_assets parent ON parent.tenant_id=a.tenant_id AND parent.ci_id=a.parent_asset_id
   AND parent.project_id=a.project_id AND parent.asset_type='rack_scale_system'
 WHERE ($5::uuid IS NULL OR a.ci_id=$5) AND ($6='' OR a.asset_type=$6) AND ($7='' OR a.fact_state=$7)
   AND ($11::uuid IS NULL OR parent.ci_id=$11)
   AND (a.asset_type NOT IN ('switch_tray','power_shelf','switch') OR ($11 IS NOT NULL AND parent.ci_id IS NOT NULL)
         OR ($5 IS NOT NULL AND parent.ci_id IS NOT NULL))
), inventory AS MATERIALIZED (
 SELECT a.*,model.model_name,rack.ci_id AS rack_id,rack.display_name AS rack_name,
   CASE
    WHEN a.asset_type='rack_scale_system' THEN 'rack_scale'
    WHEN a.asset_type='compute_tray' THEN 'compute_tray'
    WHEN a.asset_type IN ('switch_tray','power_shelf','switch') THEN 'rack_member'
    WHEN a.asset_type IN ('storage','storage_appliance') OR a.device_role IN ('storage','storage_server','storage_compute') THEN 'storage'
    WHEN a.device_role='gpu_compute' OR model.expected_gpus IS NOT NULL
         OR model.compute_platform IN ('h100','h200','b200','b300')
         OR EXISTS(SELECT 1 FROM cmdb.hardware_component_period gp JOIN cmdb.hardware_component gh ON gh.ci_id=gp.ci_id
           WHERE gp.tenant_id=a.tenant_id AND gp.root_asset_id=a.ci_id AND gh.component_type='gpu'
            AND gp.fact_state IN ('observed','verified') AND tstzrange(gp.valid_from,gp.valid_to,'[)') @> $4::timestamptz
            AND tstzrange(gp.recorded_from,gp.recorded_to,'[)') @> $4::timestamptz) THEN 'gpu_server'
    WHEN a.asset_type='management_server' OR a.device_role IN ('cpu_compute','management','management_server','control','login') THEN 'cpu_server'
    ELSE 'unclassified_server'
   END AS fleet_kind,coalesce(model.expected_gpus,tray.gpu_quantity) AS expected_gpus,model.expected_trays,
   CASE WHEN rack.ci_id IS NOT NULL AND placement.asset_id=a.ci_id THEN placement.u_start END AS u_start,
   CASE WHEN rack.ci_id IS NOT NULL THEN coalesce(placement.fact_state,'planned') END AS placement_fact_state,serial.normalized_value AS serial,
   EXISTS(SELECT 1 FROM cmdb.fact_observation o WHERE o.tenant_id=a.tenant_id AND o.ci_id=a.ci_id
     AND o.field_path='software.installed' AND o.status='accepted' AND o.received_at<=$4
     AND o.assertion#>>'{value,component_ci_id}' IS NULL) AS with_software,
   EXISTS(SELECT 1 FROM cmdb.fact_observation o WHERE o.tenant_id=a.tenant_id AND o.ci_id=a.ci_id
     AND o.field_path='identity.external_ref' AND o.status='conflict' AND o.received_at<=$4) AS identity_conflict
 FROM assets a
 LEFT JOIN LATERAL (
  SELECT p.model_name,ip.compute_platform,
   (SELECT sum(t.quantity)::integer FROM cmdb.component_template t
     WHERE t.model_revision_id=m.model_revision_id AND t.component_type='gpu') AS expected_gpus,
   (SELECT sum(t.quantity)::integer FROM cmdb.assembly_template t
     WHERE t.model_revision_id=m.model_revision_id AND t.asset_type='compute_tray' AND a.asset_type='rack_scale_system') AS expected_trays
  FROM cmdb.model_binding_period b JOIN cmdb.model_revision m USING(model_revision_id)
  JOIN cmdb.product_model p USING(model_id)
  LEFT JOIN cmdb.infrastructure_profile ip USING(model_revision_id)
  WHERE b.tenant_id=a.tenant_id AND b.asset_id=a.ci_id
   AND tstzrange(b.valid_from,b.valid_to,'[)') @> $4::timestamptz
   AND tstzrange(b.recorded_from,b.recorded_to,'[)') @> $4::timestamptz
  ORDER BY b.recorded_from DESC LIMIT 1
 ) model ON true
 LEFT JOIN LATERAL (
  SELECT ` + assemblyMemberGPUQuantity + ` AS gpu_quantity FROM cmdb.model_binding_period inherited
  JOIN cmdb.assembly_template assembly ON assembly.model_revision_id=inherited.model_revision_id AND assembly.asset_type='compute_tray'
    AND (a.assembly_template_path=assembly.template_path OR starts_with(a.assembly_template_path,assembly.template_path||'/'))
  ` + assemblyMemberGPUJoins + `
  WHERE a.asset_type='compute_tray' AND inherited.tenant_id=a.tenant_id AND inherited.asset_id=a.parent_id
    AND tstzrange(inherited.valid_from,inherited.valid_to,'[)') @> $4::timestamptz
    AND tstzrange(inherited.recorded_from,inherited.recorded_to,'[)') @> $4::timestamptz
  ORDER BY length(assembly.template_path) DESC LIMIT 1
 ) tray ON model.expected_gpus IS NULL
 LEFT JOIN LATERAL (
  SELECT p.asset_id,p.rack_id,p.u_start,p.fact_state FROM cmdb.rack_placement_period p
   WHERE p.tenant_id=a.tenant_id AND p.asset_id IN (a.ci_id,a.parent_id)
     AND tstzrange(p.valid_from,p.valid_to,'[)') @> $4::timestamptz
     AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $4::timestamptz
   ORDER BY (p.asset_id=a.ci_id) DESC,(p.fact_state IN ('observed','verified')) DESC,p.recorded_from DESC LIMIT 1
 ) placement ON true
 LEFT JOIN LATERAL (
  SELECT min(p.rack_id::text)::uuid AS rack_id
  FROM authorized_assets child
  JOIN cmdb.rack_placement_period p ON p.tenant_id=child.tenant_id AND p.asset_id=child.ci_id
    AND tstzrange(p.valid_from,p.valid_to,'[)') @> $4::timestamptz
    AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $4::timestamptz
  WHERE a.asset_type='rack_scale_system' AND placement.rack_id IS NULL AND child.tenant_id=a.tenant_id
   AND child.project_id=a.project_id AND child.parent_asset_id=a.ci_id
  HAVING count(DISTINCT p.rack_id)=1
 ) assembly_location ON true
 LEFT JOIN cmdb.ci rack ON rack.tenant_id=a.tenant_id
   AND rack.ci_id=coalesce(placement.rack_id,assembly_location.rack_id,a.parent_reviewed_rack_id::uuid,a.reviewed_rack_id::uuid)
   AND EXISTS(SELECT 1 FROM cmdb.asset candidate WHERE candidate.ci_id=rack.ci_id AND candidate.asset_type='rack')
   AND EXISTS(SELECT 1 FROM cmdb.project_ci_assignment rp WHERE rp.tenant_id=a.tenant_id
     AND rp.ci_id=rack.ci_id AND rp.project_id=a.project_id
     AND (a.project_wide OR rp.deployment_id=a.deployment_id)
     AND rp.recorded_to IS NULL AND tstzrange(rp.valid_from,rp.valid_to,'[)') @> transaction_timestamp())
 LEFT JOIN LATERAL (
  SELECT e.normalized_value FROM cmdb.external_ref e WHERE e.tenant_id=a.tenant_id AND e.ci_id=a.ci_id
   AND e.identifier_type='serial_number' AND e.verification_state NOT IN ('rejected','candidate')
   AND tstzrange(e.valid_from,e.valid_to,'[)') @> $4::timestamptz
   AND tstzrange(e.recorded_from,e.recorded_to,'[)') @> $4::timestamptz
  ORDER BY (e.verification_state='verified') DESC,e.last_seen_at DESC,e.external_ref_id LIMIT 1
 ) serial ON true
 WHERE ($8='' OR a.display_name ILIKE '%'||$8||'%' OR a.ci_id::text=$8
   OR coalesce(serial.normalized_value,'') ILIKE '%'||$8||'%' OR coalesce(model.model_name,'') ILIKE '%'||$8||'%')
), visible AS MATERIALIZED (
 SELECT i.*,inventory_check.gpu_gap FROM inventory i
 LEFT JOIN LATERAL (
  SELECT count(*)>0 AND count(*)<>i.expected_gpus AS gpu_gap
  FROM cmdb.hardware_component_period p JOIN cmdb.hardware_component h ON h.ci_id=p.ci_id AND h.component_type='gpu'
  WHERE p.tenant_id=i.tenant_id AND p.root_asset_id=i.ci_id AND p.fact_state IN ('observed','verified')
    AND tstzrange(p.valid_from,p.valid_to,'[)') @> $4::timestamptz
    AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $4::timestamptz
 ) inventory_check ON i.fleet_kind IN ('gpu_server','compute_tray') AND i.expected_gpus IS NOT NULL
 WHERE ($10='' OR fleet_kind=$10) AND CASE $9
 WHEN 'actual' THEN fact_state IN ('observed','verified')
 WHEN 'software' THEN with_software
 WHEN 'unlocated' THEN rack_id IS NULL
 WHEN 'identity_conflict' THEN identity_conflict
 WHEN 'gpu_inventory_gap' THEN inventory_check.gpu_gap
 WHEN 'exceptions' THEN rack_id IS NULL OR identity_conflict OR inventory_check.gpu_gap
 ELSE true END
)`

const fleetGPUHosts = `
, gpu_hosts AS MATERIALIZED (
 SELECT v.tenant_id,v.ci_id,v.display_name,v.project_id,v.project_name,v.deployment_id FROM visible v WHERE v.fleet_kind<>'rack_scale'
 UNION
 SELECT a.tenant_id,a.ci_id,a.display_name,a.project_id,a.project_name,a.deployment_id
 FROM visible v JOIN authorized_assets a ON a.tenant_id=v.tenant_id AND a.project_id=v.project_id AND a.parent_asset_id=v.ci_id
 WHERE v.fleet_kind='rack_scale' AND a.asset_type='compute_tray'
)`

const fleetSummarySQL = fleetGPUHosts + `
SELECT jsonb_build_object(
  'servers',count(*) FILTER(WHERE asset_type IN ('server','management_server','compute_tray')),
  'actual_servers',count(*) FILTER(WHERE asset_type IN ('server','management_server','compute_tray') AND fact_state IN ('observed','verified')),
  'devices',count(*),'actual_devices',count(*) FILTER(WHERE fact_state IN ('observed','verified')),
  'gpu_servers',count(*) FILTER(WHERE fleet_kind='gpu_server'),'rack_scale_systems',count(*) FILTER(WHERE fleet_kind='rack_scale'),
  'cpu_servers',count(*) FILTER(WHERE fleet_kind='cpu_server'),'storage_devices',count(*) FILTER(WHERE fleet_kind='storage'),
  'compute_trays',count(*) FILTER(WHERE fleet_kind='compute_tray'),
  'with_software',count(*) FILTER(WHERE with_software),'unlocated',count(*) FILTER(WHERE rack_id IS NULL),
  'identity_conflicts',count(*) FILTER(WHERE identity_conflict),
  'gpu_inventory_gaps',count(*) FILTER(WHERE gpu_gap),
  'physical_gpus',(SELECT count(*) FROM gpu_hosts v JOIN cmdb.hardware_component_period p
    ON p.tenant_id=v.tenant_id AND p.root_asset_id=v.ci_id
    JOIN cmdb.hardware_component h ON h.ci_id=p.ci_id AND h.component_type='gpu'
    WHERE tstzrange(p.valid_from,p.valid_to,'[)') @> $4::timestamptz
      AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $4::timestamptz AND p.fact_state IN ('observed','verified')),
  'models',(SELECT coalesce(jsonb_agg(to_jsonb(m) ORDER BY m.count DESC,m.name),'[]')
    FROM (SELECT coalesce(model_name,'') name,count(*) count FROM visible GROUP BY 1 ORDER BY 2 DESC,1 LIMIT 12) m)
) FROM visible`

const fleetServersSQL = `
, page AS (
 SELECT * FROM visible WHERE (lower(display_name),ci_id)>($12,$13) ORDER BY lower(display_name),ci_id LIMIT $14
)
SELECT lower(v.display_name),v.ci_id,jsonb_strip_nulls(jsonb_build_object(
 'asset_id',v.ci_id,'display_name',v.display_name,'asset_type',v.asset_type,'project_id',v.project_id,'project_name',v.project_name,
 'deployment_id',v.deployment_id,'deployment_name',v.deployment_name,'fact_state',v.fact_state,
 'fleet_kind',v.fleet_kind,'parent_asset_ci_id',v.parent_id,'parent_asset_name',v.parent_name,
 'assembly_template_path',CASE WHEN v.parent_id IS NOT NULL THEN v.assembly_template_path END,
 'expected_gpu_count',v.expected_gpus,'expected_tray_count',v.expected_trays,
 'registered_tray_count',CASE WHEN v.fleet_kind='rack_scale' THEN trays.registered END,
 'observed_tray_count',CASE WHEN v.fleet_kind='rack_scale' THEN trays.observed END,
 'model_name',v.model_name,'serial',v.serial,'rack_id',CASE WHEN v.rack_name IS NOT NULL THEN v.rack_id END,
 'rack_name',v.rack_name,'u_start',CASE WHEN v.rack_name IS NOT NULL THEN v.u_start END,
 'placement_fact_state',v.placement_fact_state,
 'gpu_count',hw.gpu_count,'cpu_count',hw.cpu_count,'memory_count',hw.memory_count,'nic_count',hw.nic_count,'storage_count',hw.storage_count,
 'identity_conflict',v.identity_conflict,'permissions',jsonb_build_object('provision',v.provision,'project_wide',v.project_wide),
 'software',sw.versions,'observed_at',sw.observed_at))
FROM page v
CROSS JOIN LATERAL (
 SELECT count(*) AS registered,count(*) FILTER(WHERE a.fact_state IN ('observed','verified')
   OR EXISTS(SELECT 1 FROM cmdb.external_ref e WHERE e.tenant_id=a.tenant_id AND e.ci_id=a.ci_id
    AND e.provider='provision' AND e.identifier_type='serial_number' AND e.verification_state='verified'
    AND tstzrange(e.valid_from,e.valid_to,'[)') @> $4::timestamptz
    AND tstzrange(e.recorded_from,e.recorded_to,'[)') @> $4::timestamptz)) AS observed
 FROM authorized_assets a WHERE v.fleet_kind='rack_scale' AND a.tenant_id=v.tenant_id
  AND a.project_id=v.project_id AND a.parent_asset_id=v.ci_id AND a.asset_type='compute_tray'
) trays
CROSS JOIN LATERAL (
 SELECT count(*) FILTER(WHERE h.component_type='gpu') AS gpu_count,count(*) FILTER(WHERE h.component_type='cpu') AS cpu_count,
 count(*) FILTER(WHERE h.component_type='memory') AS memory_count,count(*) FILTER(WHERE h.component_type IN ('nic','hca','dpu')) AS nic_count,
 count(*) FILTER(WHERE h.component_type='drive') AS storage_count
 FROM (
   SELECT v.ci_id AS ci_id WHERE v.fleet_kind<>'rack_scale'
   UNION ALL
   SELECT a.ci_id FROM authorized_assets a WHERE v.fleet_kind='rack_scale' AND a.tenant_id=v.tenant_id
    AND a.project_id=v.project_id AND a.parent_asset_id=v.ci_id AND a.asset_type='compute_tray'
 ) members JOIN cmdb.hardware_component_period p ON p.tenant_id=v.tenant_id AND p.root_asset_id=members.ci_id
 JOIN cmdb.hardware_component h ON h.ci_id=p.ci_id
 WHERE p.fact_state IN ('observed','verified')
 AND tstzrange(p.valid_from,p.valid_to,'[)') @> $4::timestamptz
 AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $4::timestamptz
) hw
CROSS JOIN LATERAL (
 SELECT jsonb_object_agg(family,version) versions,max(observed_at) observed_at FROM (
  SELECT DISTINCT ON (o.assertion#>>'{value,software_family}')
    o.assertion#>>'{value,software_family}' AS family,o.assertion#>>'{value,version}' AS version,o.observed_at
  FROM cmdb.fact_observation o WHERE o.tenant_id=v.tenant_id AND o.ci_id=v.ci_id AND o.field_path='software.installed'
   AND o.status='accepted' AND o.received_at<=$4 AND o.assertion#>>'{value,software_family}' IS NOT NULL
   AND o.assertion#>>'{value,component_ci_id}' IS NULL
  ORDER BY o.assertion#>>'{value,software_family}',o.observed_at DESC,o.observation_id DESC
 ) facts
) sw ORDER BY lower(v.display_name),v.ci_id`

const fleetGPUsSQL = fleetGPUHosts + `
, page AS (
 SELECT v.ci_id AS asset_id,v.display_name AS server_name,v.project_id,v.project_name,v.deployment_id,
    p.tenant_id,p.ci_id,p.fact_state,p.model_revision_id,c.display_name
 FROM gpu_hosts v JOIN cmdb.hardware_component_period p ON p.tenant_id=v.tenant_id AND p.root_asset_id=v.ci_id
 JOIN cmdb.hardware_component h ON h.ci_id=p.ci_id AND h.component_type='gpu'
 JOIN cmdb.ci c ON c.ci_id=p.ci_id
 WHERE tstzrange(p.valid_from,p.valid_to,'[)') @> $4::timestamptz
   AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $4::timestamptz
   AND p.fact_state IN ('observed','verified')
   AND ($15::uuid IS NULL OR p.ci_id=$15)
   AND ($16='' OR p.ci_id::text=$16 OR c.display_name ILIKE '%'||$16||'%'
     OR v.display_name ILIKE '%'||$16||'%'
     OR EXISTS(SELECT 1 FROM cmdb.external_ref e WHERE e.tenant_id=v.tenant_id AND e.ci_id=p.ci_id
        AND e.identifier_type='gpu_uuid' AND e.verification_state='verified'
        AND e.normalized_value ILIKE '%'||$16||'%'
        AND tstzrange(e.valid_from,e.valid_to,'[)') @> $4::timestamptz
        AND tstzrange(e.recorded_from,e.recorded_to,'[)') @> $4::timestamptz))
   AND (lower(c.display_name),c.ci_id)>($12,$13)
 ORDER BY lower(c.display_name),c.ci_id LIMIT $14
)
SELECT lower(v.display_name),v.ci_id,jsonb_strip_nulls(jsonb_build_object(
 'ci_id',v.ci_id,'asset_id',v.asset_id,'display_name',v.display_name,'server_name',v.server_name,
 'project_id',v.project_id,'project_name',v.project_name,'deployment_id',v.deployment_id,
 'fact_state',v.fact_state,'model_name',p.model_name,'gpu_uuid',identity.gpu_uuid,'pci_bdf',identity.pci_bdf))
FROM page v LEFT JOIN cmdb.model_revision m USING(model_revision_id) LEFT JOIN cmdb.product_model p USING(model_id)
LEFT JOIN LATERAL (
 SELECT CASE WHEN count(DISTINCT normalized_value) FILTER(WHERE identifier_type='gpu_uuid')=1
          THEN max(normalized_value) FILTER(WHERE identifier_type='gpu_uuid') END AS gpu_uuid,
        CASE WHEN count(DISTINCT normalized_value) FILTER(WHERE identifier_type='pci_bdf')=1
          THEN max(normalized_value) FILTER(WHERE identifier_type='pci_bdf') END AS pci_bdf
 FROM cmdb.external_ref e WHERE e.tenant_id=v.tenant_id AND e.ci_id=v.ci_id
  AND e.verification_state='verified'
  AND (identifier_type='gpu_uuid' OR (identifier_type='pci_bdf' AND scope_ci_id=v.asset_id))
  AND tstzrange(e.valid_from,e.valid_to,'[)') @> $4::timestamptz
  AND tstzrange(e.recorded_from,e.recorded_to,'[)') @> $4::timestamptz
) identity ON true
ORDER BY lower(v.display_name),v.ci_id`
