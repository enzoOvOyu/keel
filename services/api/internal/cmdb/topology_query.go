package cmdb

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
	api "keel/services/api/internal/platform/httpapi"
	"net/http"
	"strings"
)

// 所有来源由不可变成员 FK 选择；不重新查询当前 effective period。
// Selection/aggregation carries only identities and scalar engineering fields.
// Wide evidence and JSON are expanded after the cursor page has been selected.
// Materialize the narrow captured asset/placement/port indexes once: inlined
// endpoint joins otherwise rescan revision_member for every connection endpoint.
const topologySourcesCTE = `WITH RECURSIVE members AS NOT MATERIALIZED (
 SELECT * FROM cmdb.revision_member WHERE tenant_id=$1 AND revision_id=$2
), placements AS MATERIALIZED (
 SELECT DISTINCT ON(p.asset_id) p.period_id,p.placement_id,p.asset_id,p.rack_id,p.u_start,p.u_height,p.mounting_face,p.rack_height_u,p.rack_model_revision_id
 FROM members r JOIN cmdb.rack_placement_period p ON p.tenant_id=r.tenant_id AND p.period_id=r.placements_ref WHERE r.section='placements' AND (p.fact_state=$3 OR ($3='observed'AND p.fact_state='planned')) ORDER BY p.asset_id,(p.fact_state=$3)DESC,p.period_id
), assets AS MATERIALIZED (
 SELECT v.tenant_id,v.ci_id,v.revision asset_revision,v.display_name,v.asset_type,v.parent_asset_id,v.fact_state,
 v.attributes#>>'{reviewed_import,rack_id}' reviewed_rack_ref,
 v.attributes#>>'{reviewed_import,engineering,device.role}' reviewed_role,
 coalesce(nullif(v.attributes->>'device_role',''),v.attributes#>>'{reviewed_import,engineering,device.role}','') source_role,
 CASE WHEN lower(coalesce(nullif(v.attributes->>'device_role',''),v.attributes#>>'{reviewed_import,engineering,device.role}','')) ~ '\mleaf\M' AND lower(coalesce(nullif(v.attributes->>'device_role',''),v.attributes#>>'{reviewed_import,engineering,device.role}','')) !~ '\mspine\M' THEN 'leaf' WHEN lower(coalesce(nullif(v.attributes->>'device_role',''),v.attributes#>>'{reviewed_import,engineering,device.role}','')) ~ '\mspine\M' AND lower(coalesce(nullif(v.attributes->>'device_role',''),v.attributes#>>'{reviewed_import,engineering,device.role}','')) !~ '\mleaf\M' THEN 'spine' ELSE coalesce(nullif(v.attributes->>'device_role',''),v.attributes#>>'{reviewed_import,engineering,device.role}','') END role,b.model_revision_id
 FROM members r JOIN cmdb.asset_version v ON v.tenant_id=r.tenant_id AND v.ci_id=r.assets_ref AND v.revision=r.version_number
 LEFT JOIN members bm ON bm.section='bindings' AND bm.object_id=v.ci_id
 LEFT JOIN cmdb.model_binding_period b ON b.tenant_id=bm.tenant_id AND b.period_id=bm.bindings_ref WHERE r.section='assets' AND v.asset_type<>'cable'
)` + topologyAssemblyLocations + `, aliases AS MATERIALIZED (
 SELECT x.ci_id,x.identifier_type,x.raw_value,x.normalized_value,x.verification_state FROM members rm
 JOIN cmdb.external_ref x ON x.tenant_id=rm.tenant_id AND x.external_ref_id=rm.external_refs_ref
 WHERE rm.section='external_refs' AND x.identifier_type IN('hostname','serial_number')
)` + topologyPortIdentityCTE + `, interfaces AS NOT MATERIALIZED (
 SELECT p.period_id,p.ci_id,p.owner_asset_id,p.port_id,p.network_purpose,p.interface_kind FROM members r
 JOIN cmdb.network_interface_period p ON p.tenant_id=r.tenant_id AND p.period_id=r.interfaces_ref
 WHERE r.section='interfaces' AND p.fact_state=$3
)` + topologyPurposeIndex + `, base_links AS (
 SELECT p.tenant_id,p.period_id connection_period_id,p.connection_id,c.endpoint_a_id,c.endpoint_b_id,c.physical_port_a_id,c.physical_port_b_id,p.owner_asset_a_id,p.owner_asset_b_id,c.cable_id,c.technology,p.planning_plane,p.planning_network_group,p.planning_network_purpose,p.planning_roce_version,p.planning_fabric_id,p.planning_fabric_type,p.planning_compute_pod,p.planning_unit,p.planning_rail,
 CASE WHEN ` + topologyPlannedNetworkScopeSQL + ` WHEN ns.purpose_count>1 THEN 'multi-purpose:'||c.ci_id::text WHEN ns.network_scope IS NOT NULL THEN ns.network_scope
 WHEN lower(aa.source_role) IN('oob-leaf','oob-spine','oob switch','oob-switch') OR lower(bb.source_role) IN('oob-leaf','oob-spine','oob switch','oob-switch') THEN 'role:oob'
 WHEN c.technology<>'unknown' THEN 'technology:'||c.technology END network_scope,
 aa.display_name a_name,bb.display_name b_name,aa.asset_type a_type,bb.asset_type b_type,aa.role a_role,bb.role b_role,aa.source_role a_source_role,bb.source_role b_source_role,
 aa.reviewed_role a_reviewed_role,bb.reviewed_role b_reviewed_role,
 aa.asset_revision a_revision,bb.asset_revision b_revision,aa.model_revision_id a_model_revision_id,bb.model_revision_id b_model_revision_id,
 ap.period_id a_port_period_id,bp.period_id b_port_period_id,ap.name a_port_name,bp.name b_port_name,cp.period_id cable_period_id,
 pa.rack_id a_rack,pb.rack_id b_rack,pa.u_start a_u_start,pa.u_height a_u_height,pa.mounting_face a_face,pb.u_start b_u_start,pb.u_height b_u_height,pb.mounting_face b_face,coalesce(cp.media_type,'unknown') media,
 CASE WHEN ap.ci_id IS NULL OR bp.ci_id IS NULL THEN 'incomplete' ELSE 'complete' END integrity
 FROM members r JOIN cmdb.connection_period p ON p.tenant_id=r.tenant_id AND p.period_id=r.connections_ref
 JOIN cmdb.physical_connection c ON c.tenant_id=p.tenant_id AND c.ci_id=p.connection_id
 JOIN assets aa ON aa.ci_id=p.owner_asset_a_id JOIN assets bb ON bb.ci_id=p.owner_asset_b_id
 LEFT JOIN ports ap ON ap.ci_id=c.physical_port_a_id LEFT JOIN ports bp ON bp.ci_id=c.physical_port_b_id
 LEFT JOIN asset_locations pa ON pa.asset_id=aa.ci_id LEFT JOIN asset_locations pb ON pb.asset_id=bb.ci_id
 LEFT JOIN members cr ON cr.section='cables' AND cr.object_id=c.cable_id
 LEFT JOIN cmdb.cable_period cp ON cp.tenant_id=cr.tenant_id AND cp.period_id=cr.cables_ref
 LEFT JOIN purpose_index ia ON ia.endpoint_kind='interface' AND ia.endpoint_id=c.endpoint_a_id AND ia.owner_asset_id=p.owner_asset_a_id
 LEFT JOIN purpose_index ib ON ib.endpoint_kind='interface' AND ib.endpoint_id=c.endpoint_b_id AND ib.owner_asset_id=p.owner_asset_b_id
 LEFT JOIN purpose_index ipa ON ipa.endpoint_kind='port' AND ipa.endpoint_id=c.physical_port_a_id AND ipa.owner_asset_id=p.owner_asset_a_id
 LEFT JOIN purpose_index ipb ON ipb.endpoint_kind='port' AND ipb.endpoint_id=c.physical_port_b_id AND ipb.owner_asset_id=p.owner_asset_b_id
 LEFT JOIN LATERAL(SELECT count(DISTINCT purpose) purpose_count,CASE WHEN count(DISTINCT purpose)=1 THEN 'purpose:'||min(purpose) END network_scope FROM unnest(coalesce(ia.purposes,'{}'::text[])||coalesce(ib.purposes,'{}'::text[])||coalesce(ipa.purposes,'{}'::text[])||coalesce(ipb.purposes,'{}'::text[])) purpose) ns ON true
 WHERE r.section='connections' AND p.fact_state=$3
 AND ($4='00000000-0000-0000-0000-000000000000'::uuid OR $4 IN (aa.ci_id,bb.ci_id,pa.rack_id,pb.rack_id))
 AND ($5='' OR aa.display_name ILIKE '%'||$5||'%' OR bb.display_name ILIKE '%'||$5||'%' OR ap.name ILIKE '%'||$5||'%' OR bp.name ILIKE '%'||$5||'%' OR c.ci_id::text=$5 OR c.cable_id::text=$5 OR aa.ci_id::text=$5 OR bb.ci_id::text=$5 OR EXISTS(SELECT 1 FROM aliases x WHERE x.ci_id IN(aa.ci_id,bb.ci_id) AND (x.raw_value ILIKE '%'||$5||'%' OR x.normalized_value ILIKE '%'||$5||'%')))
) ` + topologyReviewedNetworkLinks

