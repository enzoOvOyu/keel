package cmdb

import (
	"github.com/google/uuid"
	"net/url"
	"reflect"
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
