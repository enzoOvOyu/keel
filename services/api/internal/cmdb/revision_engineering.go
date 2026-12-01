package cmdb

import (
	"encoding/json"
	"github.com/google/uuid"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"net/http"
	"strconv"
	"strings"
)

type revisionProjection struct{ section, join, body string }

// 仅使用明确的成员 FK；不按当前 effective period 重新计算历史快照。
var revisionEngineeringQueries = map[string]revisionProjection{
	"components":          {"components", `JOIN cmdb.hardware_component_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.components_ref JOIN cmdb.hardware_component h ON h.tenant_id=p.tenant_id AND h.ci_id=p.ci_id`, `jsonb_build_object('ci_id',p.ci_id,'component_id',p.ci_id,'parent_ci_id',p.parent_ci_id,'component_type',h.component_type,'display_name',rm.display_name,'model_revision_id',p.model_revision_id,'slot_id',p.slot_id,'fact_state',p.fact_state,'provenance',p.provenance)`},
	"realizations":        {"realizations", `JOIN cmdb.component_realization_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.realizations_ref`, `to_jsonb(p)||jsonb_build_object('recorded_to',NULL)`},
	"interfaces":          {"interfaces", `JOIN cmdb.network_interface_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.interfaces_ref`, `to_jsonb(p)||jsonb_build_object('interface_id',p.ci_id,'mac_address',p.mac_address::text,'recorded_to',NULL)`},
	"ports":               {"ports", `JOIN cmdb.network_port_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.ports_ref`, `to_jsonb(p)||jsonb_build_object('port_id',p.ci_id,'recorded_to',NULL)`},
	"placements":          {"placements", `JOIN cmdb.rack_placement_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.placements_ref`, `to_jsonb(p)||jsonb_build_object('recorded_to',NULL,'dimension_evaluation','not_evaluable','u_validation',CASE WHEN p.rack_height_u IS NULL THEN 'not_evaluable' ELSE 'passed' END)`},
	"cables":              {"cables", `JOIN cmdb.cable_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.cables_ref`, `to_jsonb(p)||jsonb_build_object('ci_id',p.cable_id,'recorded_to',NULL)`},
	"connections":         {"connections", `JOIN cmdb.connection_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.connections_ref JOIN cmdb.physical_connection c ON c.tenant_id=p.tenant_id AND c.ci_id=p.connection_id`, `to_jsonb(c)||(to_jsonb(p)-ARRAY['planning_network_group','planning_plane','planning_rail','planning_bond_id','planning_bond_owner_id','planning_bond_member_count','planning_unit','planning_compute_pod','planning_line_rate_bps','planning_endpoint_a_affinity','planning_network_purpose','planning_fabric_id','planning_fabric_type','planning_optical_assembly','planning_roce_version'])||` + connectionPlanningJSON + `||jsonb_build_object('recorded_to',NULL,'verification_state',` + connectionVerificationSQL + `)`},
	"relationships":       {"hardware_relations", `JOIN cmdb.hardware_relation_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.hardware_relations_ref`, `to_jsonb(p)||jsonb_build_object('relationship_type',p.relation_type,'attributes',jsonb_build_object('technology',p.technology,'bandwidth_bps',p.bandwidth_bps),'recorded_to',NULL)`},
	"slots":               {"slots", `JOIN cmdb.hardware_slot p ON p.tenant_id=rm.tenant_id AND p.ci_id=rm.slots_ref`, `to_jsonb(p)||jsonb_build_object('parent_asset_id',p.root_asset_id,'capacity',1)`},
	"expected_components": {"expected_components", `JOIN cmdb.expected_component p ON p.tenant_id=rm.tenant_id AND p.expectation_id=rm.expected_components_ref JOIN cmdb.component_template t ON t.model_revision_id=p.model_revision_id AND t.template_path=p.template_path CROSS JOIN LATERAL(SELECT count(*) n FROM cmdb.revision_member rr JOIN cmdb.component_realization_period cr ON cr.tenant_id=rr.tenant_id AND cr.period_id=rr.realizations_ref WHERE rr.revision_id=rm.revision_id AND rr.section='realizations' AND cr.expectation_id=p.expectation_id) realized`, `to_jsonb(p)||jsonb_build_object('source_model_revision_id',p.model_revision_id,'component_type',t.component_type,'component_model_revision_id',t.component_model_revision_id,'realized_count',realized.n,'unlinked_count',p.quantity-realized.n)`},
}

