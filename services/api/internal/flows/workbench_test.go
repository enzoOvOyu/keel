package flows

import (
	"encoding/json"
	"github.com/google/uuid"
	f "keel/services/api/internal/flowsclient"
	"net/http/httptest"
	"testing"
)

func TestWorkbenchCursorScope(t *testing.T) {
	p := uuid.New()
	r := httptest.NewRequest("GET", "/flows/workbench/flows?limit=2&q=example", nil)
	_, limit, key, e := wbWindow(r, p)
	if e != nil {
		t.Fatal(e)
	}
	page := wbPage([]any{1, 2}, 4, 0, limit, key)
	cursor := page["next_cursor"].(string)
	good := httptest.NewRequest("GET", "/flows/workbench/flows?limit=2&q=example&cursor="+cursor, nil)
	if offset, _, _, e := wbWindow(good, p); e != nil || offset != 2 {
		t.Fatal("cursor failed", offset, e)
	}
	if _, _, _, e := wbWindow(good, uuid.New()); e == nil {
		t.Fatal("cross-project cursor accepted")
	}
	bad := httptest.NewRequest("GET", "/flows/workbench/flows?limit=2&q=other&cursor="+cursor, nil)
	if _, _, _, e := wbWindow(bad, p); e == nil {
		t.Fatal("cross-filter cursor accepted")
	}
}
func TestWorkbenchGraphKeepsNativeClusterIdentity(t *testing.T) {
	raw := wbObject{"nodes": []any{wbObject{"uid": "task", "type": "GraphTask", "task": wbObject{"id": "parallel"}}}, "edges": []any{}, "clusters": []any{wbObject{"cluster": wbObject{"uid": "group", "relationType": "PARALLEL", "taskNode": wbObject{"task": wbObject{"id": "parallel"}}}, "nodes": []any{"task"}, "parents": []any{}, "start": "task", "end": "task"}}}
	projection := wbGraphProjection(raw, "source", 1)
	b, e := json.Marshal(projection)
	if e != nil {
		t.Fatal(e)
	}
	var typed f.WorkbenchGraph
	if e = json.Unmarshal(b, &typed); e != nil {
		t.Fatal(e)
	}
	if len(typed.Clusters) != 1 || typed.Clusters[0].ClusterId != "group" || typed.Nodes[0].NodeId != "task" {
		t.Fatal("native IDs lost")
	}
}
func TestWorkbenchFlowVersionMatchesSummary(t *testing.T) {
	v := wbObject{"id": "flow", "namespace": "project.ns", "revision": 1, "source": "id: flow\n"}
	if wbVersion(v)["etag"] != wbFlowSummary(v)["etag"] {
		t.Fatal("source/summary version differs")
	}
	if wbVersion(v)["source_hash"] == wbVersion(v)["etag"] {
		t.Fatal("content hash must be separate from resource version")
	}
	old := wbVersion(v)["etag"]
	v["revision"] = 2
	if old == wbVersion(v)["etag"] {
		t.Fatal("revision change not reflected")
	}
}
func TestWorkbenchFileReferencesAreProjectBound(t *testing.T) {
	t.Setenv("KEEL_SECRET_MASTER_KEY", "local-fixture-key")
	p := uuid.New()
	token := wbRef(p, "namespace", "/script.sh", "3")
	if values, e := wbParseRef(p, "namespace", token); e != nil || len(values) != 2 || values[1] != "3" {
		t.Fatal("file reference lost")
	}
	if _, e := wbParseRef(uuid.New(), "namespace", token); e == nil {
		t.Fatal("cross-project reference accepted")
	}
	if _, e := wbParseRef(p, "execution", token); e == nil {
		t.Fatal("cross-resource reference accepted")
	}
}
