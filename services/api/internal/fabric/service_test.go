package fabric

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	f "keel/services/api/internal/fabricclient"
)

func TestIntentReferencesOnlyPinnedDevicesAndPlanes(t *testing.T) {
	a, p := uuid.New(), uuid.New()
	in := f.FabricPlanWrite{WorkspaceRevision: 1, ChangeNote: "Initial engineering intent", Planes: []f.FabricPlane{{PlaneId: p, Name: "Compute", Purpose: "compute", Technology: "ethernet"}}, Devices: []f.FabricDeviceIntent{{AssetId: a, PlaneId: p, Role: "leaf"}}}
	if err := validateIntent(in, []uuid.UUID{a}); err != nil {
		t.Fatal(err)
	}
	bad := in
	bad.Devices = append([]f.FabricDeviceIntent{}, in.Devices...)
	bad.Devices[0].AssetId = uuid.New()
	if validateIntent(bad, []uuid.UUID{a}) == nil {
		t.Fatal("accepted unrelated CI")
	}
	bad = in
	bad.Devices = append(append([]f.FabricDeviceIntent{}, in.Devices...), in.Devices[0])
	if validateIntent(bad, []uuid.UUID{a}) == nil {
		t.Fatal("accepted duplicate device/plane")
	}
	bad = in
	bad.Planes = append([]f.FabricPlane{}, in.Planes...)
	bad.Planes[0].Technology = "imaginary"
	if validateIntent(bad, []uuid.UUID{a}) == nil {
		t.Fatal("accepted undefined technology")
	}
}
func TestAssistantSchemaRestrictsReferenceScope(t *testing.T) {
	a, c := uuid.New(), uuid.New()
	var schema map[string]any
	if err := json.Unmarshal(assistantSchema([]uuid.UUID{a}, []uuid.UUID{c}), &schema); err != nil {
		t.Fatal(err)
	}
	properties := schema["properties"].(map[string]any)
	rec := properties["recommendations"].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)
	actual := rec["asset_ids"].(map[string]any)["items"].(map[string]any)["enum"].([]any)
	if len(actual) != 1 || actual[0] != a.String() {
		t.Fatal("asset allowlist lost")
	}
	var empty map[string]any
	json.Unmarshal(assistantSchema(nil, nil), &empty)
	r := empty["properties"].(map[string]any)["recommendations"].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)
	if r["knowledge_chunk_ids"].(map[string]any)["maxItems"] != float64(0) {
		t.Fatal("empty retrieval allowed fabricated citations")
	}
}