const topologyCTE = topologySourcesCTE + `, links AS (SELECT * FROM raw_links)`

// Preserve the public asset contract, without serializing the raw attributes a
// second time alongside source_details (the raw attributes are not wire fields).
func topologyAssetBody(alias, model, role string, summary bool) string {
	body := `jsonb_build_object('ci_id',v.ci_id,'asset_id',v.ci_id,'tenant_id',v.tenant_id,'display_name',v.display_name,'asset_type',v.asset_type,'parent_asset_id',v.parent_asset_id,'assembly_template_path',v.assembly_template_path,'device_subtype',v.device_subtype,'fact_state',v.fact_state,'lifecycle_state',v.lifecycle_state,'revision',v.revision,'provenance',v.provenance,'created_at',v.created_at,'updated_at',v.updated_at,'source_details',v.attributes->'reviewed_import','model_revision_id',MODEL_REF,'model_name',(SELECT pm.model_name FROM cmdb.model_revision mr JOIN cmdb.product_model pm ON pm.model_id=mr.model_id WHERE mr.model_revision_id=MODEL_REF),'device_role',ROLE_REF)`
	if summary {
		body = strings.ReplaceAll(body, "v.provenance", topologyFirstEvidence("v.provenance"))
		body = strings.ReplaceAll(body, "v.attributes->'reviewed_import'", "NULL")
	}
	return strings.NewReplacer("v.", alias+".", "MODEL_REF", model, "ROLE_REF", role).Replace(body)
}

const topologyPlacementBody = `CASE WHEN pp.period_id IS NULL THEN NULL ELSE to_jsonb(pp)||jsonb_build_object('recorded_to',NULL,'dimension_evaluation','not_evaluable','u_validation',CASE WHEN pp.rack_height_u IS NULL THEN 'not_evaluable' ELSE 'passed' END) END`

func topologyMemberBody(summary bool) string {
	body := `jsonb_build_object('connection',to_jsonb(c)||to_jsonb(cp)||jsonb_build_object('recorded_to',NULL,'verification_state',` + strings.ReplaceAll(connectionVerificationSQL, "p.fact_state", "cp.fact_state") + `,'endpoint_a_name',page.a_port_name,'endpoint_b_name',page.b_port_name,'asset_a_name',page.a_name,'asset_b_name',page.b_name,
 'endpoint_a_purposes',` + topologyMemberEndpointPurposes("a") + `,'endpoint_b_purposes',` + topologyMemberEndpointPurposes("b") + `),
 'cable',CASE WHEN cable.period_id IS NULL THEN NULL ELSE to_jsonb(cable)||jsonb_build_object('ci_id',cable.cable_id,'recorded_to',NULL)||jsonb_strip_nulls(jsonb_build_object('model_revision_id',cable_model.model_revision_id)) END,
 'endpoint_a',CASE WHEN ap.period_id IS NULL THEN NULL ELSE to_jsonb(ap)||jsonb_build_object('port_id',ap.ci_id,'recorded_to',NULL,'component_display_name',(SELECT display_name FROM members m WHERE m.section='components' AND m.object_id=ap.component_id LIMIT 1)) END,
 'endpoint_b',CASE WHEN bp.period_id IS NULL THEN NULL ELSE to_jsonb(bp)||jsonb_build_object('port_id',bp.ci_id,'recorded_to',NULL,'component_display_name',(SELECT display_name FROM members m WHERE m.section='components' AND m.object_id=bp.component_id LIMIT 1)) END,
 'location_a',jsonb_build_object('asset_id',page.owner_asset_a_id,'rack_id',page.a_rack,'rack_name',(SELECT display_name FROM assets WHERE ci_id=page.a_rack),'u_start',page.a_u_start,'u_height',page.a_u_height,'mounting_face',page.a_face),'location_b',jsonb_build_object('asset_id',page.owner_asset_b_id,'rack_id',page.b_rack,'rack_name',(SELECT display_name FROM assets WHERE ci_id=page.b_rack),'u_start',page.b_u_start,'u_height',page.b_u_height,'mounting_face',page.b_face),'network_scope',page.network_scope,'asset_a',` + topologyAssetBody("av", "page.a_model_revision_id", "page.a_source_role", summary) + `,'asset_b',` + topologyAssetBody("bv", "page.b_model_revision_id", "page.b_source_role", summary) + `,'integrity',page.integrity)`
	if summary {
		for _, alias := range []string{"cp", "cable", "ap", "bp"} {
			body = strings.ReplaceAll(body, "to_jsonb("+alias+")", "(to_jsonb("+alias+")||jsonb_build_object('provenance',"+topologyFirstEvidence(alias+".provenance")+"))")
		}
	}
	return body + "||jsonb_build_object('details_deferred'," + map[bool]string{true: "true", false: "false"}[summary] + ")"

}

// 只在分页后的成员上合并直接接口和物理端口关联的用途。索引已按快照及事实层筛选。
func topologyMemberEndpointPurposes(side string) string {
	return `(SELECT coalesce(jsonb_agg(DISTINCT purpose ORDER BY purpose),'[]'::jsonb)
 FROM unnest(coalesce(e` + side + `.endpoint_purposes,'{}'::text[])||coalesce(e` + side + `p.endpoint_purposes,'{}'::text[])) p(purpose))`
}

