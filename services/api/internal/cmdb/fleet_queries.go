package cmdb

// Current authorization is computed independently of the requested historical
// read. Asset assignment must still be current to remain visible after a move.
const fleetInventorySQL = `
, assets AS MATERIALIZED (
 SELECT c.tenant_id,c.ci_id,c.display_name,a.asset_type,a.fact_state,g.project_id,g.name AS project_name,
        pa.deployment_id,d.name AS deployment_name,g.provision,EXISTS(SELECT 1 FROM grants project_grant
            WHERE project_grant.project_id=g.project_id AND project_grant.deployment_id IS NULL) AS project_wide
 FROM selected_grants g JOIN cmdb.project_ci_assignment pa
   ON pa.tenant_id=g.tenant_id AND pa.project_id=g.project_id
   AND pa.deployment_id IS NOT DISTINCT FROM g.deployment_id
 JOIN cmdb.ci c ON c.tenant_id=pa.tenant_id AND c.ci_id=pa.ci_id
 JOIN cmdb.asset a ON a.ci_id=c.ci_id
 LEFT JOIN project.deployment d ON d.deployment_id=pa.deployment_id
 WHERE pa.recorded_to IS NULL AND tstzrange(pa.valid_from,pa.valid_to,'[)') @> transaction_timestamp()
   AND pa.recorded_from <= $4 AND pa.assignment_role<>'spare'
   AND c.lifecycle_state NOT IN ('retired','replaced') AND c.created_at <= $4
   AND a.asset_type IN ('server','management_server','compute_tray')
   AND ($5::uuid IS NULL OR c.ci_id=$5) AND ($6='' OR a.asset_type=$6) AND ($7='' OR a.fact_state=$7)
), inventory AS MATERIALIZED (
 SELECT a.*,model.model_name,rack.ci_id AS rack_id,rack.display_name AS rack_name,
   CASE WHEN rack.ci_id IS NOT NULL THEN placement.u_start END AS u_start,
   CASE WHEN rack.ci_id IS NOT NULL THEN placement.fact_state END AS placement_fact_state,serial.normalized_value AS serial,
   EXISTS(SELECT 1 FROM cmdb.fact_observation o WHERE o.tenant_id=a.tenant_id AND o.ci_id=a.ci_id
     AND o.field_path='software.installed' AND o.status='accepted' AND o.received_at<=$4
     AND o.assertion#>>'{value,component_ci_id}' IS NULL) AS with_software,
   EXISTS(SELECT 1 FROM cmdb.fact_observation o WHERE o.tenant_id=a.tenant_id AND o.ci_id=a.ci_id
     AND o.field_path='identity.external_ref' AND o.status='conflict' AND o.received_at<=$4) AS identity_conflict
 FROM assets a
 LEFT JOIN LATERAL (
  SELECT p.model_name FROM cmdb.model_binding_period b JOIN cmdb.model_revision m USING(model_revision_id)
   JOIN cmdb.product_model p USING(model_id)
  WHERE b.tenant_id=a.tenant_id AND b.asset_id=a.ci_id
   AND tstzrange(b.valid_from,b.valid_to,'[)') @> $4::timestamptz
   AND tstzrange(b.recorded_from,b.recorded_to,'[)') @> $4::timestamptz
  ORDER BY b.recorded_from DESC LIMIT 1
 ) model ON true
 LEFT JOIN LATERAL (
  SELECT p.rack_id,p.u_start,p.fact_state FROM cmdb.rack_placement_period p
   WHERE p.tenant_id=a.tenant_id AND p.asset_id=a.ci_id
     AND tstzrange(p.valid_from,p.valid_to,'[)') @> $4::timestamptz
     AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $4::timestamptz
   ORDER BY (p.fact_state='observed') DESC,p.recorded_from DESC LIMIT 1
 ) placement ON true
 LEFT JOIN cmdb.ci rack ON rack.tenant_id=a.tenant_id AND rack.ci_id=placement.rack_id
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
 SELECT * FROM inventory WHERE CASE $9
 WHEN 'actual' THEN fact_state IN ('observed','verified')
 WHEN 'software' THEN with_software
 WHEN 'unlocated' THEN rack_id IS NULL
 WHEN 'identity_conflict' THEN identity_conflict
 WHEN 'exceptions' THEN rack_id IS NULL OR identity_conflict
 ELSE true END
)`

