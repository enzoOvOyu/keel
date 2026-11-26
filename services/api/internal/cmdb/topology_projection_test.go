package cmdb

import (
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	api "keel/services/api/internal/platform/httpapi"
)

type topologyTestCall func(uuid.UUID, string, string, any, string, any, int) map[string]any

func TestPlanningRackFreeUsesDeclaredSpacesAndReservation(t *testing.T) {
	fields := []byte(`{"facility.available_u":"[{\"start\":2,\"height\":20}]","facility.occupied_u":"[{\"start\":4,\"height\":1.5}]","facility.reserved_u":"[{\"start\":10,\"height\":2,\"face\":\"rear\"}]"}`)
	free, err := plannedRackFree([]api.TopologyUInterval{{StartU: 1, EndU: 53}}, fields)
	want := []api.TopologyUInterval{{StartU: 2, EndU: 4}, {StartU: 5.5, EndU: 10}, {StartU: 12, EndU: 22}}
	if err != nil || !reflect.DeepEqual(free, want) {
		t.Fatalf("free intervals = %+v, error = %v; want %+v", free, err, want)
	}
}

func verifyTopologyProjectionWindows(t *testing.T, call topologyTestCall, owner uuid.UUID, query, asset, connection string) {
	t.Helper()
	for _, view := range []string{"hierarchy", "fabric"} {
		graph := call(owner, "GET", "/topology/subgraph"+query+"&view="+view+"&limit=1", nil, "", 0, 200)
		if _, ok := graph["bundle_next_cursor"]; !ok {
			t.Fatal("bundle cursor must be explicit null", graph)
		}
		bundles := graph["bundles"].([]any)
		if graph["connection_coverage"].(map[string]any)["total"] != float64(1) || len(bundles) != 1 {
			t.Fatal("full graph aggregation", graph)
		}
		b := bundles[0].(map[string]any)
		if b["internal"] != true {
			t.Fatal("internal connection classification", b)
		}
		members := call(owner, "GET", "/topology/connections"+query+"&member_query_ref="+url.QueryEscape(b["member_query_ref"].(string)), nil, "", 0, 200)
		if members["coverage"].(map[string]any)["total"] != b["connection_count"] || members["items"].([]any)[0].(map[string]any)["connection"].(map[string]any)["connection_id"] != connection {
			t.Fatal("bundle exact membership", members)
		}
	}
	ports := call(owner, "GET", "/topology/connections"+query+"&view=ports&asset_id="+asset, nil, "", 0, 200)
	if len(ports["ports"].([]any)) != 3 {
		t.Fatal("unconnected registered port missing", ports)
	}
	context := call(owner, "GET", "/topology/context"+query, nil, "", 0, 200)
	if context["cmdb_revision"] == nil || context["network_scopes"] == nil {
		t.Fatal("lightweight context missing", context)
	}
	for _, v := range ports["port_summaries"].([]any) {
		summary := v.(map[string]any)
		id := summary["port_id"].(string)
		selected := call(owner, "GET", "/topology/connections"+query+"&view=ports&asset_id="+asset+"&port_id="+id, nil, "", 0, 200)
		if len(selected["ports"].([]any)) != 1 {
			t.Fatal("exact selected port lost", selected)
		}
		members := call(owner, "GET", "/topology/connections"+query+"&port_id="+id, nil, "", 0, 200)
		if members["coverage"].(map[string]any)["total"] != summary["connection_count"] {
			t.Fatal("port count must cover exact members, not current page", summary, members)
		}
	}
	matrix := call(owner, "GET", "/topology/matrix"+query+"&axes=port_pair&row_limit=3&column_limit=3", nil, "", 0, 200)
	if matrix["window_complete"] != true || matrix["rows"].(map[string]any)["total"] != float64(3) || matrix["columns"].(map[string]any)["total"] != float64(3) {
		t.Fatal("zero-connection axis omitted", matrix)
	}
	emptyExcluded := call(owner, "GET", "/topology/connections"+query+"&member_query_ref="+url.QueryEscape(matrix["excluded_member_query_ref"].(string)), nil, "", 0, 200)
	if emptyExcluded["coverage"].(map[string]any)["total"] != float64(0) {
		t.Fatal("zero excluded selector returned inventory", emptyExcluded)
	}
	cells := matrix["cells"].([]any)
	if len(cells) != 1 {
		t.Fatal("window cell count", matrix)
	}
	c := cells[0].(map[string]any)
	members := call(owner, "GET", "/topology/connections"+query+"&member_query_ref="+url.QueryEscape(c["member_query_ref"].(string)), nil, "", 0, 200)
	if members["coverage"].(map[string]any)["total"] != c["connection_count"] {
		t.Fatal("matrix membership mismatch", members, c)
	}
	first := call(owner, "GET", "/topology/matrix"+query+"&axes=port_pair&row_limit=1&column_limit=1", nil, "", 0, 200)
	row := first["rows"].(map[string]any)
	second := call(owner, "GET", "/topology/matrix"+query+"&axes=port_pair&row_limit=1&column_limit=1&row_cursor="+url.QueryEscape(row["next_cursor"].(string)), nil, "", 0, 200)
	if !reflect.DeepEqual(first["columns"], second["columns"]) || reflect.DeepEqual(first["rows"], second["rows"]) {
		t.Fatal("axis cursors not independent", first, second)
	}
	call(owner, "GET", "/topology/subgraph"+query+"&stage=network_implementation", nil, "", 0, 422)
	call(owner, "GET", "/topology/subgraph"+query+"&stage=installed", nil, "", 0, 422)
}

