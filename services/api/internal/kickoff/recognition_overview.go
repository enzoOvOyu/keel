package kickoff

// Project the resolver's recorded owner gaps. The inventory lookup is only for
// older imports that have not been reconciled with typed endpoint plans yet.
const reviewImportCTE = `WITH review_imports(import_id) AS (VALUES ($1::uuid)), ` + sourceEndpointReviewCTE

const sourceEndpointReviewCTE = `legacy_endpoint_connections AS MATERIALIZED (
 SELECT c.* FROM kickoff.candidate c JOIN review_imports USING(import_id)
 WHERE c.review_state='needs_input' AND c.committed_at IS NULL
   AND c.content->>'entity_type'='physical_connection' AND c.issue_type='CONNECTION_ENDPOINTS_REQUIRED'
   AND c.domain_plan->'source_endpoints' IS NULL AND c.planning_generation_id IS NULL
), recognition_inventory AS MATERIALIZED (
 SELECT DISTINCT c.import_id, lower(btrim(names.name)) AS name
 FROM kickoff.candidate c JOIN (SELECT DISTINCT import_id FROM legacy_endpoint_connections) legacy USING(import_id)
 CROSS JOIN LATERAL unnest(ARRAY[
   c.content#>>'{attributes,display_name}',
   c.content#>>'{attributes,engineering,device.alias}',
   c.content#>>'{attributes,engineering,location.original_label}'
 ]) names(name)
 WHERE c.review_state NOT IN ('superseded','rejected')
   AND c.content->>'entity_type'='device' AND nullif(btrim(names.name),'') IS NOT NULL
), endpoint_owner_gaps AS (
 SELECT c.candidate_id,btrim(ep->>'owner_label') name
 FROM kickoff.candidate c JOIN review_imports USING(import_id)
 CROSS JOIN LATERAL jsonb_array_elements(c.domain_plan->'source_endpoints') ep
 WHERE c.review_state='needs_input' AND c.committed_at IS NULL
   AND c.issue_type='CONNECTION_ENDPOINTS_REQUIRED' AND c.planning_generation_id IS NULL
   AND ep->>'asset_id'='00000000-0000-0000-0000-000000000000' AND ep->>'asset_candidate_id' IS NULL
   AND nullif(btrim(ep->>'owner_label'),'') IS NOT NULL
 UNION ALL
 SELECT c.candidate_id,btrim(owner.name) name
 FROM legacy_endpoint_connections c
 CROSS JOIN LATERAL unnest(ARRAY[
   CASE WHEN c.content#>>'{attributes,endpoint_a}'=(c.content#>>'{attributes,endpoint_a_device}')||'/'||(c.content#>>'{attributes,endpoint_a_port}')
     THEN c.content#>>'{attributes,endpoint_a_device}' ELSE split_part(c.content#>>'{attributes,endpoint_a}','/',1) END,
   CASE WHEN c.content#>>'{attributes,endpoint_b}'=(c.content#>>'{attributes,endpoint_b_device}')||'/'||(c.content#>>'{attributes,endpoint_b_port}')
     THEN c.content#>>'{attributes,endpoint_b_device}' ELSE split_part(c.content#>>'{attributes,endpoint_b}','/',1) END
 ]) owner(name)
 LEFT JOIN recognition_inventory i ON i.import_id=c.import_id AND i.name=lower(btrim(owner.name))
 WHERE c.review_state='needs_input' AND c.committed_at IS NULL
   AND c.content->>'entity_type'='physical_connection' AND c.issue_type='CONNECTION_ENDPOINTS_REQUIRED'
   AND nullif(btrim(c.content#>>'{attributes,endpoint_a}'),'') IS NOT NULL
   AND nullif(btrim(c.content#>>'{attributes,endpoint_b}'),'') IS NOT NULL
   AND nullif(btrim(owner.name),'') IS NOT NULL AND i.name IS NULL
   AND owner.name !~* '^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$'
   AND (` + baseReviewLaneSQL + `)='dependency'
   AND EXISTS (SELECT 1 FROM recognition_inventory known WHERE known.import_id=c.import_id)
), source_endpoint_review AS MATERIALIZED (
 SELECT candidate_id,array_agg(DISTINCT name ORDER BY name) names FROM endpoint_owner_gaps GROUP BY candidate_id
)`

