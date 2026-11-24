package fabric

import (
	"reflect"
	"slices"
	"testing"

	"github.com/google/uuid"
	f "keel/services/api/internal/fabricclient"
)

func TestScopedCommandsMergeSharedDevicePorts(t *testing.T) {
	uplink, accessA, accessB := uuid.New(), uuid.New(), uuid.New()
	accessVLAN := 30
	tagsA, tagsB := []int{10, 30}, []int{20, 30}
	device := &scopedDeviceConfiguration{}
	first := []f.FabricPortConfig{
		{PortId: uplink, Switchport: &f.FabricSwitchportIntent{Mode: "trunk", AllowedVlans: &tagsA}},
		{PortId: accessA, Switchport: &f.FabricSwitchportIntent{Mode: "access", AccessVlan: &accessVLAN}},
	}
	second := []f.FabricPortConfig{
		{PortId: uplink, Switchport: &f.FabricSwitchportIntent{Mode: "trunk", AllowedVlans: &tagsB}},
		{PortId: accessB, Switchport: &f.FabricSwitchportIntent{Mode: "access", AccessVlan: &accessVLAN}},
	}
	for _, ports := range [][]f.FabricPortConfig{first, second} {
		if issues := device.add("port", f.FabricNetworkConfiguration{Ports: &ports}); len(issues) > 0 {
			t.Fatalf("compatible scopes reported a conflict: %v", issues)
		}
	}
	merged := *device.configuration().Ports
	if len(merged) != 3 {
		t.Fatalf("scope merge lost or duplicated a port: %v", merged)
	}
	index := slices.IndexFunc(merged, func(port f.FabricPortConfig) bool { return port.PortId == uplink })
	if index == -1 || !slices.Equal(*merged[index].Switchport.AllowedVlans, []int{10, 20, 30}) {
		t.Fatalf("shared trunk did not carry the agreed tagged VLANs: %v", merged)
	}
	conflict := []f.FabricPortConfig{{PortId: uplink, Switchport: &f.FabricSwitchportIntent{Mode: "access", AccessVlan: &accessVLAN}}}
	if issues := device.add("port", f.FabricNetworkConfiguration{Ports: &conflict}); len(issues) != 1 {
		t.Fatalf("incompatible shared port was not isolated: %v", issues)
	}
	if kept := *device.configuration().Ports; len(kept) != 2 || slices.ContainsFunc(kept, func(port f.FabricPortConfig) bool { return port.PortId == uplink }) {
		t.Fatalf("conflict removed unrelated ports or left conflicting command: %v", kept)
	}
}

func TestScopedCommandsKeepSelectedTargetsAcrossConfirmedPlans(t *testing.T) {
	revision, shared, compute, oob := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	branches := []f.FabricScopedImplementation{
		{ScopeKey: "compute", Implementation: f.FabricImplementationPlan{CmdbRevisionId: revision, TargetAssetIds: []uuid.UUID{compute, shared}}},
		{ScopeKey: "oob", Implementation: f.FabricImplementationPlan{CmdbRevisionId: revision, TargetAssetIds: []uuid.UUID{oob, shared}}},
		{ScopeKey: "stale", Implementation: f.FabricImplementationPlan{CmdbRevisionId: uuid.New()}},
	}
	plan := f.FabricPlan{Implementation: &f.FabricImplementationPlan{CmdbRevisionId: revision, TargetAssetIds: []uuid.UUID{shared, compute, oob}}, ScopePlans: &branches}
	key := "oob"
	targets, sources, err := configurationPlanScope(plan, revision, &key)
	if err != nil || !slices.Equal(targets, []uuid.UUID{oob, shared}) || !reflect.DeepEqual(sources, []f.FabricImplementationPlan{branches[0].Implementation, branches[1].Implementation}) {
		t.Fatalf("wrong scope targets or merged sources: %v %v %v", targets, sources, err)
	}
}

func TestScopedDeliveryComparesTheTargetsOwnPlan(t *testing.T) {
	compute, oob := uuid.New(), uuid.New()
	newBranch := func(key string, asset, port uuid.UUID) f.FabricScopedImplementation {
		ports := map[string][]uuid.UUID{asset.String(): {port}}
		return f.FabricScopedImplementation{ScopeKey: key, Implementation: f.FabricImplementationPlan{
			TargetAssetIds: []uuid.UUID{asset}, ScopedPortIds: &ports,
		}}
	}
	gpu := newBranch("gpu", compute, uuid.New())
	old := []f.FabricScopedImplementation{gpu, newBranch("oob", oob, uuid.New())}
	next := []f.FabricScopedImplementation{gpu, newBranch("oob", oob, uuid.New())}
	before := planTargetSignatures(f.FabricPlan{Revision: 5, ScopePlans: &old})
	after := planTargetSignatures(f.FabricPlan{Revision: 6, ScopePlans: &next})
	if before[compute] == "" || before[compute] != after[compute] || before[oob] == after[oob] {
		t.Fatalf("an unrelated scope update must retain the unchanged target signature")
	}
}