const topologyMemberJoins = ` FROM page
 JOIN cmdb.physical_connection c ON c.tenant_id=page.tenant_id AND c.ci_id=page.connection_id
 JOIN cmdb.connection_period cp ON cp.tenant_id=page.tenant_id AND cp.period_id=page.connection_period_id
 JOIN cmdb.asset_version av ON av.tenant_id=page.tenant_id AND av.ci_id=page.owner_asset_a_id AND av.revision=page.a_revision
 JOIN cmdb.asset_version bv ON bv.tenant_id=page.tenant_id AND bv.ci_id=page.owner_asset_b_id AND bv.revision=page.b_revision
 LEFT JOIN cmdb.network_port_period ap ON ap.tenant_id=page.tenant_id AND ap.period_id=page.a_port_period_id
 LEFT JOIN cmdb.network_port_period bp ON bp.tenant_id=page.tenant_id AND bp.period_id=page.b_port_period_id
 LEFT JOIN cmdb.cable_period cable ON cable.tenant_id=page.tenant_id AND cable.period_id=page.cable_period_id
 LEFT JOIN members cb ON cb.section='bindings' AND cb.object_id=cable.cable_id
 LEFT JOIN cmdb.model_binding_period cable_model ON cable_model.tenant_id=cb.tenant_id AND cable_model.period_id=cb.bindings_ref
 LEFT JOIN purpose_index ea ON ea.endpoint_kind='interface' AND ea.endpoint_id=c.endpoint_a_id AND ea.owner_asset_id=page.owner_asset_a_id
 LEFT JOIN purpose_index eb ON eb.endpoint_kind='interface' AND eb.endpoint_id=c.endpoint_b_id AND eb.owner_asset_id=page.owner_asset_b_id
 LEFT JOIN purpose_index eap ON eap.endpoint_kind='port' AND eap.endpoint_id=c.physical_port_a_id AND eap.owner_asset_id=page.owner_asset_a_id
 LEFT JOIN purpose_index ebp ON ebp.endpoint_kind='port' AND ebp.endpoint_id=c.physical_port_b_id AND ebp.owner_asset_id=page.owner_asset_b_id`

func topologyFirstEvidence(expression string) string {
	return "CASE WHEN jsonb_array_length(" + expression + ")>0 THEN jsonb_build_array(" + expression + "->0) ELSE '[]'::jsonb END"
}

const topologyModelSummaryJSON = `jsonb_build_object('model_revision_id',m.model_revision_id,'model_id',m.model_id,'variant_id',m.variant_id,'revision_label',m.revision_label,'catalog_scope',m.catalog_scope,'tenant_id',m.tenant_id,'created_at',m.created_at,'origin_project_id',m.origin_project_id,'based_on_revision_id',m.based_on_revision_id,'specification',` + modelSpecificationJSON + `,'source_evidence',coalesce((SELECT jsonb_agg(e.body) FROM (SELECT to_jsonb(e)-'evidence_id'-'model_revision_id' body FROM cmdb.model_source_evidence e WHERE model_revision_id=m.model_revision_id ORDER BY field_path,evidence_id LIMIT 1) e),'[]'))`

type topologyRead struct {
	MatrixScope   topologyMatrixScope
	Authorization string
	NetworkScope  string
	Summary       bool
	RackInventory bool
	Manifest      c.CmdbRevisionManifest
	Context       api.TopologyContext
	Args          []any
	Binding       string
	Cursor        listCursor
	Limit         int
}

func (s *Service) topologyAccess(r *http.Request) (out topologyRead, err error) {
	q := r.URL.Query()
	detail := q.Get("detail")
	if detail == "" {
		detail = "full"
	}
	if detail != "full" && detail != "summary" {
		return out, iam.Invalid
	}
	out.Summary = detail == "summary"
	stage := q.Get("stage")
	if stage == "" {
		stage = "planning"
	}
	if stage != "planning" && stage != "network_implementation" && stage != "installed" {
		return out, iam.Invalid
	}

	out.NetworkScope = q.Get("network_scope")
	if out.MatrixScope, err = topologyReadMatrixScope(r); err != nil {
		return out, err
	}

	id, e := uuid.Parse(q.Get("cmdb_revision_id"))
	if e != nil || id == uuid.Nil {
		return out, iam.Invalid
	}
	project, e := uuid.Parse(q.Get("project_id"))
	if e != nil || project == uuid.Nil {
		return out, iam.Invalid
	}
	m, e := s.revisionAccess(r, s.IAM.Pool, id, false)
	if e != nil {
		return out, e
	}
	if project != m.ProjectId {
		return out, iam.Missing
	}
	switch q.Get("scope_type") {
	case "project":
		if q.Get("deployment_id") != "" || m.DeploymentId != nil {
			return out, iam.Invalid
		}
	case "deployment":
		d, e := uuid.Parse(q.Get("deployment_id"))
		if e != nil || m.DeploymentId == nil || d != *m.DeploymentId {
			return out, iam.Missing
		}
	default:
		return out, iam.Invalid
	}
	if e = s.Projects.CheckEngineeringScope(r.Context(), s.IAM.Pool, iam.Current(r), project, m.DeploymentId, "topology.read", false); e != nil {
		return out, e
	}
	fact := q.Get("fact_state")
	if stage == "network_implementation" && q.Get("release_id") != "" {
		return out, failure(422, "DELIVERY_REFERENCE_MISMATCH", "Actual lifecycle uses fabric_delivery_id; its Planning reference is retained in the delivery")
	}
	if fact == "" {
		fact = "planned"
		if stage != "planning" {
			fact = "observed"
		}
	}
	if fact != "planned" && fact != "observed" {
		return out, iam.Invalid
	}
	if fact == "observed" && stage == "planning" {
		return out, failure(422, "STAGE_UNAVAILABLE", "Observed facts require a qualified implementation or installed producer delivery")
	}
	if stage != "planning" && fact != "observed" {
		return out, failure(422, "FACT_LAYER_MISMATCH", "Actual lifecycle requires actual facts; planning remains a separate reference")
	}
	var delivery *f.FabricDelivery
	var installed *api.ProvisionDelivery
	var working *topologyWorkingRevision
	if stage != "planning" && q.Get("fabric_delivery_id") == "" && q.Get("provision_delivery_id") == "" {
		working, e = topologyWorkingRecord(r.Context(), s.IAM.Pool, m.TenantId, id)
		if e != nil {
			return out, e
		}
	}
	if working != nil {
		if q.Get("release_id") != "" || working.count(stage) == 0 {
			return out, failure(422, "STAGE_UNAVAILABLE", "The working revision has no accepted observations for this stage")
		}
	} else if stage == "installed" {
		if q.Get("fabric_delivery_id") != "" || q.Get("release_id") != "" {
			return out, failure(422, "DELIVERY_REFERENCE_MISMATCH", "The installed lifecycle requires its own Provision delivery")
		}
		installed, e = s.topologyProvisionDelivery(r, m)
	} else {
		if q.Get("provision_delivery_id") != "" {
			return out, failure(422, "DELIVERY_REFERENCE_MISMATCH", "Provision delivery belongs to the installed lifecycle")
		}
		delivery, e = s.topologyFabricDelivery(r, m, stage == "network_implementation")
	}
	if e != nil {
		return out, e
	}
	if stage == "network_implementation" && working == nil && (delivery == nil || delivery.CmdbRevision.RevisionId != id) {
		return out, failure(422, "FABRIC_DELIVERY_SNAPSHOT_MISMATCH", "Delivery must match the exact actual snapshot")
	}

	root := uuid.Nil
	if q.Get("root_id") != "" {
		root, e = uuid.Parse(q.Get("root_id"))
		if e != nil {
			return out, iam.Invalid
		}
	}
	var reference api.CmdbRevisionRef
	b, _ := json.Marshal(m.CmdbRevision)
	if e = json.Unmarshal(b, &reference); e != nil {
		return out, e
	}
	detailLevel := api.TopologyContextDetailLevel(detail)
	out.Manifest = m
	out.Context = api.TopologyContext{DetailLevel: &detailLevel, CmdbRevision: reference, ProjectId: project, DeploymentId: m.DeploymentId, ValidAt: m.ValidAt, KnownAt: m.KnownAt, DeliveryState: "preparation", NetworkImplementation: "unavailable", Installed: "unavailable"}
	if q.Get("release_id") != "" && stage == "planning" {
		release, e := uuid.Parse(q.Get("release_id"))
		if e != nil {
			return out, iam.Invalid
		}
		if s.TopologyRelease == nil {
			return out, failure(503, "DEPENDENCY_UNAVAILABLE", "Published Release reader unavailable")
		}
		if e = s.TopologyRelease(r.Context(), *iam.Current(r), m, release); e != nil {
			return out, e
		}
		out.Context.ReleaseId = &release
		out.Context.DeliveryState = "planning"
		if fact != "planned" {
			return out, failure(422, "STAGE_UNAVAILABLE", "Actual implementation requires a qualified producer delivery")
		}
	}
	scope, e := s.scope(r, "cmdb.assets.read")
	if e != nil {
		return out, e
	}
	grants, e := s.IAM.EngineeringGrants(r.Context(), iam.Current(r), "topology.read")
	if e != nil {
		return out, e
	}
	out.Authorization = revisionHash([]any{scope.TenantGrant, json.RawMessage(scope.Grants), json.RawMessage(scope.Pending), grants})
	if e = s.topologyContext(r, &out); e != nil {
		return out, e
	}
	if e = s.setTopologyFabricContext(r, &out, delivery); e != nil {
		return out, e
	}
	if working != nil {
		setTopologyWorkingContext(&out, *working, stage)
	} else if stage == "network_implementation" {
		v := api.TopologyContextStage(stage)
		out.Context.Stage = &v
		out.Context.DeliveryState = "network_implementation"
	}
	if installed != nil {
		setTopologyProvisionContext(&out, *installed)
	}

	filter := r.URL.Query()
	for _, key := range []string{"cursor", "row_cursor", "column_cursor", "bundle_cursor"} {
		filter.Del(key)
	}
	out.Cursor, out.Binding, out.Limit, e = catalogCursor(r, "topology:v1.6.1:"+r.URL.Path+":"+out.Authorization+":"+m.CmdbRevision.SnapshotHash+":"+filter.Encode())
	if e != nil {
		return out, e
	}
	out.Args = []any{iam.Current(r).TenantID, id, fact, root, searchTerm(q.Get("q"))}
	return out, nil
}