const fleetSummarySQL = `
SELECT jsonb_build_object(
  'servers',count(*),'actual_servers',count(*) FILTER(WHERE fact_state IN('observed','verified')),
  'with_software',count(*) FILTER(WHERE with_software),'unlocated',count(*) FILTER(WHERE rack_id IS NULL),
  'identity_conflicts',count(*) FILTER(WHERE identity_conflict),
  'physical_gpus',(SELECT count(*) FROM visible v JOIN cmdb.hardware_component_period p
    ON p.tenant_id=v.tenant_id AND p.root_asset_id=v.ci_id
    JOIN cmdb.hardware_component h ON h.ci_id=p.ci_id AND h.component_type='gpu'
    WHERE tstzrange(p.valid_from,p.valid_to,'[)') @> $4::timestamptz
      AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $4::timestamptz),
  'models',(SELECT coalesce(jsonb_agg(to_jsonb(m) ORDER BY m.count DESC,m.name),'[]')
    FROM (SELECT coalesce(model_name,'') name,count(*) count FROM visible GROUP BY 1 ORDER BY 2 DESC,1 LIMIT 12) m)
) FROM visible`

const fleetServersSQL = `
, page AS (
 SELECT * FROM visible WHERE (lower(display_name),ci_id)>($10,$11) ORDER BY lower(display_name),ci_id LIMIT $12
)
SELECT lower(v.display_name),v.ci_id,jsonb_strip_nulls(jsonb_build_object(
 'asset_id',v.ci_id,'display_name',v.display_name,'asset_type',v.asset_type,'project_id',v.project_id,'project_name',v.project_name,
 'deployment_id',v.deployment_id,'deployment_name',v.deployment_name,'fact_state',v.fact_state,
 'model_name',v.model_name,'serial',v.serial,'rack_id',CASE WHEN v.rack_name IS NOT NULL THEN v.rack_id END,
 'rack_name',v.rack_name,'u_start',CASE WHEN v.rack_name IS NOT NULL THEN v.u_start END,
 'placement_fact_state',v.placement_fact_state,
 'gpu_count',hw.gpu_count,'cpu_count',hw.cpu_count,'memory_count',hw.memory_count,'nic_count',hw.nic_count,
 'identity_conflict',v.identity_conflict,'permissions',jsonb_build_object('provision',v.provision,'project_wide',v.project_wide),
 'software',sw.versions,'observed_at',sw.observed_at))
FROM page v
CROSS JOIN LATERAL (
 SELECT count(*) FILTER(WHERE h.component_type='gpu') AS gpu_count,count(*) FILTER(WHERE h.component_type='cpu') AS cpu_count,
 count(*) FILTER(WHERE h.component_type='memory') AS memory_count,count(*) FILTER(WHERE h.component_type IN ('nic','hca','dpu')) AS nic_count
 FROM cmdb.hardware_component_period p JOIN cmdb.hardware_component h ON h.ci_id=p.ci_id
 WHERE p.tenant_id=v.tenant_id AND p.root_asset_id=v.ci_id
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

const fleetGPUsSQL = `
, page AS (
 SELECT v.ci_id AS asset_id,v.display_name AS server_name,v.project_id,v.project_name,v.deployment_id,
    p.tenant_id,p.ci_id,p.fact_state,p.model_revision_id,c.display_name
 FROM visible v JOIN cmdb.hardware_component_period p ON p.tenant_id=v.tenant_id AND p.root_asset_id=v.ci_id
 JOIN cmdb.hardware_component h ON h.ci_id=p.ci_id AND h.component_type='gpu'
 JOIN cmdb.ci c ON c.ci_id=p.ci_id
 WHERE tstzrange(p.valid_from,p.valid_to,'[)') @> $4::timestamptz
   AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $4::timestamptz
   AND ($13::uuid IS NULL OR p.ci_id=$13)
   AND (lower(c.display_name),c.ci_id)>($10,$11)
 ORDER BY lower(c.display_name),c.ci_id LIMIT $12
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
