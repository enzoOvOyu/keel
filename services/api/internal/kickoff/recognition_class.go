package kickoff

// Classification is a read projection over evidence-backed Skill proposals and
// explicit engineering fields. It also classifies earlier recognition batches.
const gpuRecognitionSignal = `'(^|[^[:alnum:]])(gpu|gpu_compute|roce|nvlink|nvswitch|nvl72|h100|h200|b200|b300|gb(200|300)([ _-]?nvl72)?|compute_tray|switch_tray)([^[:alnum:]]|$)|gpu计算|计算托盘'`
const infraRecognitionSignal = `'(^|[^[:alnum:]])(cpu|cpu_only|oob|inband|ipmi|bmc|ilo|idrac|imm|pxe|management|mgmt|mgt|storage|hdd|ssd|ddn)([^[:alnum:]]|$)|带外|管理|存储'`

const recognitionClassCTE = `
class_source AS (
 SELECT c.candidate_id,c.source_document_id,x.entity_type kind,(` + reviewLaneSQL + `) lane,
   lower(btrim(a.display_name)) name,a.asset_type,a.source_nvl72_member,c.model_revision_id,
   a.engineering->>'source.record_kind' workbook_kind,
   nullif(a.endpoint_a,'') IS NOT NULL AND nullif(a.endpoint_b,'') IS NOT NULL complete_connection,
   x.attributes ? 'length_mm' recorded_length,
   a.engineering->>'cable.model_revision_id' IS NOT NULL recorded_cable_model,
   lower(coalesce(nullif(a.network_purpose,''),nullif(a.engineering->>'network.plane_label',''),'')) plane,
   lower(concat_ws(' ',a.engineering->>'network.link_class',
     CASE WHEN strpos(a.source_group,chr(31))=0 THEN a.source_group END)) source_role,
   lower(concat_ws(' ',a.asset_type,a.device_role,a.role,a.engineering->>'device.role',a.engineering->>'device.role_code')) role,
   lower(coalesce(a.model_name,'')) model,
   lower(coalesce(a.engineering_roles->>'roles','')) proposed_roles,
   a.engineering_roles->>'engineering_class' proposed_role_class,
   a.engineering_class_proposal,
   a.endpoint_a_role_candidate->>'engineering_class' proposed_a,
   a.endpoint_b_role_candidate->>'engineering_class' proposed_b,
   lower(btrim(coalesce(nullif(a.endpoint_a_device,''),split_part(a.endpoint_a,'/',1)))) endpoint_a,
   lower(btrim(coalesce(nullif(a.endpoint_b_device,''),split_part(a.endpoint_b,'/',1)))) endpoint_b,
   lower(btrim(a.parent_asset_name)) parent_name,
   lower(btrim(a.engineering->>'device.alias')) alias,
   lower(btrim(a.engineering->>'location.original_label')) original_label,
   nullif(lower(btrim(a.rack_name)),'') rack,
   lower(coalesce(a.engineering->>'location.site','')) site,
   lower(coalesce(a.engineering->>'location.cage','')) cage
 FROM kickoff.candidate c` + reviewEndpointJoin + `
 CROSS JOIN LATERAL jsonb_to_record(c.content) x(entity_type text,attributes jsonb)
 CROSS JOIN LATERAL jsonb_to_record(coalesce(x.attributes,'{}')) a(
   display_name text,asset_type text,source_nvl72_member text,network_purpose text,source_group text,
   device_role text,role text,model_name text,engineering jsonb,engineering_roles jsonb,engineering_class_proposal text,
   endpoint_a_role_candidate jsonb,endpoint_b_role_candidate jsonb,endpoint_a_device text,endpoint_b_device text,
   endpoint_a text,endpoint_b text,parent_asset_name text,rack_name text)
 WHERE c.import_id=$1 AND c.review_state NOT IN ('superseded','rejected') AND ` + visibleResultSQL + `
), class_direct AS MATERIALIZED (
 SELECT s.candidate_id,s.source_document_id,s.kind,s.lane,s.name,s.asset_type,s.engineering_class_proposal,
   s.source_nvl72_member,s.model_revision_id,s.workbook_kind,s.complete_connection,s.recorded_length,s.recorded_cable_model,
   s.proposed_a,s.proposed_b,s.endpoint_a,s.endpoint_b,s.parent_name,s.alias,s.original_label,s.rack,s.site,s.cage,
   CASE
   WHEN kind IN ('port','interface','material_summary','ip_assignment','engineering_evidence','unresolved') THEN 'other'
   WHEN kind='physical_connection' AND plane ~ ` + infraRecognitionSignal + ` THEN 'infrastructure'
   WHEN kind='physical_connection' AND plane ~ ` + gpuRecognitionSignal + ` THEN 'gpu'
   WHEN kind='physical_connection' AND source_role ~ ` + infraRecognitionSignal + ` THEN 'infrastructure'
   WHEN kind='physical_connection' AND (source_role ~ ` + gpuRecognitionSignal + ` OR role ~ ` + gpuRecognitionSignal + `) THEN 'gpu'
   WHEN kind IN ('device','component') AND (asset_type='rack_scale_system' OR source_nvl72_member='true') THEN 'gpu'
   WHEN kind IN ('device','component') AND role ~ ` + infraRecognitionSignal + ` THEN 'infrastructure'
   WHEN kind IN ('device','component') AND (role ~ ` + gpuRecognitionSignal + ` OR model ~ ` + gpuRecognitionSignal + `) THEN 'gpu'
   WHEN kind IN ('device','component') AND proposed_role_class IN ('gpu','infrastructure') THEN proposed_role_class
   WHEN kind IN ('device','component') AND proposed_roles ~ ` + infraRecognitionSignal + ` THEN 'infrastructure'
   WHEN kind IN ('device','component') AND proposed_roles ~ ` + gpuRecognitionSignal + ` THEN 'gpu'
 END direct_class
 FROM class_source s
), device_names AS MATERIALIZED (
 SELECT n.value alias,min(d.name) name,min(d.direct_class) class
 FROM class_direct d CROSS JOIN LATERAL unnest(ARRAY[d.name,d.alias,d.original_label]) n(value)
 WHERE d.kind='device' AND nullif(n.value,'') IS NOT NULL AND d.name IS NOT NULL
 GROUP BY 1 HAVING count(DISTINCT d.name)=1 AND count(DISTINCT d.direct_class)<=1
), class_participation AS MATERIALIZED (
 SELECT n.name,min(d.direct_class) class
 FROM class_direct d CROSS JOIN LATERAL unnest(ARRAY[d.endpoint_a,d.endpoint_b]) side(name)
 JOIN device_names n ON n.alias=side.name
 WHERE d.kind='physical_connection' AND d.complete_connection AND d.direct_class IN ('gpu','infrastructure')
 GROUP BY 1 HAVING count(DISTINCT d.direct_class)=1 AND min(d.direct_class)='gpu'
), class_racks AS MATERIALIZED (
 SELECT source_document_id,site,cage,rack,min(direct_class) class
 FROM class_direct WHERE kind='device' AND rack IS NOT NULL AND (site<>'' OR cage<>'')
 GROUP BY 1,2,3,4 HAVING count(DISTINCT direct_class)=1
), class_edges AS (
 SELECT d.*,coalesce(ea.class,nullif(d.proposed_a,'other')) a_class,coalesce(eb.class,nullif(d.proposed_b,'other')) b_class,
   coalesce(owner.class,p.class) owner_class,r.class rack_class,p.class participation_class
 FROM class_direct d
 LEFT JOIN device_names ea ON d.kind='physical_connection' AND ea.alias=d.endpoint_a
 LEFT JOIN device_names eb ON d.kind='physical_connection' AND eb.alias=d.endpoint_b
 LEFT JOIN device_names owner ON d.kind IN ('rack_placement','asset_assembly')
   AND owner.alias=CASE d.kind WHEN 'asset_assembly' THEN d.parent_name ELSE d.name END
 LEFT JOIN class_racks r USING (source_document_id,site,cage,rack)
 LEFT JOIN class_participation p ON p.name=CASE d.kind
   WHEN 'device' THEN d.name WHEN 'rack_placement' THEN owner.name WHEN 'asset_assembly' THEN owner.name END
), recognition_classes AS (
 SELECT candidate_id,kind,lane,workbook_kind,
   COALESCE(direct_class,CASE
     WHEN kind='physical_connection' THEN CASE WHEN a_class=b_class THEN a_class END
     WHEN kind='rack_placement' THEN COALESCE(owner_class,rack_class)
     WHEN kind='asset_assembly' THEN owner_class
     WHEN kind='device' AND asset_type='rack' THEN rack_class
   END,CASE WHEN engineering_class_proposal IN ('gpu','infrastructure') THEN engineering_class_proposal END,participation_class,'other') class
 FROM class_edges
)
`
