package cmdb

import (
	"github.com/google/uuid"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

type topologyTestCall func(uuid.UUID, string, string, any, string, any, int) map[string]any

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
	matrix := call(owner, "GET", "/topology/matrix"+query+"&axes=port_pair&row_limit=3&column_limit=3", nil, "", 0, 200)
	if matrix["window_complete"] != true || matrix["rows"].(map[string]any)["total"] != float64(3) || matrix["columns"].(map[string]any)["total"] != float64(3) {
		t.Fatal("zero-connection axis omitted", matrix)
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
