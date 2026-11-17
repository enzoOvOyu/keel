package fabric

import (
	"github.com/google/uuid"
	f "keel/services/api/internal/fabricclient"
	"testing"
)

func TestIntentDeviceScope(t *testing.T) {
	a, b, plane, other, group := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	tier := "leaf"
	p := f.FabricPlan{Devices: []f.FabricDeviceIntent{{AssetId: a, PlaneId: plane, Role: "leaf", Tier: &tier, GroupId: &group}, {AssetId: a, PlaneId: other, Role: "management"}, {AssetId: b, PlaneId: plane, Role: "spine"}}}
	if got := intentDeviceScope(p, "", "", "", ""); got != nil {
		t.Fatal("unfiltered scope must retain full release semantics")
	}
	if got := intentDeviceScope(p, plane.String(), "leaf", "leaf", group.String()); len(got) != 1 || got[0] != a {
		t.Fatalf("wrong conjunctive scope: %v", got)
	}
	if got := intentDeviceScope(p, plane.String(), "management", "", ""); got == nil || len(got) != 0 {
		t.Fatal("no matches must be an explicit empty selection, never fallback to all devices")
	}
	if got := intentDeviceScope(p, "", "leaf", "", ""); len(got) != 1 {
		t.Fatal("device IDs must remain distinct")
	}
}