// Publication owner reuses the same current authorization and immutable manifest read.
func (s *Service) ReadRevision(ctx context.Context, p iam.Principal, id uuid.UUID) (c.CmdbRevisionManifest, error) {
	r, _ := http.NewRequestWithContext(iam.WithPrincipal(ctx, &p), http.MethodGet, "http://internal.invalid/cmdb/revision", nil)
	return s.revisionAccess(r, s.IAM.Pool, id, false)
}
func (s *Service) topologyNodes(r *http.Request, t topologyRead, root uuid.UUID, assetType string) ([]api.TopologyNode, int, bool, *string, error) {
	args := append([]any{}, t.Args...)
	args[3] = root
	args = append(args, t.Cursor.ID, t.Limit+1, assetType, r.URL.Query().Get("unplaced") == "true", assetType == "!rack")
	modelBody := "(" + revisionJSON + ")-'state'"
	placementBody := topologyPlacementBody
	if t.Summary {
		modelBody = topologyModelSummaryJSON
		placementBody = strings.ReplaceAll(placementBody, "to_jsonb(pp)", "(to_jsonb(pp)||jsonb_build_object('provenance',"+topologyFirstEvidence("pp.provenance")+"))")
	}
	assetBody := topologyAssetBody("av", "a.model_revision_id", "a.source_role", t.Summary)
	var pageSerials, serialJoin string
	if !t.Summary {
		// 在当前页读取固定版本的身份，避免把实际序列号带回规划快照。
		pageSerials = `,
 page_serials AS (SELECT x.ci_id,count(DISTINCT x.normalized_value) n,min(x.raw_value) serial,bool_or(x.verification_state='verified') verified
 FROM aliases x JOIN page USING(ci_id) WHERE x.identifier_type='serial_number' GROUP BY x.ci_id)`
		serialJoin = " LEFT JOIN page_serials sn ON sn.ci_id=a.ci_id"
		assetBody += `||jsonb_build_object('primary_serial',CASE WHEN sn.n=1 THEN sn.serial END,
 'identity_status',CASE WHEN sn.n IS NULL THEN 'unknown' WHEN sn.n>1 THEN 'conflict' WHEN sn.verified THEN 'verified' ELSE 'unverified' END)`
	}
	var deliveryScope, workingDevices string
	if t.Context.ProvisionDelivery != nil && assetType != "rack" {
		args = append(args, t.Context.ProvisionDelivery.AssetIds)
		deliveryScope = " AND a.ci_id=ANY($11::uuid[])"
		if t.RackInventory {
			deliveryScope = ` AND (a.ci_id=ANY($11::uuid[]) OR (a.asset_type='rack_scale_system' AND EXISTS (
 SELECT 1 FROM assets tray WHERE tray.parent_asset_id=a.ci_id AND tray.ci_id=ANY($11::uuid[])
)))`
		}
	}
	if t.Context.WorkingView != nil && *t.Context.Stage == "installed" && assetType != "rack" {
		workingDevices = `, working_install_devices AS MATERIALIZED (
 SELECT DISTINCT coalesce(b.source_object_id,o.ci_id::text) asset_id
 FROM members rm JOIN cmdb.fact_observation o ON o.tenant_id=rm.tenant_id AND o.observation_id=rm.observations_ref
 JOIN cmdb.observation_batch b ON b.tenant_id=o.tenant_id AND b.batch_id=o.batch_id
 JOIN cmdb.observation_producer p ON p.tenant_id=b.tenant_id AND p.producer_id=b.producer_id
 JOIN cmdb.revision rev ON rev.tenant_id=p.tenant_id AND rev.revision_id=$2
 WHERE rm.section='observations' AND p.source_system='provision' AND o.status='accepted'
 AND o.fact_state IN ('observed','verified')
 AND p.project_id=rev.project_id AND p.deployment_id IS NOT DISTINCT FROM rev.deployment_id
)`
		deliveryScope = " AND a.ci_id::text IN(SELECT asset_id FROM working_install_devices)"
		if t.RackInventory {
			deliveryScope = ` AND (a.ci_id::text IN(SELECT asset_id FROM working_install_devices) OR
 (a.asset_type='rack_scale_system' AND EXISTS(SELECT 1 FROM assets tray
 JOIN working_install_devices observed ON observed.asset_id=tray.ci_id::text WHERE tray.parent_asset_id=a.ci_id)))`
		}
	}
	if t.Summary && t.RackInventory {
		switch assetType {
		case "rack":
			assetBody = strings.Replace(assetBody, "'source_details',NULL", "'source_details',"+topologyRackPowerDetails, 1)
		case "!rack":
			assetBody = strings.Replace(assetBody, "'source_details',NULL", "'source_details',"+topologyReviewedRackDetails, 1)
		}
	}
	// Count IDs before materializing model evidence; template expansion is limited to this page.
	query := topologyQueryCTE(t) + workingDevices + `, eligible AS MATERIALIZED (SELECT a.ci_id FROM assets a LEFT JOIN asset_locations p ON p.asset_id=a.ci_id
 WHERE a.asset_type<>'cable' AND (` + topologyNetworkAssetPredicate(t.NetworkScope, "a", true) + `) AND ($4='00000000-0000-0000-0000-000000000000'::uuid OR a.ci_id=$4 OR p.rack_id=$4) AND ($5='' OR a.display_name ILIKE '%'||$5||'%' OR a.ci_id::text=$5 OR EXISTS(SELECT 1 FROM aliases x WHERE x.ci_id=a.ci_id AND (x.raw_value ILIKE '%'||$5||'%' OR x.normalized_value ILIKE '%'||$5||'%')) OR ($8='rack' AND a.ci_id IN(SELECT pl.rack_id FROM asset_locations pl JOIN assets child ON child.ci_id=pl.asset_id LEFT JOIN cmdb.model_revision mr ON mr.model_revision_id=child.model_revision_id LEFT JOIN cmdb.product_model model ON model.model_id=mr.model_id WHERE child.display_name ILIKE '%'||$5||'%' OR child.ci_id::text=$5 OR model.model_name ILIKE '%'||$5||'%' OR EXISTS(SELECT 1 FROM aliases x WHERE x.ci_id=child.ci_id AND (x.raw_value ILIKE '%'||$5||'%' OR x.normalized_value ILIKE '%'||$5||'%'))))) AND ($8='' OR $8='!rack' OR a.asset_type=$8) AND (NOT $10 OR a.asset_type<>'rack') AND (NOT $9 OR (p.rack_id IS NULL AND a.asset_type<>'rack'))` + deliveryScope + `),
 page AS MATERIALIZED (SELECT ci_id FROM eligible WHERE ci_id>$6 ORDER BY ci_id LIMIT $7)` + pageSerials + `,
 page_ports AS (SELECT p.owner_asset_id,count(*)::integer n FROM ports p JOIN page ON page.ci_id=p.owner_asset_id GROUP BY p.owner_asset_id),
 page_hardware AS (SELECT p.root_asset_id,h.component_type,count(DISTINCT p.ci_id)::integer n FROM members rm JOIN cmdb.hardware_component_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.components_ref JOIN cmdb.hardware_component h ON h.tenant_id=p.tenant_id AND h.ci_id=p.ci_id JOIN page ON page.ci_id=p.root_asset_id WHERE rm.section='components' AND ($3<>'observed' OR p.fact_state IN('observed','verified')) GROUP BY p.root_asset_id,h.component_type),
 page_models AS MATERIALIZED (SELECT m.model_revision_id,` + modelBody + ` body,
 (SELECT sum(t.quantity) FROM cmdb.component_template t WHERE t.model_revision_id=m.model_revision_id AND t.component_type='gpu') gpu_count
 FROM cmdb.model_revision m JOIN members mr ON mr.section='models' AND mr.models_ref=m.model_revision_id
 WHERE m.model_revision_id IN(SELECT a.model_revision_id FROM page JOIN assets a USING(ci_id)))
 SELECT (SELECT count(*) FROM eligible),coalesce((SELECT jsonb_agg(jsonb_build_object('asset',` + assetBody + `,'placement',` + placementBody + `,'expected_gpu_count',coalesce(pm.gpu_count,tray.gpu_quantity),'port_count',coalesce((SELECT n FROM page_ports pc WHERE pc.owner_asset_id=a.ci_id),0),'component_counts',coalesce((SELECT jsonb_agg(jsonb_build_object('component_type',component_type,'count',n) ORDER BY component_type) FROM page_hardware hc WHERE hc.root_asset_id=a.ci_id),'[]'),'model',pm.body,'details_deferred',` + map[bool]string{true: "true", false: "false"}[t.Summary] + `) ORDER BY a.ci_id)
 FROM page JOIN assets a USING(ci_id)
 JOIN cmdb.asset_version av ON av.tenant_id=a.tenant_id AND av.ci_id=a.ci_id AND av.revision=a.asset_revision
 LEFT JOIN asset_locations p ON p.asset_id=a.ci_id
 LEFT JOIN cmdb.rack_placement_period pp ON pp.tenant_id=a.tenant_id AND pp.period_id=p.period_id
 LEFT JOIN page_models pm ON pm.model_revision_id=a.model_revision_id
 LEFT JOIN LATERAL (
  SELECT ` + assemblyMemberGPUQuantity + ` AS gpu_quantity
  FROM assets inherited JOIN cmdb.assembly_template assembly ON assembly.model_revision_id=inherited.model_revision_id
   AND assembly.asset_type='compute_tray'
   AND (av.assembly_template_path=assembly.template_path OR starts_with(av.assembly_template_path,assembly.template_path||'/'))
  ` + assemblyMemberGPUJoins + `
  WHERE a.asset_type='compute_tray' AND inherited.asset_type='rack_scale_system' AND inherited.ci_id=a.parent_asset_id
  ORDER BY length(assembly.template_path) DESC LIMIT 1
 ) tray ON a.model_revision_id IS NULL` + serialJoin + `),'[]'::jsonb)`
	var raw []byte
	var total int
	if e := s.readTopologyProjection(r.Context(), query, args, &total, &raw); e != nil {
		return nil, 0, false, nil, e
	}
	items := []api.TopologyNode{}
	if e := json.Unmarshal(raw, &items); e != nil {
		return nil, 0, false, nil, e
	}
	more := len(items) > t.Limit
	if more {
		items = items[:t.Limit]
	}
	var next *string
	if more {
		next = nextCatalogCursor(t.Binding, "", items[len(items)-1].Asset.AssetId)
	}
	return items, total, more, next, nil
}
func (s *Service) topologySubgraph(w http.ResponseWriter, r *http.Request) error {
	t, e := s.topologyAccess(r)
	if e != nil {
		return e
	}
	if view := r.URL.Query().Get("view"); view != "" && view != "assets" {
		return s.topologyProjection(w, r, t, view)
	}
	items, total, more, next, e := s.topologyNodes(r, t, t.Args[3].(uuid.UUID), r.URL.Query().Get("asset_type"))
	if e != nil {
		return e
	}
	iam.JSON(w, 200, api.TopologySubgraph{Context: t.Context, Nodes: items, Coverage: api.TopologyCoverage{Total: total, Included: total, Partial: more}, HasMore: more, NextCursor: next})
	return nil
}

