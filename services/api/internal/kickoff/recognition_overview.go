package kickoff

// Compare unresolved connection owners against the recognized inventory once
// per batch. A source label is a review clue, not an assertion about CMDB.
const sourceEndpointReviewCTE = `recognition_inventory AS MATERIALIZED (
 SELECT DISTINCT lower(btrim(names.name)) AS name
 FROM kickoff.candidate c
 CROSS JOIN LATERAL unnest(ARRAY[
   c.content#>>'{attributes,display_name}',
   c.content#>>'{attributes,engineering,device.alias}',
   c.content#>>'{attributes,engineering,location.original_label}'
 ]) names(name)
 WHERE c.import_id=$1 AND c.review_state NOT IN ('superseded','rejected')
   AND c.content->>'entity_type'='device' AND nullif(btrim(names.name),'') IS NOT NULL
), source_endpoint_review AS MATERIALIZED (
 SELECT DISTINCT c.candidate_id, btrim(owner.name) AS name
 FROM kickoff.candidate c
 CROSS JOIN LATERAL unnest(ARRAY[
   CASE WHEN c.content#>>'{attributes,endpoint_a}'=(c.content#>>'{attributes,endpoint_a_device}')||'/'||(c.content#>>'{attributes,endpoint_a_port}')
     THEN c.content#>>'{attributes,endpoint_a_device}' ELSE split_part(c.content#>>'{attributes,endpoint_a}','/',1) END,
   CASE WHEN c.content#>>'{attributes,endpoint_b}'=(c.content#>>'{attributes,endpoint_b_device}')||'/'||(c.content#>>'{attributes,endpoint_b_port}')
     THEN c.content#>>'{attributes,endpoint_b_device}' ELSE split_part(c.content#>>'{attributes,endpoint_b}','/',1) END
 ]) owner(name)
 LEFT JOIN recognition_inventory i ON i.name=lower(btrim(owner.name))
 WHERE c.import_id=$1 AND c.review_state='needs_input' AND c.committed_at IS NULL
   AND c.content->>'entity_type'='physical_connection' AND c.issue_type='CONNECTION_ENDPOINTS_REQUIRED'
   AND nullif(btrim(c.content#>>'{attributes,endpoint_a}'),'') IS NOT NULL
   AND nullif(btrim(c.content#>>'{attributes,endpoint_b}'),'') IS NOT NULL
   AND nullif(btrim(owner.name),'') IS NOT NULL AND i.name IS NULL
   AND owner.name !~* '^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$'
   AND (` + reviewLaneSQL + `)='dependency'
   AND EXISTS (SELECT 1 FROM recognition_inventory)
)`

// Only the import detail needs the live outcome and review result. The list,
// task polling, stored candidate and published contracts remain independent.
const recognitionOverviewSQL = `WITH ` + sourceEndpointReviewCTE + `,
 facts AS MATERIALIZED (
 SELECT content->>'entity_type' kind,content->'attributes' a,model_revision_id
 FROM kickoff.candidate WHERE import_id=$1 AND review_state NOT IN ('superseded','rejected')
), devices AS (
 SELECT CASE
   WHEN a->>'asset_type'='rack_scale_system' THEN 'rack_scale_system'
   WHEN a @> '{"source_nvl72_member":true}' THEN 'rack_member'
   WHEN a->>'asset_type' IN ('switch','router','network_device','firewall','load_balancer') THEN 'network_equipment'
   WHEN a->>'asset_type'='management_server' THEN 'management'
   WHEN a->>'asset_type' IN ('storage','storage_appliance') THEN 'storage'
   WHEN a->>'asset_type'='server' THEN 'server'
   ELSE 'other' END kind, count(*) n, count(model_revision_id) matched
 FROM facts WHERE kind='device' GROUP BY 1
), workbook AS (
 SELECT a#>>'{engineering,source.record_kind}' kind,count(*) n FROM facts
 WHERE a#>>'{engineering,source.record_kind}' IS NOT NULL GROUP BY 1
)
SELECT jsonb_build_object(
 'device_groups',COALESCE((SELECT jsonb_object_agg(kind,jsonb_build_object('count',n,'matched',matched)) FROM devices),'{}'),
 'workbook_engineering_results',COALESCE((SELECT jsonb_object_agg(kind,n) FROM workbook),'{}'),
 'connection_results',(SELECT jsonb_build_object(
   'complete',count(*),'lengths',count(*) FILTER(WHERE a ? 'length_mm'),
   'cable_models',count(*) FILTER(WHERE a#>>'{engineering,cable.model_revision_id}' IS NOT NULL))
   FROM facts WHERE kind='physical_connection' AND nullif(a->>'endpoint_a','') IS NOT NULL AND nullif(a->>'endpoint_b','') IS NOT NULL),
 'source_endpoint_review',jsonb_build_object(
   'count',(SELECT count(DISTINCT candidate_id) FROM source_endpoint_review),
   'names',COALESCE((SELECT jsonb_agg(name ORDER BY name) FROM (SELECT DISTINCT name FROM source_endpoint_review ORDER BY name LIMIT 6) samples),'[]'))
)`

const missingSourceEndpointGroup = "source_endpoint_review"