func verifyTopologyRackSummary(t *testing.T, call topologyTestCall, owner uuid.UUID, query, rack string, detail map[string]any) {
	t.Helper()
	gallery := call(owner, "GET", query+"&view=racks", nil, "", 0, 200)
	summaries := gallery["rack_summaries"].([]any)
	if len(summaries) != 1 || !reflect.DeepEqual(summaries[0], detail["summary"]) {
		t.Fatal("gallery and detail geometry disagree", gallery, detail)
	}
	free := detail["free_u_intervals"].([]any)
	if len(free) != 1 || free[0].(map[string]any)["start_u"] != float64(3) || free[0].(map[string]any)["end_u"] != float64(53) {
		t.Fatal("full rack free U intervals", detail)
	}
}

func seedTopologyMappingFixture(exec func(string, ...any), tenant, actor uuid.UUID, owner, outsider string, provenance any) []string {
	parent, child, foreign, slot := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for _, v := range []struct {
		id         uuid.UUID
		kind, root string
		parent     any
	}{{parent, "board", owner, owner}, {child, "gpu", owner, parent}, {foreign, "gpu", outsider, outsider}} {
		exec(`INSERT INTO cmdb.ci(ci_id,tenant_id,ci_type,display_name) VALUES($1,$2,$3,'Captured mapping component')`, v.id, tenant, v.kind)
		exec(`INSERT INTO cmdb.hardware_component(tenant_id,ci_id,component_type) VALUES($1,$2,$3)`, tenant, v.id, v.kind)
		exec(`INSERT INTO cmdb.hardware_component_period(period_id,tenant_id,ci_id,root_asset_id,parent_ci_id,fact_state,provenance,valid_from) VALUES($1,$2,$3,$4,$5,'observed',$6,now())`, uuid.New(), tenant, v.id, v.root, v.parent, provenance)
	}
	exec(`INSERT INTO cmdb.ci(ci_id,tenant_id,ci_type,display_name) VALUES($1,$2,'slot','Captured GPU slot')`, slot, tenant)
	exec(`INSERT INTO cmdb.hardware_slot(tenant_id,ci_id,root_asset_id,parent_ci_id,slot_name,slot_type,supported_component_types,provenance,created_at) VALUES($1,$2,$3,$4,'GPU0','pcie',ARRAY['gpu'],$5,now())`, tenant, slot, owner, parent, provenance)
	binding, expectation, realization := uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO cmdb.model_binding(binding_id,tenant_id,asset_id,model_revision_id,created_by) SELECT $1,$2,$3,t.model_revision_id,$4 FROM cmdb.component_template t JOIN cmdb.model_revision m USING(model_revision_id) WHERE t.component_type='gpu' AND (m.tenant_id IS NULL OR m.tenant_id=$2) AND m.state='published' AND t.component_model_revision_id IS NULL ORDER BY t.model_revision_id,t.template_path LIMIT 1`, binding, tenant, owner, actor)
	exec(`INSERT INTO cmdb.model_binding_period(period_id,binding_id,tenant_id,asset_id,model_revision_id,valid_from,recorded_from) SELECT $1,binding_id,tenant_id,asset_id,model_revision_id,now(),now() FROM cmdb.model_binding WHERE binding_id=$2`, uuid.New(), binding)
	exec(`INSERT INTO cmdb.expected_component(expectation_id,tenant_id,asset_id,binding_id,model_revision_id,template_path,quantity) SELECT $1,b.tenant_id,b.asset_id,b.binding_id,b.model_revision_id,t.template_path,t.quantity FROM cmdb.model_binding b JOIN cmdb.component_template t USING(model_revision_id) WHERE b.binding_id=$2 AND t.component_type='gpu' ORDER BY t.template_path LIMIT 1`, expectation, binding)
	exec(`INSERT INTO cmdb.component_realization(realization_id,tenant_id,asset_id,expectation_id,component_id,created_by,reason) VALUES($1,$2,$3,$4,$5,$6,'Captured projection fixture')`, realization, tenant, owner, expectation, child, actor)
	exec(`INSERT INTO cmdb.component_realization_period(period_id,tenant_id,realization_id,component_id,expectation_id,valid_from,recorded_from,fact_state,provenance) VALUES($1,$2,$3,$4,$5,now(),now(),'observed',$6)`, uuid.New(), tenant, realization, child, expectation, provenance)
	return []string{parent.String(), child.String()}
}

func verifyTopologyMappingWindow(t *testing.T, call topologyTestCall, owner uuid.UUID, query, rack, asset, outsider string, componentIDs []string) {
	t.Helper()
	path := "/topology/racks/" + rack + "/detail" + query + "&view=components&asset_id=" + asset
	first := call(owner, "GET", path, nil, "", 0, 200)
	if len(first["devices"].([]any)) != 0 || first["has_more"] != true || first["coverage"].(map[string]any)["total"] != float64(2) || first["coverage"].(map[string]any)["unit"] != "component" {
		t.Fatal("mapping collection is not independently paged", first)
	}
	cursor := url.QueryEscape(first["next_cursor"].(string))
	second := call(owner, "GET", path+"&cursor="+cursor, nil, "", 0, 200)
	seen := map[string]bool{}
	for _, page := range []map[string]any{first, second} {
		m := page["mapping"].(map[string]any)
		if m["section"] != "components" || m["asset_id"] != asset {
			t.Fatal("mapping scope", m)
		}
		for _, v := range m["components"].([]any) {
			c := v.(map[string]any)
			seen[c["component_id"].(string)] = true
			if c["display_name"] != "Captured mapping component" {
				t.Fatal("mapping lost captured labels", c)
			}
		}
	}
	if len(seen) != 2 || !seen[componentIDs[0]] || !seen[componentIDs[1]] {
		t.Fatal("recursive component identities", seen)
	}
	for _, view := range []string{"slots", "expected_components", "realizations"} {
		out := call(owner, "GET", "/topology/racks/"+rack+"/detail"+query+"&view="+view+"&asset_id="+asset, nil, "", 0, 200)
		mapping := out["mapping"].(map[string]any)
		want := 1
		if len(mapping[view].([]any)) != want || len(out["devices"].([]any)) != 0 {
			t.Fatal("incorrect typed mapping subset", view, out)
		}
	}
	call(owner, "GET", strings.Replace(path, "view=components", "view=slots", 1)+"&cursor="+cursor, nil, "", 0, 409)
	call(owner, "GET", "/topology/racks/"+rack+"/detail"+query+"&view=components&asset_id="+outsider, nil, "", 0, 404)
	call(owner, "GET", "/topology/racks/"+rack+"/detail"+query+"&view=components", nil, "", 0, 400)
}

func verifyTopologySearchAndLeaf(t *testing.T, call topologyTestCall, exec func(string, ...any), actor, tenant, project uuid.UUID, host, oldQuery string, provenance any) {
	t.Helper()
	var ids = []string{host}
	for _, role := range []string{"leaf", "spine"} {
		asset := call(actor, "POST", "/cmdb/assets", map[string]any{"display_name": "Explicit " + role, "asset_type": "switch", "fact_state": "planned", "provenance": provenance}, "search-leaf-"+role, 0, 201)["data"].(map[string]any)
		id := asset["ci_id"].(string)
		ids = append(ids, id)
		call(actor, "PATCH", "/cmdb/assets/"+id, map[string]any{"device_role": role}, "search-role-"+role, asset["revision"], 200)
		call(actor, "POST", "/cmdb/ci/"+id+"/project-assignments", map[string]any{"project_id": project, "valid_from": time.Now().UTC()}, "search-assign-"+role, 0, 201)
		ports := []string{}
		for _, owner := range []string{host, id} {
			root := call(actor, "GET", "/cmdb/assets/"+owner, nil, "", 0, 200)["data"].(map[string]any)
			p := call(actor, "POST", "/cmdb/assets/"+owner+"/ports", map[string]any{"name": "search-" + role, "port_kind": "ethernet", "supported_speed_bps": []int64{100000000000}, "fact_state": "planned", "valid_from": time.Now().UTC(), "evidence_ref": "fixture:role-search"}, "search-port-"+role+owner, root["revision"], 201)["data"].(map[string]any)
			ports = append(ports, p["ci_id"].(string))
		}
		call(actor, "POST", "/cmdb/connections", map[string]any{"connection_type": "physical", "a_termination_point_ci_id": ports[1], "z_termination_point_ci_id": ports[0], "fact_state": "planned", "valid_from": time.Now().UTC(), "source_ref": "fixture:role-search"}, "search-connection-"+role, 0, 201)
	}
	for _, state := range []string{"planned", "observed"} {
		ports := []string{}
		for _, owner := range ids[1:3] {
			root := call(actor, "GET", "/cmdb/assets/"+owner, nil, "", 0, 200)["data"].(map[string]any)
			p := call(actor, "POST", "/cmdb/assets/"+owner+"/ports", map[string]any{"name": "uplink-" + state, "port_kind": "ethernet", "supported_speed_bps": []int64{100000000000}, "fact_state": state, "valid_from": time.Now().UTC(), "evidence_ref": "fixture:role-uplink"}, "uplink-port-"+state+owner, root["revision"], 201)["data"].(map[string]any)
			ports = append(ports, p["ci_id"].(string))
		}
		call(actor, "POST", "/cmdb/connections", map[string]any{"connection_type": "physical", "a_termination_point_ci_id": ports[1], "z_termination_point_ci_id": ports[0], "fact_state": "planned", "valid_from": time.Now().UTC(), "source_ref": "fixture:role-uplink"}, "uplink-connection-"+state, 0, 201)
	}
	for _, name := range []string{"Unclassified A", "Unclassified B"} {
		a := call(actor, "POST", "/cmdb/assets", map[string]any{"display_name": name, "asset_type": "switch", "fact_state": "planned", "provenance": provenance}, "unknown-role-"+name, 0, 201)["data"].(map[string]any)
		id := a["ci_id"].(string)
		ids = append(ids, id)
		call(actor, "POST", "/cmdb/ci/"+id+"/project-assignments", map[string]any{"project_id": project, "valid_from": time.Now().UTC()}, "unknown-assign-"+name, 0, 201)
	}
	addAlias := func(kind, value, provider string) {
		exec(`INSERT INTO cmdb.external_ref(external_ref_id,tenant_id,ci_id,provider,entity_family,identifier_type,normalized_value,raw_value,valid_from,first_seen_at,last_seen_at,manufacturer_id) VALUES($1,$2,$3,$4,'server',$5,$6,$6,now(),now(),now(),CASE WHEN $5='serial_number' THEN (SELECT manufacturer_id FROM cmdb.manufacturer ORDER BY manufacturer_id LIMIT 1) END)`, uuid.New(), tenant, host, provider, kind, value)
	}
	for _, p := range []string{"fixture-a", "fixture-b"} {
		addAlias("serial_number", "captured-sn-search-874", p)
	}
	addAlias("hostname", "captured-host-search-874", "fixture-a")
	manifest := call(actor, "POST", "/cmdb/revisions", map[string]any{"project_id": project, "asset_ids": ids, "valid_at": time.Now().UTC(), "source_revision_ids": []string{"search-leaf-fixture"}}, "search-leaf-capture", 0, 201)["data"].(map[string]any)
	query := "?project_id=" + project.String() + "&scope_type=project&cmdb_revision_id=" + manifest["cmdb_revision"].(map[string]any)["revision_id"].(string)

	// 端口已发现不应使明确规划端接消失，也不能据此把规划升级为实装/已核验。
	planningMembers := call(actor, "GET", "/topology/connections"+query, nil, "", 0, 200)["items"].([]any)
	observedEndpointConnections := 0
	for _, raw := range planningMembers {
		member := raw.(map[string]any)
		link := member["connection"].(map[string]any)
		if link["fact_state"] != "planned" || link["verification_state"] != "unverified" {
			t.Fatal("endpoint enrichment upgraded a planning relationship", member)
		}
		if member["endpoint_a"].(map[string]any)["fact_state"] == "observed" {
			observedEndpointConnections++
			if member["integrity"] != "complete" || member["endpoint_b"].(map[string]any)["fact_state"] != "observed" {
				t.Fatal("captured endpoint state or planning completeness lost", member)
			}
		}
	}
	if observedEndpointConnections != 1 {
		t.Fatal("planning connection lost captured observed endpoint identities", planningMembers)
	}
	for _, view := range []string{"architecture", "role_summary"} {
		overview := call(actor, "GET", "/topology/network"+query+"&network_scope=technology:ethernet&group_by="+view, nil, "", 0, 200)
		if overview["connection_coverage"].(map[string]any)["excluded"] != float64(0) {
			t.Fatal("network overview disagrees with exact members", overview)
		}
	}
	verifyTopologyRoleSkeleton(t, call, actor, query, ids)
	verifyTopologyMatrixComplement(t, call, actor, query)
	for _, q := range []string{"CAPTURED-SN-SEARCH-874", "CAPTURED-HOST-SEARCH-874", host} {
		out := call(actor, "GET", "/topology/subgraph"+query+"&q="+url.QueryEscape(q), nil, "", 0, 200)
		if len(out["nodes"].([]any)) != 1 || out["nodes"].([]any)[0].(map[string]any)["asset"].(map[string]any)["ci_id"] != host {
			t.Fatal("captured alias search failed or duplicated", q, out)
		}
	}
	old := call(actor, "GET", "/topology/subgraph"+oldQuery+"&q=captured-sn-search-874", nil, "", 0, 200)
	if len(old["nodes"].([]any)) != 0 {
		t.Fatal("later alias leaked into fixed revision", old)
	}
	addAlias("hostname", "later-host-search-901", "fixture-a")
	frozen := call(actor, "GET", "/topology/subgraph"+query+"&q=later-host-search-901", nil, "", 0, 200)
	if len(frozen["nodes"].([]any)) != 0 {
		t.Fatal("uncaptured current hostname leaked", frozen)
	}
	matrix := call(actor, "GET", "/topology/matrix"+query+"&axes=server_leaf&row_limit=10&column_limit=10", nil, "", 0, 200)
	cells := matrix["cells"].([]any)
	if len(cells) != 1 || matrix["columns"].(map[string]any)["total"] != float64(1) || cells[0].(map[string]any)["row_id"] != host || cells[0].(map[string]any)["column_id"] != ids[1] {
		t.Fatal("server_leaf included a nonleaf or reversed endpoints", matrix)
	}
	ref := cells[0].(map[string]any)["member_query_ref"].(string)
	members := call(actor, "GET", "/topology/connections"+query+"&member_query_ref="+url.QueryEscape(ref), nil, "", 0, 200)
	if len(members["items"].([]any)) != 1 {
		t.Fatal("server_leaf exact members", members)
	}
	broad := call(actor, "GET", "/topology/matrix"+query+"&axes=server_switch&row_limit=10&column_limit=10", nil, "", 0, 200)
	if len(broad["cells"].([]any)) != 2 {
		t.Fatal("server_switch compatibility changed", broad)
	}
	verifyTopologyCrossRackAxes(t, call, actor, project, ids, provenance)
	first := planningMembers[0].(map[string]any)["connection"].(map[string]any)
	gapped := call(actor, "POST", "/cmdb/revisions", map[string]any{"project_id": project, "asset_ids": ids, "valid_at": time.Now().UTC(), "source_revision_ids": []string{"cabling-incomplete-fixture"}}, "cabling-incomplete-capture", 0, 201)["data"].(map[string]any)
	gappedRevision := gapped["cmdb_revision"].(map[string]any)["revision_id"].(string)
	// Model a historical membership gap in this isolated test database.
	exec(`ALTER TABLE cmdb.revision_member DISABLE TRIGGER revision_member_immutable`)
	exec(`DELETE FROM cmdb.revision_member WHERE revision_id=$1 AND section='ports' AND object_id=$2`, gappedRevision, first["physical_port_a_id"])
	exec(`ALTER TABLE cmdb.revision_member ENABLE TRIGGER revision_member_immutable`)
	gappedQuery := "?project_id=" + project.String() + "&scope_type=project&cmdb_revision_id=" + gappedRevision
	verifyTopologyIntegrityCounts(t, call, actor, gappedQuery, first["connection_id"])
}

func verifyTopologyIntegrityCounts(t *testing.T, call topologyTestCall, actor uuid.UUID, query string, missingID any) {
	t.Helper()
	window := call(actor, "GET", "/topology/matrix"+query+"&axes=server_switch&row_limit=10&column_limit=10", nil, "", 0, 200)
	legacy := call(actor, "GET", "/topology/matrix"+query+"&axes=server_switch", nil, "", 0, 200)
	count := window["incomplete_count"]
	if count != float64(1) || legacy["incomplete_count"] != count {
		t.Fatal("matrix did not report the missing endpoint consistently", count, legacy["incomplete_count"])
	}
	excluded := window["coverage"].(map[string]any)["excluded"].(float64)
	ref := url.QueryEscape(window["excluded_member_query_ref"].(string))
	complete := call(actor, "GET", "/topology/connections"+query+"&member_query_ref="+ref+"&status=complete", nil, "", 0, 200)
	if total := complete["coverage"].(map[string]any)["total"]; total != excluded-1 || total == float64(0) {
		t.Fatal("matrix complement does not separate complete and incomplete records", complete, window)
	}
	for _, raw := range complete["items"].([]any) {
		if raw.(map[string]any)["integrity"] != "complete" {
			t.Fatal("incomplete connection leaked into complete complement", raw)
		}
	}
	missing := call(actor, "GET", "/topology/connections"+query+"&status=incomplete", nil, "", 0, 200)["items"].([]any)
	if len(missing) != 1 || missing[0].(map[string]any)["connection"].(map[string]any)["connection_id"] != missingID {
		t.Fatal("missing endpoint lost from its exact list", missing)
	}
}

func verifyTopologyRoleSkeleton(t *testing.T, call topologyTestCall, actor uuid.UUID, query string, ids []string) {
	t.Helper()
	path := "/topology/subgraph" + query + "&view=fabric&group_by=role"
	all := call(actor, "GET", path, nil, "", 0, 200)
	coverage := all["connection_coverage"].(map[string]any)
	if coverage["total"] != float64(5) || coverage["included"] != float64(5) || coverage["excluded"] != float64(0) {
		t.Fatal("role graph relationship denominator or incomplete classification", all)
	}
	groups := map[string]map[string]any{}
	for _, raw := range all["groups"].([]any) {
		g := raw.(map[string]any)
		groups[g["group_id"].(string)] = g
		if g["ci_id"] != nil {
			t.Fatal("role aggregate invented a CI", g)
		}
	}
	if len(groups) != 4 || groups["hosts:unplaced"]["asset_count"] != float64(1) || groups["role:unclassified"]["asset_count"] != float64(2) || groups["role:leaf"]["kind"] != "role_group" {
		t.Fatal("role skeleton failed to aggregate explicit/unknown roles", groups)
	}
	devices := call(actor, "GET", "/topology/subgraph"+query+"&view=fabric&group_by=device", nil, "", 0, 200)
	if len(devices["groups"].([]any)) != len(ids) {
		t.Fatal("device grouping must retain each server and switch", devices)
	}
	for _, raw := range devices["groups"].([]any) {
		g := raw.(map[string]any)
		if g["kind"] != "device" || g["ci_id"] == nil {
			t.Fatal("device grouping silently collapsed a CI", g)
		}
	}

	expanded := call(actor, "GET", path+"&group_id=role:unclassified", nil, "", 0, 200)
	expandedIDs := map[string]bool{}
	for _, raw := range expanded["groups"].([]any) {
		g := raw.(map[string]any)
		expandedIDs[g["group_id"].(string)] = true
	}
	if !expandedIDs["device:"+ids[3]] || !expandedIDs["device:"+ids[4]] || !expandedIDs["hosts:unplaced"] || !expandedIDs["role:leaf"] || expandedIDs["role:unclassified"] {
		t.Fatal("role expansion discarded other roles or lost devices", expandedIDs)
	}
	seen := map[string]bool{}
	cursor := ""
	for {
		page := call(actor, "GET", path+"&bundle_limit=1"+cursor, nil, "", 0, 200)
		if page["connection_coverage"].(map[string]any)["total"] != float64(5) {
			t.Fatal("bundle pagination changed denominator", page)
		}
		for _, raw := range page["bundles"].([]any) {
			b := raw.(map[string]any)
			members := call(actor, "GET", "/topology/connections"+query+"&member_query_ref="+url.QueryEscape(b["member_query_ref"].(string)), nil, "", 0, 200)
			if members["coverage"].(map[string]any)["total"] != b["connection_count"] {
				t.Fatal("role bundle exact count", b, members)
			}
			for _, m := range members["items"].([]any) {
				id := m.(map[string]any)["connection"].(map[string]any)["connection_id"].(string)
				if seen[id] {
					t.Fatal("connection counted in multiple role bundles", id)
				}
				seen[id] = true
			}
		}
		if page["bundle_has_more"] != true {
			break
		}
		cursor = "&bundle_cursor=" + url.QueryEscape(page["bundle_next_cursor"].(string))
	}
	if len(seen) != 5 {
		t.Fatal("role bundle pages lost complete connections", seen)
	}
	for _, relationship := range []string{"server_leaf", "leaf_spine"} {
		out := call(actor, "GET", path+"&relationship="+relationship, nil, "", 0, 200)
		c := out["connection_coverage"].(map[string]any)
		wantTotal := float64(1)
		if relationship == "leaf_spine" {
			wantTotal = 2
		}
		if c["total"] != wantTotal || c["included"] != wantTotal || len(out["bundles"].([]any)) != 1 {
			t.Fatal("role relationship filter used unrelated edges", relationship, out)
		}
		b := out["bundles"].([]any)[0].(map[string]any)
		ref := url.QueryEscape(b["member_query_ref"].(string))
		members := call(actor, "GET", "/topology/connections"+query+"&member_query_ref="+ref, nil, "", 0, 200)
		if float64(len(members["items"].([]any))) != wantTotal {
			t.Fatal("filtered selector did not recompute exact relation", members)
		}
		call(actor, "GET", "/topology/connections"+query+"&member_query_ref="+ref+"&relationship=all", nil, "", 0, 409)
		location := call(actor, "GET", "/topology/subgraph"+query+"&view=hierarchy&relationship="+relationship, nil, "", 0, 200)
		locationCoverage := location["connection_coverage"].(map[string]any)
		if locationCoverage["total"] != wantTotal || locationCoverage["included"] != wantTotal {
			t.Fatal("location bundle used unrelated or incomplete links", relationship, location)
		}
		locationBundle := location["bundles"].([]any)[0].(map[string]any)
		locationRef := url.QueryEscape(locationBundle["member_query_ref"].(string))
		locationMembers := call(actor, "GET", "/topology/connections"+query+"&member_query_ref="+locationRef, nil, "", 0, 200)
		if float64(len(locationMembers["items"].([]any))) != wantTotal {
			t.Fatal("location bundle did not preserve exact members", locationMembers)
		}
	}
	inventory := call(actor, "GET", "/topology/connections"+query+"&status=incomplete", nil, "", 0, 200)
	if inventory["coverage"].(map[string]any)["total"] != float64(0) {
		t.Fatal("registered observed ports must not create false incomplete planning connections", inventory)
	}
	call(actor, "GET", path+"&relationship=guessed", nil, "", 0, 400)
}

func verifyTopologyMatrixComplement(t *testing.T, call topologyTestCall, actor uuid.UUID, query string) {
	t.Helper()
	pageIDs := func(path string) map[string]bool {
		seen := map[string]bool{}
		cursor := ""
		for {
			page := call(actor, "GET", path+"&limit=1"+cursor, nil, "", 0, 200)
			for _, raw := range page["items"].([]any) {
				id := raw.(map[string]any)["connection"].(map[string]any)["connection_id"].(string)
				if seen[id] {
					t.Fatal("member pagination repeated identity", id)
				}
				seen[id] = true
			}
			if page["has_more"] != true {
				if float64(len(seen)) != page["coverage"].(map[string]any)["total"] {
					t.Fatal("member total changed across page", page, seen)
				}
				return seen
			}
			cursor = "&cursor=" + url.QueryEscape(page["next_cursor"].(string))
		}
	}
	all := pageIDs("/topology/connections" + query)
	for _, axes := range []string{"server_leaf", "leaf_spine", "port_pair"} {
		matrix := call(actor, "GET", "/topology/matrix"+query+"&axes="+axes+"&row_limit=100&column_limit=100", nil, "", 0, 200)
		excludedRef := matrix["excluded_member_query_ref"].(string)
		excluded := pageIDs("/topology/connections" + query + "&member_query_ref=" + url.QueryEscape(excludedRef))
		included := map[string]bool{}
		for _, raw := range matrix["cells"].([]any) {
			cell := raw.(map[string]any)
			for id := range pageIDs("/topology/connections" + query + "&member_query_ref=" + url.QueryEscape(cell["member_query_ref"].(string))) {
				if included[id] || excluded[id] {
					t.Fatal("matrix included/excluded sets overlap", axes, id)
				}
				included[id] = true
			}
		}
		coverage := matrix["coverage"].(map[string]any)
		if float64(len(excluded)) != coverage["excluded"] || float64(len(included)) != coverage["included"] || len(included)+len(excluded) != len(all) {
			t.Fatal("matrix complement lost scoped original records", axes, coverage, included, excluded, all)
		}
		for id := range all {
			if !included[id] && !excluded[id] {
				t.Fatal("matrix complement omitted identity", axes, id)
			}
		}
		narrow := call(actor, "GET", "/topology/matrix"+query+"&axes="+axes+"&row_limit=1&column_limit=1", nil, "", 0, 200)
		if narrow["excluded_member_query_ref"] != excludedRef {
			t.Fatal("axis window changed exclusion selector", axes, narrow)
		}
		legacy := call(actor, "GET", "/topology/matrix"+query+"&axes="+axes, nil, "", 0, 200)
		if legacy["excluded_member_query_ref"] != excludedRef || legacy["coverage"].(map[string]any)["excluded"] != coverage["excluded"] {
			t.Fatal("legacy matrix complement differs", axes, legacy)
		}
	}
}

func verifyTopologyCrossRackAxes(t *testing.T, call topologyTestCall, actor, project uuid.UUID, sourceIDs []string, provenance any) {
	t.Helper()
	ids := append([]string{}, sourceIDs...)
	extra := []string{}
	for _, kind := range []string{"rack", "rack", "server", "switch"} {
		a := call(actor, "POST", "/cmdb/assets", map[string]any{"display_name": "Cross-rack fixture " + kind, "asset_type": kind, "fact_state": "planned", "provenance": provenance}, "cross-rack-"+uuid.NewString(), 0, 201)["data"].(map[string]any)
		id := a["ci_id"].(string)
		extra = append(extra, id)
		ids = append(ids, id)
		if kind == "switch" {
			call(actor, "PATCH", "/cmdb/assets/"+id, map[string]any{"device_role": "leaf"}, "cross-unrelated-leaf", a["revision"], 200)
		}
		call(actor, "POST", "/cmdb/ci/"+id+"/project-assignments", map[string]any{"project_id": project, "valid_from": time.Now().UTC()}, "cross-assign-"+id, 0, 201)
	}
	for _, p := range []struct {
		asset, rack string
		u           float64
	}{{sourceIDs[0], extra[0], 1}, {extra[2], extra[0], 3}, {sourceIDs[1], extra[1], 1}, {sourceIDs[2], extra[1], 2}} {
		call(actor, "POST", "/cmdb/placements", map[string]any{"rack_ci_id": p.rack, "asset_ci_id": p.asset, "u_start": p.u, "u_height": 1, "mounting_face": "front", "fact_state": "planned", "valid_from": time.Now().UTC(), "evidence_ref": "fixture:cross-rack"}, "cross-placement-"+p.asset, 0, 201)
	}
	manifest := call(actor, "POST", "/cmdb/revisions", map[string]any{"project_id": project, "asset_ids": ids, "valid_at": time.Now().UTC(), "source_revision_ids": []string{"cross-rack-axis-fixture"}}, "cross-rack-capture", 0, 201)["data"].(map[string]any)
	query := "?project_id=" + project.String() + "&scope_type=project&cmdb_revision_id=" + manifest["cmdb_revision"].(map[string]any)["revision_id"].(string) + "&root_id=" + extra[0]
	for _, axes := range []string{"server_leaf", "rack_leaf", "port_pair"} {
		matrix := call(actor, "GET", "/topology/matrix"+query+"&axes="+axes+"&row_limit=100&column_limit=100", nil, "", 0, 200)
		rows, cols := map[string]bool{}, map[string]bool{}
		for _, v := range matrix["rows"].(map[string]any)["items"].([]any) {
			rows[v.(map[string]any)["id"].(string)] = true
		}
		for _, v := range matrix["columns"].(map[string]any)["items"].([]any) {
			cols[v.(map[string]any)["id"].(string)] = true
		}
		cells := matrix["cells"].([]any)
		if axes != "port_pair" && (len(cells) != 1 || len(cols) != 1 || !cols[sourceIDs[1]] || cols[extra[3]]) {
			t.Fatal("scoped matrix lost actual cross-rack leaf or loaded unrelated leaf", axes, matrix)
		}
		if axes == "server_leaf" && (!rows[sourceIDs[0]] || !rows[extra[2]] || len(rows) != 2) {
			t.Fatal("scope registered zero-connection server omitted", matrix)
		}
		if axes == "rack_leaf" && (!rows[extra[0]] || len(rows) != 1) {
			t.Fatal("rack axis substituted device identity", matrix)
		}
		visible := 0
		for _, v := range cells {
			cell := v.(map[string]any)
			if !rows[cell["row_id"].(string)] || !cols[cell["column_id"].(string)] {
				t.Fatal("unresolved boundary endpoint", cell)
			}
			members := call(actor, "GET", "/topology/connections"+query+"&member_query_ref="+url.QueryEscape(cell["member_query_ref"].(string)), nil, "", 0, 200)
			if members["coverage"].(map[string]any)["total"] != cell["connection_count"] {
				t.Fatal("cross-rack cell count/member identity mismatch", cell, members)
			}
			visible += len(members["items"].([]any))
		}
		coverage := matrix["coverage"].(map[string]any)
		if coverage["total"] != float64(3) || coverage["included"] != float64(visible) {
			t.Fatal("boundary axes changed scope denominator or omitted eligible members", axes, matrix)
		}
	}
}