type topologyMemberRef struct {
	Binding, Axes, Row, Column, Media, Network, Technology, View, Group, GroupBy, Relationship string
	Excluded                                                                                   bool
	Scope                                                                                      bool   `json:",omitempty"`
	PlaneGroup, Plane                                                                          string `json:",omitempty"`
	CrossUnit                                                                                  bool   `json:",omitempty"`
	AtlasPod, AtlasRail, AtlasUnit                                                             string `json:",omitempty"`
}

func topologyMemberBinding(r *http.Request, t topologyRead) string {
	binding := []any{iam.Current(r).TenantID, iam.Current(r).UserID, t.Context.ProjectId, t.Context.DeploymentId, t.Context.CmdbRevision.SnapshotHash, t.Context.ReleaseId, t.Args[2], t.Args[3], r.URL.Query().Get("q"), t.Authorization, t.NetworkScope, "topology.v1.6.1"}
	if t.MatrixScope.active() {
		binding = append(binding, t.MatrixScope)
	}
	if t.Context.ProvisionDelivery != nil {
		binding = append(binding, "installed", t.Context.ProvisionDelivery.DeliveryId)
	}
	return revisionHash(binding)
}
func memberRef(r *http.Request, t topologyRead, axes, row, col, media string) string {
	b, _ := json.Marshal(topologyMemberRef{Binding: topologyMemberBinding(r, t), Axes: axes, Row: row, Column: col, Media: media})
	return base64.RawURLEncoding.EncodeToString(b)
}
func topologyMatrixSQL(axes string) (string, error) {
	return topologyMatrixMembersSQL(topologyRead{}, axes, "links")
}

