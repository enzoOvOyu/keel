package fabric

import (
	"slices"
	"testing"

	"github.com/google/uuid"
	f "keel/services/api/internal/fabricclient"
)

func TestConfirmedRoCEComputeForwardingAndECMP(t *testing.T) {
	leaf, storage := uuid.New(), uuid.New()
	routed, bridged, ipv6Only := uuid.New(), uuid.New(), uuid.New()
	revision := uuid.New()
	vlan, one := 101, 1
	impl := f.FabricImplementationPlan{
		CmdbRevisionId: revision,
		ScopedPortIds:  &map[string][]uuid.UUID{leaf.String(): {routed, bridged, ipv6Only}},
		DomainScopes:   &map[string][]uuid.UUID{"roce": {leaf, storage}},
	}
	plan := f.FabricPlan{ScopePlans: &[]f.FabricScopedImplementation{
		{Scope: &f.FabricPlanScope{Purpose: "gpu_compute", NetworkGroups: []f.FabricReviewNetworkGroup{{Role: textPointer("compute_leaf"), AssetIds: []uuid.UUID{leaf}}}}, Implementation: impl},
		{Scope: &f.FabricPlanScope{Purpose: "storage"}, Implementation: impl},
	}}
	scope := computeRoutingScopes(plan, revision, map[uuid.UUID]bool{leaf: true})[leaf]
	source := f.FabricNetworkConfiguration{
		Addressing: &[]f.FabricInterfaceAddressTarget{
			{Purpose: "interface", InterfaceName: "swp1", Addresses: []string{"192.0.2.1/31"}},
			{Purpose: "interface", InterfaceName: "swp2", Addresses: []string{"192.0.2.3/31"}},
			{Purpose: "interface", InterfaceName: "swp3", Addresses: []string{"2001:db8::1/64"}},
			{Purpose: "management", InterfaceName: "eth0", Addresses: []string{"192.0.2.5/31"}},
			{Purpose: "interface", InterfaceName: "swp9", Addresses: []string{"192.0.2.9/31"}},
		},
		Ports: &[]f.FabricPortConfig{{PortId: bridged, Switchport: &f.FabricSwitchportIntent{Mode: "access", AccessVlan: &vlan}}},
		Routing: &f.FabricRoutingConfig{Vrf: "default", RouterId: "192.0.2.1", LocalAsn: 64512,
			Peers: []f.FabricBGPPeer{{Peer: "192.0.2.0", RemoteAsn: 64513}, {Peer: "192.0.2.2", RemoteAsn: 64514}}},
	}
	names := map[uuid.UUID]string{routed: "swp1", bridged: "swp2", ipv6Only: "swp3"}
	config := applyComputeRoutingScope(source, scope, names)
	for _, target := range *config.Addressing {
		if (target.Ipv4Forwarding != nil) != (target.InterfaceName == "swp1") {
			t.Fatalf("unexpected forwarding target: %+v", target)
		}
	}
	commands, err := configurationCommands(config, names)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range [][]string{
		{"nv", "set", "interface", "swp1", "ipv4", "forward", "enabled"},
		{"nv", "set", "vrf", "default", "router", "bgp", "path-selection", "multipath", "aspath-ignore", "enabled"},
	} {
		if !slices.ContainsFunc(commands, func(cmd []string) bool { return slices.Equal(cmd, want) }) {
			t.Fatalf("missing %v", want)
		}
	}
	if source.Routing.EbgpMultipathRelax != nil || (*source.Addressing)[0].Ipv4Forwarding != nil {
		t.Fatal("preview altered the saved planning target")
	}
	config.Routing.EbgpMultipathRelax = nil
	config.Routing.EcmpPaths = &one
	config = applyComputeRoutingScope(config, scope, names)
	if config.Routing.EbgpMultipathRelax != nil {
		t.Fatal("explicit single path must stay single path")
	}
}