// The import detail reuses the review projection in the same database snapshot.
const recognitionOverviewCTE = recognitionClassCTE + `,
 devices AS (
 SELECT CASE
   WHEN asset_type='rack_scale_system' THEN 'rack_scale_system'
   WHEN source_nvl72_member='true' THEN 'rack_member'
   WHEN asset_type IN ('switch','router','network_device','firewall','load_balancer') THEN 'network_equipment'
   WHEN asset_type='management_server' THEN 'management'
   WHEN asset_type IN ('storage','storage_appliance') THEN 'storage'
   WHEN asset_type='server' THEN 'server'
   ELSE 'other' END kind, count(*) n, count(model_revision_id) matched
 FROM class_direct WHERE kind='device' GROUP BY 1
), workbook AS (
 SELECT workbook_kind kind,count(*) n FROM class_direct WHERE workbook_kind IS NOT NULL GROUP BY 1
)`
const recognitionOverviewSelect = `SELECT jsonb_build_object(
 'filtered_sources',(SELECT count(*) FROM kickoff.candidate c
   WHERE c.import_id=$1 AND c.issue_type='` + filteredAuxiliaryIssue + `' AND c.review_state='needs_input'),
 'attention_groups',(SELECT count(DISTINCT (` + reviewGroupSQL + `))
   FROM kickoff.candidate c JOIN recognition_classes rc USING(candidate_id)` + reviewEndpointJoin + `
   WHERE c.import_id=$1 AND rc.lane='attention'),
 'engineering_classes',COALESCE((SELECT jsonb_object_agg(class,counts) FROM (
    SELECT class,jsonb_build_object('count',count(*),'devices',count(*) FILTER(WHERE kind='device'),
       'connections',count(*) FILTER(WHERE kind='physical_connection'),'placements',count(*) FILTER(WHERE kind='rack_placement'),
       'port_plans',count(*) FILTER(WHERE kind IN ('port','interface')),'materials',count(*) FILTER(WHERE kind='material_summary'),
       'power',count(*) FILTER(WHERE workbook_kind IN ('power_wiring','rack_power','equipment_power','power_summary')),
       'layouts',count(*) FILTER(WHERE workbook_kind IN ('rack_grid','rack_elevation','rack_layout','rack_planning_scale')),
       'spares',count(*) FILTER(WHERE workbook_kind IN ('spare_cable','connection_reference')),
       'ready',count(*) FILTER(WHERE lane='ready'),'dependency',count(*) FILTER(WHERE lane='dependency'),
       'attention',count(*) FILTER(WHERE lane='attention'),
       'source_reference',count(*) FILTER(WHERE lane='reference'),'unresolved',count(*) FILTER(WHERE kind='unresolved')) counts
    FROM recognition_classes GROUP BY class) g),'{}'),
 'device_groups',COALESCE((SELECT jsonb_object_agg(kind,jsonb_build_object('count',n,'matched',matched)) FROM devices),'{}'),
 'workbook_engineering_results',COALESCE((SELECT jsonb_object_agg(kind,n) FROM workbook),'{}'),
 'connection_results',(SELECT jsonb_build_object(
   'complete',count(*),'lengths',count(*) FILTER(WHERE recorded_length),
   'cable_models',count(*) FILTER(WHERE recorded_cable_model),
   'ready',(SELECT count(*) FROM kickoff.candidate c WHERE c.import_id=$1 AND c.review_state='suggested'
     AND c.issue_type='ready_to_relate' AND c.content->>'entity_type'='physical_connection'))
   FROM class_direct WHERE kind='physical_connection' AND complete_connection),
 'source_endpoint_review',jsonb_build_object(
   'count',(SELECT count(*) FROM source_endpoint_review),
   'names',COALESCE((SELECT jsonb_agg(name ORDER BY name) FROM (
     SELECT DISTINCT name FROM source_endpoint_review CROSS JOIN LATERAL unnest(names) AS owner(name) ORDER BY name LIMIT 6
   ) samples),'[]'))
)`

const missingSourceEndpointGroup = "source_endpoint_review"