func topologyMatrixMembersSQL(t topologyRead, axes, source string) (string, error) {
	if topologyEngineeringAxes(axes) {
		return topologyEngineeringMatrixSQL(t, axes) + `, matrix_members AS MATERIALIZED (SELECT l.*,d.row_id,d.column_id,d.row_label,d.column_label,d.row_owner,d.column_owner FROM (SELECT DISTINCT * FROM matrix_dimensions) d JOIN matrix_scope l USING(connection_id))`, nil
	}
	left, right, valid := `least(physical_port_a_id,physical_port_b_id)`, `greatest(physical_port_a_id,physical_port_b_id)`, `true`
	switch axes {
	case "server_switch", "server_leaf", "rack_leaf":
		left = `CASE WHEN a_type IN('server','compute_tray') THEN owner_asset_a_id ELSE owner_asset_b_id END`
		right = `CASE WHEN a_type IN('server','compute_tray') THEN owner_asset_b_id ELSE owner_asset_a_id END`
		valid = `((a_type IN('server','compute_tray') AND b_type='switch') OR (b_type IN('server','compute_tray') AND a_type='switch'))`
		if axes == "rack_leaf" || axes == "server_leaf" {
			if axes == "rack_leaf" {
				left = `CASE WHEN a_type IN('server','compute_tray') THEN a_rack ELSE b_rack END`
			}
			valid += ` AND ((a_type='switch' AND a_role='leaf') OR (b_type='switch' AND b_role='leaf'))`
		}
	case "leaf_spine":
		left = `CASE WHEN a_role='leaf' THEN owner_asset_a_id ELSE owner_asset_b_id END`
		right = `CASE WHEN a_role='leaf' THEN owner_asset_b_id ELSE owner_asset_a_id END`
		valid = `((a_role='leaf' AND b_role='spine') OR (a_role='spine' AND b_role='leaf'))`
	case "port_pair":
	default:
		return "", iam.Invalid
	}
	return `, matrix_members AS (SELECT *,` + left + ` row_id,` + right + ` column_id FROM ` + source + ` WHERE integrity='complete' AND ` + valid + `)`, nil
}
func (s *Service) topologyMatrix(w http.ResponseWriter, r *http.Request) error {
	t, e := s.topologyAccess(r)
	if e != nil {
		return e
	}
	axes := r.URL.Query().Get("axes")
	if axes == "" {
		axes = "rack_leaf"
	}
	if topologyPathAxes(axes) && t.MatrixScope.Unit == uuid.Nil && t.Args[3] == uuid.Nil {
		return failure(422, "MATRIX_PATH_SCOPE_REQUIRED", "Select a compute unit or an endpoint scope to review GPU paths")
	}
	base, source := topologyMatrixLinkSource(t, topologyEngineeringAxes(axes), topologyPathAxes(axes))
	extra, e := topologyMatrixMembersSQL(t, axes, source)
	if e != nil {
		return e
	}
	if topologyEngineeringAxes(axes) || t.MatrixScope.active() || r.URL.Query().Has("row_limit") || r.URL.Query().Has("column_limit") || r.URL.Query().Has("row_cursor") || r.URL.Query().Has("column_cursor") {
		return s.topologyMatrixWindow(w, r, t, axes, base, source, extra)
	}
	args := append(t.Args, t.Cursor.Key, t.Limit+1)
	query := topologyQueryCTE(t) + extra + `, cells AS (SELECT row_id,column_id,media,count(*) n,row_id::text||':'||column_id::text||':'||media key FROM matrix_members WHERE row_id IS NOT NULL AND column_id IS NOT NULL GROUP BY row_id,column_id,media), page AS (SELECT * FROM cells WHERE key>$6 ORDER BY key LIMIT $7),
 integrity_counts AS (SELECT count(*) total,count(*) FILTER (WHERE integrity='incomplete') incomplete FROM links)
 SELECT total,incomplete,(SELECT coalesce(sum(n),0) FROM cells),coalesce((SELECT jsonb_agg(jsonb_build_object('row_id',row_id,'column_id',column_id,'row_label',coalesce((SELECT display_name FROM assets WHERE ci_id=row_id),(SELECT name FROM ports WHERE ci_id=row_id),'Unknown'),'column_label',coalesce((SELECT display_name FROM assets WHERE ci_id=column_id),(SELECT name FROM ports WHERE ci_id=column_id),'Unknown'),'media_type',media,'fact_state',$3,'connection_count',n,'member_query_ref',key) ORDER BY key) FROM page),'[]'::jsonb) FROM integrity_counts`
	var raw []byte
	var total, incomplete, included int
	if e = s.IAM.Pool.QueryRow(r.Context(), query, args...).Scan(&total, &incomplete, &included, &raw); e != nil {
		return e
	}
	items := []api.TopologyMatrixCell{}
	if e = json.Unmarshal(raw, &items); e != nil {
		return e
	}
	more := len(items) > t.Limit
	if more {
		items = items[:t.Limit]
	}
	var next *string
	if more {
		next = nextCatalogCursor(t.Binding, items[len(items)-1].MemberQueryRef, uuid.Nil)
	}
	for i := range items {
		v := &items[i]
		v.MemberQueryRef = memberRef(r, t, axes, v.RowId.String(), v.ColumnId.String(), v.MediaType)
	}
	excludedRef := topologyEncodeMember(topologyMemberRef{Binding: topologyMemberBinding(r, t), Axes: axes, Excluded: true})
	iam.JSON(w, 200, api.TopologyMatrix{IncompleteCount: &incomplete, ExcludedMemberQueryRef: &excludedRef, Context: t.Context, Cells: items, Coverage: api.TopologyCoverage{Total: total, Included: included, Excluded: total - included, Partial: more}, HasMore: more, NextCursor: next})
	return nil
}
func topologyIntegrityFilter(status string) (string, error) {
	switch status {
	case "", "all":
		return "", nil
	case "complete", "incomplete":
		return " AND integrity=" + topologyLiteral(status), nil
	default:
		return "", iam.Invalid
	}
}