func (s *Service) revisionEngineering(w http.ResponseWriter, r *http.Request) error {
	id, e := nonzeroID(r, "revisionId")
	if e != nil {
		return e
	}
	manifest, e := s.revisionAccess(r, s.IAM.Pool, id, false)
	if e != nil {
		return e
	}
	section := r.URL.Query().Get("section")
	asset, e := queryUUID(r, "asset_id")
	if e != nil {
		return iam.Invalid
	}
	fabric, e := queryUUID(r, "planning_fabric_id")
	if e != nil || fabric != uuid.Nil && section != "connections" {
		return iam.Invalid
	}
	if strings.HasPrefix(section, "compute_") || section == "planning_fabrics" || section == "planning_rack_resources" {
		return s.revisionCompute(w, r, manifest, section, asset)
	}
	if r.URL.Query().Get("provision_delivery_id") != "" {
		return s.revisionInstalledEngineering(w, r, manifest, section, asset, false)
	}
	if strings.HasPrefix(section, "network_") {
		return s.revisionNetworkEngineering(w, r, id, manifest, section, asset, uuid.Nil)
	}
	if asset != uuid.Nil && r.URL.Query().Get("fabric_delivery_id") == "" {
		if _, supported := installedProjections[section]; supported {
			working, err := topologyWorkingRecord(r.Context(), s.IAM.Pool, manifest.TenantId, id)
			if err != nil {
				return err
			}
			if working != nil && working.Install > 0 {
				return s.revisionInstalledEngineering(w, r, manifest, section, asset, true)
			}
		}
	}
	if r.URL.Query().Get("fabric_delivery_id") != "" || asset != uuid.Nil && section != "connections" {
		return iam.Invalid
	}
	q, ok := revisionEngineeringQueries[section]
	if !ok {
		return iam.Invalid
	}
	context := "engineering:" + id.String() + ":" + manifest.CmdbRevision.SnapshotHash + ":" + section + ":" + r.URL.Query().Get("limit")
	if asset != uuid.Nil || fabric != uuid.Nil {
		context += ":" + asset.String() + ":" + fabric.String()
	}
	cursor, binding, limit, e := catalogCursor(r, context)
	if e != nil {
		return e
	}
	if section == "components" {
		var missing bool
		if e = s.IAM.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM cmdb.revision_member WHERE tenant_id=$1 AND revision_id=$2 AND section='components' AND display_name IS NULL)`, iam.Current(r).TenantID, id).Scan(&missing); e != nil {
			return e
		}
		if missing {
			return failure(409, "SNAPSHOT_SECTION_UNAVAILABLE", "This older snapshot did not capture component labels; do not substitute current labels")
		}
	}
	query := `SELECT rm.version_ref,` + q.body + ` FROM cmdb.revision_member rm ` + q.join + ` WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section=$3 AND rm.version_ref>$4 ORDER BY rm.version_ref LIMIT $5`
	if section == "relationships" {
		query = pinnedRelationshipsSQL
	}
	args := []any{iam.Current(r).TenantID, id, q.section, cursor.ID, limit + 1}
	if asset != uuid.Nil || fabric != uuid.Nil {
		query = `WITH page AS MATERIALIZED (
		  SELECT rm.* FROM cmdb.revision_member rm JOIN cmdb.connection_period conn ON conn.tenant_id=rm.tenant_id AND conn.period_id=rm.connections_ref
		  WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section=$3 AND rm.version_ref>$4
		    AND ($6::uuid IS NULL OR $6 IN (conn.owner_asset_a_id,conn.owner_asset_b_id))
		    AND ($7::uuid IS NULL OR conn.planning_fabric_id=$7) ORDER BY rm.version_ref LIMIT $5)
		  SELECT rm.version_ref,` + namedConnectionsBody() + ` FROM page rm ` + q.join + ` ORDER BY rm.version_ref`
		args = append(args, optionalComputeID(asset), optionalComputeID(fabric))
	}
	rows, e := s.IAM.Pool.Query(r.Context(), query, args...)
	if e != nil {
		return e
	}
	defer rows.Close()
	items := []any{}
	var last uuid.UUID
	more := false
	for rows.Next() {
		var ref uuid.UUID
		var raw []byte
		if e = rows.Scan(&ref, &raw); e != nil {
			return e
		}
		if len(items) == limit {
			more = true
			break
		}
		var value any
		switch section {
		case "components":
			value = &contract.CmdbHardwareComponent{}
		case "realizations":
			value = &contract.CmdbComponentRealization{}
		case "interfaces":
			value = &contract.CmdbInterface{}
		case "ports":
			value = &contract.CmdbPort{}
		case "placements":
			value = &contract.CmdbPlacement{}
		case "cables":
			value = &contract.CmdbCable{}
		case "connections":
			value = &contract.CmdbConnection{}
		case "relationships":
			value = &contract.CmdbRelationship{}
		case "slots":
			value = &contract.CmdbPhysicalSlot{}
		case "expected_components":
			value = &contract.CmdbComponentExpectationStatus{}
		}
		if e = json.Unmarshal(raw, value); e != nil {
			return e
		}
		items = append(items, value)
		last = ref
	}
	if e = rows.Err(); e != nil {
		return e
	}
	var next *string
	if more {
		next = nextCatalogCursor(binding, strconv.Itoa(limit), last)
	}
	w.Header().Set("ETag", `"`+manifest.CmdbRevision.SnapshotHash+`"`)
	iam.JSON(w, 200, map[string]any{"cmdb_revision": manifest.CmdbRevision, "section": section, "items": items, "has_more": more, "next_cursor": next})
	return nil
}

// 关系只由已捕获的 typed members 投影；没有成员就没有事实，不补猜测边。
var pinnedRelationshipsSQL = func() string {
	type branch struct{ section, join, body string }
	branches := []branch{
		{"hardware_relations", revisionEngineeringQueries["relationships"].join, revisionEngineeringQueries["relationships"].body},
		{"components", `JOIN cmdb.hardware_component_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.components_ref`, containmentJSON},
		{"connections", `JOIN cmdb.connection_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.connections_ref JOIN cmdb.physical_connection c ON c.tenant_id=p.tenant_id AND c.ci_id=p.connection_id`, `jsonb_build_object('relationship_id',c.ci_id,'from_ci_id',c.endpoint_a_id,'to_ci_id',c.endpoint_b_id,'relationship_type','connected_to','direction','bidirectional','attributes',jsonb_build_object('technology',c.technology,'cable_id',c.cable_id),'fact_state',p.fact_state,'valid_from',p.valid_from,'valid_to',p.valid_to,'recorded_from',p.recorded_from,'provenance',p.provenance)`},
		{"placements", `JOIN cmdb.rack_placement_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.placements_ref`, `jsonb_build_object('relationship_id',p.placement_id,'from_ci_id',p.asset_id,'to_ci_id',p.rack_id,'relationship_type','mounted_at','direction','directed','attributes',jsonb_build_object('u_start',p.u_start,'u_height',p.u_height,'mounting_face',p.mounting_face),'fact_state',p.fact_state,'valid_from',p.valid_from,'valid_to',p.valid_to,'recorded_from',p.recorded_from,'provenance',p.provenance)`},
	}
	parts := []string{}
	for _, b := range branches {
		parts = append(parts, `SELECT rm.version_ref,(`+b.body+`)||jsonb_build_object('recorded_to',NULL) body FROM cmdb.revision_member rm `+b.join+` WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='`+b.section+`' AND rm.version_ref>$4`)
	}
	return `SELECT version_ref,body FROM (` + strings.Join(parts, " UNION ALL ") + `) facts WHERE $3::text IS NOT NULL ORDER BY version_ref LIMIT $5`
}()
