package kickoff

// Triage is a live read projection. It never approves candidates or relaxes
// formal identity, relationship or commit rules. All rules are inspected, so a
// later dependency cannot mask an earlier source/identity conflict.
const reviewHasEvidenceSQL = `jsonb_array_length(c.content->'field_evidence')>0`

const baseReviewLaneSQL = `CASE
 WHEN c.committed_at IS NOT NULL OR c.review_state IN ('accepted','rejected','superseded') THEN 'closed'
 WHEN c.issue_type='SOURCE_CONTEXT_REFERENCE' OR c.content->>'entity_type'='engineering_evidence' THEN 'reference'
 WHEN c.issue_type='ASSET_FIELDS_REQUIRED' AND c.content->>'entity_type'='device'
  AND coalesce(btrim(c.content#>>'{attributes,asset_type}'),'')=''
  AND coalesce(btrim(c.content#>>'{attributes,display_name}'),'')=''
  AND NOT (NULLIF(btrim(c.content#>>'{attributes,model_name}'),'') IS NOT NULL
       AND NULLIF(btrim(c.content#>>'{attributes,rack_name}'),'') IS NOT NULL
       AND c.content#>>'{attributes,u_start}' IS NOT NULL) THEN 'reference'
 WHEN c.content->>'entity_type'='physical_connection'
  AND (coalesce(c.content->'attributes'->'engineering'->>'source.group','')<>''
   OR (coalesce(c.content->'attributes'->'engineering'->>'source.sequence','') NOT IN ('','-') AND c.content->'attributes'->'engineering'->>'source.sequence' !~ '^[+-]?[0-9]+([.][0-9]+)?$'))
  AND NOT EXISTS(SELECT 1 FROM unnest(ARRAY['endpoint_a','endpoint_b','endpoint_a_device','endpoint_b_device','endpoint_a_port','endpoint_b_port']) key WHERE coalesce(btrim(c.content->'attributes'->>key),'') NOT IN ('','-')) THEN 'reference'
 WHEN c.content->>'entity_type'='unresolved' THEN 'processing'
 WHEN c.review_state='suggested' THEN 'ready'
 WHEN c.review_state<>'needs_input' THEN 'attention'
 WHEN c.issue_type='SCENARIO_INPUT_REQUIRED' AND c.content->>'entity_type'='material_summary'
  AND NOT EXISTS(SELECT 1 FROM jsonb_array_elements(c.rule_results) r WHERE r->>'rule_id' NOT IN ('SCENARIO_INPUT_REQUIRED','unmapped_fields')) THEN 'reference'
 WHEN c.issue_type IN ('ENDPOINT_OWNER_REQUIRED','INTERFACE_PORT_DEPENDENCY')
  AND coalesce(btrim(c.content->'attributes'->>'display_name'),'')<>''
  AND (
   c.content->>'entity_type'='port' AND c.planning_generation_id IS NOT NULL AND c.issue_type='ENDPOINT_OWNER_REQUIRED'
      AND coalesce(btrim(c.content->'attributes'->>'port_name'),'')<>''
   OR c.content->>'entity_type'='interface' AND coalesce(btrim(c.content->'attributes'->>'interface_name'),'')<>''
      AND (c.planning_generation_id IS NOT NULL OR (
        coalesce(btrim(c.content->'attributes'->>'interface_kind'),'')<>'' AND coalesce(btrim(c.content->'attributes'->>'network_purpose'),'')<>''))
      AND (c.issue_type<>'INTERFACE_PORT_DEPENDENCY' OR coalesce(btrim(c.content->'attributes'->>'port_name'),'')<>'')
  )
  AND NOT EXISTS(SELECT 1 FROM jsonb_array_elements(c.rule_results) r WHERE r->>'rule_id'<>c.issue_type) THEN 'dependency'
 WHEN (c.planning_generation_id IS NOT NULL OR c.content->'attributes' @> '{"source_nvl72_assembly":true}') AND c.issue_type='ASSEMBLY_IDENTITIES_REQUIRED' AND c.content->>'entity_type'='asset_assembly' AND coalesce(c.content->'attributes'->>'parent_asset_name','')<>'' THEN 'dependency'
 WHEN EXISTS(SELECT 1 FROM jsonb_array_elements(c.rule_results) r WHERE r->>'rule_id' NOT IN ('MODEL_REVISION_REQUIRED','EXPECTED_MODEL_TEMPLATE_REQUIRED','CONNECTION_ENDPOINTS_REQUIRED','PLACEMENT_IDENTITIES_REQUIRED','SCENARIO_INPUT_REQUIRED')) THEN 'attention'
 WHEN c.issue_type='SCENARIO_INPUT_REQUIRED' AND c.content->>'entity_type'='material_summary' THEN 'reference'
 WHEN c.issue_type IN ('MODEL_REVISION_REQUIRED','EXPECTED_MODEL_TEMPLATE_REQUIRED') THEN 'dependency'
 WHEN c.issue_type='CONNECTION_ENDPOINTS_REQUIRED'
  AND COALESCE(btrim(c.content->'attributes'->>'endpoint_a'),'')<>''
  AND COALESCE(btrim(c.content->'attributes'->>'endpoint_b'),'')<>''
  AND c.content->'attributes'->>'endpoint_a'<>c.content->'attributes'->>'endpoint_b'
  AND ` + reviewHasEvidenceSQL + ` THEN 'dependency'
 WHEN c.issue_type='PLACEMENT_IDENTITIES_REQUIRED'
  AND COALESCE(btrim(c.content->'attributes'->>'display_name'),'')<>''
  AND COALESCE(btrim(c.content->'attributes'->>'rack_name'),'')<>'' THEN 'dependency'
 ELSE 'attention' END`