func topologyMemberSelection(r *http.Request, t topologyRead, port, asset, candidate uuid.UUID, passivePath ...string) (string, []any, error) {
	q := r.URL.Query()
	args := append([]any{}, t.Args...)
	args = append(args, t.Cursor.ID, t.Limit+1, port, asset, candidate)
	base, source := topologyMatrixLinkSource(t, false, false)
	extra, suffix := "", ""
	engineering := t.MatrixScope.active()
	if token := q.Get("member_query_ref"); token != "" {
		raw, e := base64.RawURLEncoding.DecodeString(token)
		var ref topologyMemberRef
		if e != nil || json.Unmarshal(raw, &ref) != nil || ref.Binding != topologyMemberBinding(r, t) {
			return "", nil, failure(409, "MEMBER_SCOPE_MISMATCH", "Member query belongs to a different scope or revision")
		}
		if ref.View == "network_atlas" {
			return topologyAtlasMembers(r, t, ref, port, asset, candidate)
		}
		if ref.Excluded && (ref.View != "" || ref.Row != "" || ref.Column != "" || ref.Media != "" || ref.Network != "" || ref.Technology != "" || ref.Group != "" || ref.GroupBy != "" || ref.Relationship != "") {
			return "", nil, iam.Invalid
		}

		if ref.View == "global" || ref.View == "network" {
			return overviewBundleSelection(r, t, ref, port, asset, candidate)
		}
		if ref.View != "" {
			return topologyBundleSelection(r, t, ref, port, asset, candidate)
		}
		if ref.Scope {
			base, source = topologyMatrixLinkSource(t, true, topologyPathAxes(ref.Axes))
			engineering = true
			if ref.Plane != "" {
				suffix = " AND matrix_group=" + topologyLiteral(ref.PlaneGroup) + " AND matrix_plane=" + topologyLiteral(ref.Plane)
			}
			if ref.CrossUnit {
				suffix += " AND cross_unit"
			}
		} else {
			engineering = engineering || topologyEngineeringAxes(ref.Axes)
			if topologyPathAxes(ref.Axes) && t.MatrixScope.Unit == uuid.Nil && t.Args[3] == uuid.Nil {
				return "", nil, iam.Invalid
			}
			base, source = topologyMatrixLinkSource(t, engineering, topologyPathAxes(ref.Axes))
			extra, e = topologyMatrixMembersSQL(t, ref.Axes, source)
			if e != nil {
				return "", nil, e
			}
			if ref.Excluded {
				suffix = ` AND NOT EXISTS(SELECT 1 FROM matrix_members m WHERE m.connection_id=` + source + `.connection_id AND m.row_id IS NOT NULL AND m.column_id IS NOT NULL)`
			} else {
				source = "matrix_members"
				row, e1 := uuid.Parse(ref.Row)
				col, e2 := uuid.Parse(ref.Column)
				if e1 != nil || e2 != nil {
					return "", nil, iam.Invalid
				}
				args = append(args, row, col)
				suffix = ` AND row_id=$11 AND column_id=$12`
				if !topologyEngineeringAxes(ref.Axes) {
					args = append(args, ref.Media)
					suffix += " AND media=$13"
				}
				if ref.Network != "" {
					suffix += " AND coalesce(network_scope,'unclassified')=" + topologyLiteral(ref.Network)
				}
				if ref.Technology != "" {
					suffix += " AND technology=" + topologyLiteral(ref.Technology)
				}
			}
		}
	}
	if q.Get("view") == "atlas_neighbors" {
		return topologyAtlasNeighbors(r, t, port, asset, candidate)
	}

	integrity, err := topologyIntegrityFilter(q.Get("status"))
	if err != nil {
		return "", nil, err
	}
	suffix += integrity
	cte := base
	predicate := ""
	if port != uuid.Nil {
		predicate += " AND " + topologyLiteral(port.String()) + "::uuid IN(c.physical_port_a_id,c.physical_port_b_id,c.endpoint_a_id,c.endpoint_b_id)"
	}
	if asset != uuid.Nil {
		predicate += " AND " + topologyLiteral(asset.String()) + "::uuid IN(p.owner_asset_a_id,p.owner_asset_b_id)"
	}
	if candidate != uuid.Nil {
		predicate += " AND p.connection_id=" + topologyLiteral(candidate.String()) + "::uuid"
	}
	if cable, err := queryUUID(r, "cable_id"); err != nil {
		return "", nil, err
	} else if cable != uuid.Nil {
		predicate += " AND c.cable_id=" + topologyLiteral(cable.String()) + "::uuid"
	}

	if len(passivePath) > 0 {
		args = append(args, passivePath[0])
		filter := fmt.Sprintf("p.planning_optical_assembly#>>'{passive_path,path_key}'=$%d", len(args))
		if engineering {
			suffix += " AND EXISTS (SELECT 1 FROM cmdb.connection_period p WHERE p.tenant_id=" + source + ".tenant_id AND p.period_id=" + source + ".connection_period_id AND " + filter + ")"
		} else {
			predicate += " AND " + filter
		}
	}
	if !engineering {
		cte = strings.Replace(cte, "WHERE r.section='connections' AND p.fact_state=$3", "WHERE r.section='connections' AND p.fact_state=$3"+predicate, 1)
	} else if cable := q.Get("cable_id"); cable != "" {
		suffix += " AND cable_id=" + topologyLiteral(cable) + "::uuid"
	}
	return cte + extra + `, eligible AS MATERIALIZED (SELECT * FROM ` + source + ` WHERE ($8='00000000-0000-0000-0000-000000000000'::uuid OR $8 IN (physical_port_a_id,physical_port_b_id,endpoint_a_id,endpoint_b_id)) AND ($9='00000000-0000-0000-0000-000000000000'::uuid OR $9 IN(owner_asset_a_id,owner_asset_b_id)) AND ($10='00000000-0000-0000-0000-000000000000'::uuid OR connection_id=$10)` + suffix + ` )`, args, nil
}
func (s *Service) topologyMembers(r *http.Request, t topologyRead, port, asset, candidate uuid.UUID, passivePath ...string) ([]api.TopologyConnectionMember, int, bool, *string, error) {
	selection, args, err := topologyMemberSelection(r, t, port, asset, candidate, passivePath...)
	if err != nil {
		return nil, 0, false, nil, err
	}
	query := selection + `, page AS MATERIALIZED(SELECT * FROM eligible WHERE connection_id>$6 ORDER BY connection_id LIMIT $7)
 SELECT (SELECT count(*) FROM eligible),coalesce((SELECT jsonb_agg(` + topologyMemberBody(t.Summary) + ` ORDER BY page.connection_id)` + topologyMemberJoins + `),'[]'::jsonb)`
	var raw []byte
	var total int
	err = s.readTopologyProjection(r.Context(), query, args, &total, &raw)
	if err != nil {
		return nil, 0, false, nil, err
	}
	items := []api.TopologyConnectionMember{}
	if e := json.Unmarshal(raw, &items); e != nil {
		return nil, 0, false, nil, e
	}
	more := len(items) > t.Limit
	if more {
		items = items[:t.Limit]
	}
	var next *string
	if more {
		next = nextCatalogCursor(t.Binding, "", items[len(items)-1].Connection.ConnectionId)
	}
	return items, total, more, next, nil
}
func queryUUID(r *http.Request, key string) (uuid.UUID, error) {
	if r.URL.Query().Get(key) == "" {
		return uuid.Nil, nil
	}
	id, e := uuid.Parse(r.URL.Query().Get(key))
	if e != nil {
		return id, iam.Invalid
	}
	return id, nil
}
func (s *Service) topologyConnections(w http.ResponseWriter, r *http.Request) error {
	t, e := s.topologyAccess(r)
	if e != nil {
		return e
	}
	port, e := queryUUID(r, "port_id")
	if e != nil {
		return e
	}
	asset, e := queryUUID(r, "asset_id")
	if e != nil {
		return e
	}
	if r.URL.Query().Get("view") == "atlas_peers" {
		return s.topologyAtlasPeers(w, r, t, asset)
	}
	if r.URL.Query().Get("view") == "nvl72" {
		return s.topologyNvl72Connections(w, r, t, asset)
	}
	if r.URL.Query().Get("view") == "ports" {
		return s.topologyPorts(w, r, t, asset)
	}
	connection, e := queryUUID(r, "connection_id")
	if e != nil {
		return e
	}
	if r.URL.Query().Get("view") == "biofabric" {
		return s.topologyBioFabric(w, r, t, port, asset, connection)
	}
	if r.URL.Query().Get("view") == "cables" {
		return s.topologyCableWindow(w, r, t, port, asset, connection)
	}
	items, total, more, next, e := s.topologyMembers(r, t, port, asset, connection)
	if e != nil {
		return e
	}
	iam.JSON(w, 200, api.TopologyConnections{Context: t.Context, Items: items, Coverage: api.TopologyCoverage{Total: total, Included: total, Partial: more}, HasMore: more, NextCursor: next})
	return nil
}
func (s *Service) topologyTrace(w http.ResponseWriter, r *http.Request) error {
	var in api.TopologyTraceJSONBody
	if e := iam.Decode(r, &in); e != nil {
		return e
	}
	if in.FromPortId == uuid.Nil {
		return iam.Invalid
	}
	q := r.URL.Query()
	q.Set("from_port_id", in.FromPortId.String())
	q.Set("mode", string(in.Mode))
	if in.CandidateConnectionId != nil {
		q.Set("candidate_connection_id", in.CandidateConnectionId.String())
	}
	r.URL.RawQuery = q.Encode()
	t, e := s.topologyAccess(r)
	if e != nil {
		return e
	}
	if in.Mode == "logical" {
		return failure(422, "UNSUPPORTED", "Logical trace requires scoped forwarding evidence")
	}
	if in.Mode != "physical" {
		return iam.Invalid
	}
	var originRaw []byte
	originPort := "to_jsonb(pp)"
	if t.Summary {
		originPort += "||jsonb_build_object('provenance'," + topologyFirstEvidence("pp.provenance") + ")"
	}
	originSQL := topologyQueryCTE(t) + ` SELECT jsonb_build_object('port',` + originPort + `||jsonb_build_object('port_id',pp.ci_id,'recorded_to',NULL),'asset',` + topologyAssetBody("av", "a.model_revision_id", "a.source_role", t.Summary) + `,'location',jsonb_build_object('asset_id',a.ci_id,'rack_id',pl.rack_id,'rack_name',ra.display_name,'u_start',pl.u_start,'u_height',pl.u_height,'mounting_face',pl.mounting_face))
 FROM ports p JOIN assets a ON a.ci_id=p.owner_asset_id JOIN cmdb.network_port_period pp ON pp.tenant_id=$1 AND pp.period_id=p.period_id JOIN cmdb.asset_version av ON av.tenant_id=$1 AND av.ci_id=a.ci_id AND av.revision=a.asset_revision LEFT JOIN asset_locations pl ON pl.asset_id=a.ci_id LEFT JOIN assets ra ON ra.ci_id=pl.rack_id
 WHERE p.ci_id=$6 AND ($4='00000000-0000-0000-0000-000000000000'::uuid OR $4 IN(a.ci_id,pl.rack_id))`
	originArgs := append(append([]any{}, t.Args...), in.FromPortId)
	if e := s.readTopologyProjection(r.Context(), originSQL, originArgs, &originRaw); e != nil {
		if e == pgx.ErrNoRows {
			return iam.Missing
		}
		return e
	}
	var origin api.TopologyTraceOrigin
	if e := json.Unmarshal(originRaw, &origin); e != nil {
		return e
	}
	candidate := uuid.Nil
	if in.CandidateConnectionId != nil {
		candidate = *in.CandidateConnectionId
	}
	items, total, more, next, e := s.topologyMembers(r, t, in.FromPortId, uuid.Nil, candidate)
	if e != nil {
		return e
	}
	reason := api.TopologyTraceReason("endpoint_boundary")
	if total == 0 {
		reason = "no_record"
	} else if total > 1 {
		reason = "select_connection"
	} else if len(items) > 0 && items[0].Integrity == "incomplete" {
		reason = "missing_endpoint"
	}
	if reason == "endpoint_boundary" && len(items) == 1 && t.Cursor.ID == uuid.Nil {
		first := items[0]
		if first.Connection.FactState == "planned" && first.Connection.PlanningOpticalAssembly != nil && first.Connection.PlanningOpticalAssembly.PassivePath != nil {
			path, err := s.topologyTraceOpticalPath(r, t, first, in.FromPortId)
			if err != nil {
				return err
			}
			if len(path) > 0 {
				items, total, more, next = path, len(path), false, nil
			}
		}
	}
	iam.JSON(w, 200, api.TopologyTrace{Context: t.Context, Items: items, Coverage: api.TopologyCoverage{Total: total, Included: total, Partial: more}, HasMore: more, NextCursor: next, Reason: reason, Origin: &origin})
	return nil
}
func (s *Service) topologyRack(w http.ResponseWriter, r *http.Request) error {
	t, e := s.topologyAccess(r)
	if e != nil {
		return e
	}
	id, e := nonzeroID(r, "rack_id")
	if e != nil {
		return e
	}
	t.RackInventory = true
	rootRead := t
	rootRead.Cursor = listCursor{}
	rootRead.Limit = 1
	rootRead.Args = append([]any{}, t.Args...)
	rootRead.Args[4] = ""
	roots, _, _, _, e := s.topologyNodes(r, rootRead, id, "rack")
	if e != nil {
		return e
	}
	if len(roots) != 1 {
		return iam.Missing
	}
	view := r.URL.Query().Get("view")
	if view == "" {
		view = "placements"
	}
	devices := []api.TopologyNode{}
	var total, visible int
	var more bool
	var next *string
	var mapping *api.TopologyRackMapping
	unit := "asset"
	if view == "placements" {
		devices, total, more, next, e = s.topologyNodes(r, t, id, "!rack")
		visible = len(devices)
	} else {
		mapping, total, visible, more, next, e = s.topologyRackMapping(r, t, id, view)
		unit = map[string]string{"components": "component", "expected_components": "expectation", "slots": "slot", "realizations": "realization"}[view]
	}
	if e != nil {
		return e
	}
	summaries, e := s.topologyRackSummaries(r, t, []uuid.UUID{id})
	if e != nil {
		return e
	}
	if len(summaries) != 1 {
		return iam.Missing
	}
	summary := summaries[0]
	free, e := s.topologyRackFree(r, t, id, summary.RackHeightU)
	if e != nil {
		return e
	}
	gaps := []api.TopologyRequirementGap{{RequirementIds: []string{"R07"}, Kind: "projection_unavailable", ObjectId: &id, AffectedViews: []api.TopologyRequirementGapAffectedViews{"racks"}, AffectedCapability: "actual_power_connections", Message: "Actual PDU feed and PowerConnection projection has no canonical captured source; model rated power remains available", Action: "implementation", Count: 1}}
	if summary.ModelRevisionId != nil && roots[0].Asset.ModelRevisionId != nil && *summary.ModelRevisionId != *roots[0].Asset.ModelRevisionId {
		gaps = append(gaps, api.TopologyRequirementGap{RequirementIds: []string{"R02", "R03"}, Kind: "source_conflict", ObjectId: &id, AffectedViews: []api.TopologyRequirementGapAffectedViews{"racks"}, AffectedCapability: "rack_geometry", Message: "Captured placement uses an earlier rack model; geometry uses the placement source", Action: "review", Count: 1})
	}
	iam.JSON(w, 200, api.TopologyRack{Context: t.Context, Rack: roots[0], Devices: devices, Coverage: topologyCoverage(total, total, visible, unit, more), Mapping: mapping, HasMore: more, NextCursor: next, OccupiedU: summary.OccupiedU, PowerConnectionState: "unavailable", Summary: &summary, FreeUIntervals: &free, Gaps: &gaps})
	return nil
}