const reviewLaneSQL = `CASE
 WHEN endpoint_review.names IS NOT NULL THEN 'attention'
 WHEN endpoint_review.waiting_on_owner AND (` + baseReviewLaneSQL + `)='dependency' THEN 'dependency'
 WHEN c.review_state='needs_input' AND c.issue_type='CONNECTION_ENDPOINTS_REQUIRED' AND c.planning_generation_id IS NULL AND c.domain_plan->'source_endpoints' IS NOT NULL THEN 'attention'
 ELSE (` + baseReviewLaneSQL + `) END`
const reviewEndpointJoin = ` LEFT JOIN source_endpoint_review endpoint_review ON endpoint_review.candidate_id=c.candidate_id`

const reviewSubjectSQL = `CASE
	WHEN endpoint_review.names IS NOT NULL THEN array_to_string(endpoint_review.names,' · ')
 WHEN c.issue_type='NAMING_INFERENCE_CONFIRMATION_REQUIRED' THEN coalesce(c.content->'attributes'->'inference_proposals'->0->>'rule_ref','')
 WHEN c.issue_type IN ('MODEL_REVISION_REQUIRED','EXPECTED_MODEL_TEMPLATE_REQUIRED') THEN concat_ws(' · ',nullif(c.content->'attributes'->>'asset_type',''),nullif(c.content->'attributes'->>'manufacturer',''),nullif(c.content->'attributes'->>'model_name',''))
 WHEN c.issue_type='CONNECTION_ENDPOINTS_REQUIRED' THEN concat_ws(',',
   CASE WHEN coalesce(c.content#>>'{attributes,endpoint_a}','')='' AND coalesce(c.content#>>'{attributes,endpoint_a_device}','')='' AND coalesce(c.content#>>'{attributes,engineering,endpoint_a.device_reference}','')='' THEN 'endpoint_a_device' END,
   CASE WHEN coalesce(c.content#>>'{attributes,endpoint_a}','')='' AND coalesce(c.content#>>'{attributes,endpoint_a_port}','')='' THEN 'endpoint_a_port' END,
   CASE WHEN coalesce(c.content#>>'{attributes,endpoint_b}','')='' AND coalesce(c.content#>>'{attributes,endpoint_b_device}','')='' AND coalesce(c.content#>>'{attributes,engineering,endpoint_b.device_reference}','')='' THEN 'endpoint_b_device' END,
   CASE WHEN coalesce(c.content#>>'{attributes,endpoint_b}','')='' AND coalesce(c.content#>>'{attributes,endpoint_b_port}','')='' THEN 'endpoint_b_port' END)
 ELSE '' END`
const reviewIssueSQL = `CASE WHEN endpoint_review.names IS NOT NULL THEN '` + missingSourceEndpointGroup + `' ELSE c.issue_type END`
const reviewGroupSQL = `CASE WHEN endpoint_review.names IS NOT NULL THEN c.import_id::text||':` + missingSourceEndpointGroup + `' ||
 CASE WHEN c.domain_plan->'source_endpoints' IS NULL THEN '' ELSE ':'||md5(lower(array_to_string(endpoint_review.names,chr(31)))) END
 ELSE c.import_id::text||':'||c.issue_type||':'||(` + reviewLaneSQL + `)||':'||md5(` + reviewSubjectSQL + `) END`
const visibleResultSQL = `c.issue_type<>'` + filteredAuxiliaryIssue + `'`
const reviewSummarySelect = `SELECT coalesce(jsonb_object_agg(lane,n),'{}'::jsonb) FROM (
   SELECT ` + reviewLaneSQL + ` lane,count(*) n FROM kickoff.candidate c` + reviewEndpointJoin + `
   WHERE c.import_id=j.import_id AND c.review_state<>'superseded' AND ` + visibleResultSQL + ` GROUP BY 1
 ) triage`
const reviewSummarySQL = `(WITH review_imports(import_id) AS (VALUES (j.import_id)), ` + sourceEndpointReviewCTE + ` ` + reviewSummarySelect + `)`

// Optional source-model groups remain visible after model matching stops being a blocker.
const sourceModelSubjectSQL = `concat_ws(' · ',nullif(c.content->'attributes'->>'asset_type',''),nullif(c.content->'attributes'->>'manufacturer',''),nullif(c.content->'attributes'->>'model_name',''))`
const sourceModelGroupSQL = `'model:'||c.import_id::text||':'||md5(` + sourceModelSubjectSQL + `)`

const endpointOwnerEligibleSQL = `c.content->>'entity_type'='device' AND
 c.content#>>'{attributes,asset_type}' NOT IN ('rack','cable') AND
 (c.committed_at IS NOT NULL AND c.result_ci_id IS NOT NULL OR c.review_state='accepted'
 OR c.review_state='suggested' AND c.change_kind IN ('create','bind','enrich','update','no_change'))`
