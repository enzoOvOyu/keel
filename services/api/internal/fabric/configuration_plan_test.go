package fabric

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"io"
	"keel/services/api/internal/cmdb"
	f "keel/services/api/internal/fabricclient"
	"slices"
	"strings"
	"testing"
)

func TestCumulusCommandGenerationUsesValidHostnameAndNamedBond(t *testing.T) {
	asset := uuid.MustParse("795cf85e-3c64-468e-b290-622463d2846e")
	if got := configurationHostname("rack-leaf-01", asset); got != "rack-leaf-01" {
		t.Fatalf("valid registered name changed to %q", got)
	}
	want := "GB200-GPU-00001-management-tor-002-795cf85e3c64"
	if got := configurationHostname("GB200-GPU-00001/management-tor-002", asset); got != want {
		t.Fatalf("invalid rack path generated hostname %q", got)
	}
	for _, input := range []string{"管理交换机", strings.Repeat("a", 90)} {
		if got := configurationHostname(input, asset); !validConfigurationHostname(got) || len(got) > 64 {
			t.Fatalf("invalid hostname %q generated from %q", got, input)
		}
	}
	invalid := "rack/leaf"
	if _, err := configurationCommands(f.FabricNetworkConfiguration{Baseline: &f.FabricBaselineConfig{Hostname: &invalid}}, nil); err == nil {
		t.Fatal("invalid explicit hostname compiled into a device command")
	}
	bond := "storage-lag"
	portA, portB := uuid.New(), uuid.New()
	ports := []f.FabricPortConfig{{PortId: portA, BondName: &bond}, {PortId: portB, BondName: &bond}}
	commands, err := configurationCommands(f.FabricNetworkConfiguration{Ports: &ports}, map[uuid.UUID]string{portA: "swp1", portB: "swp2"})
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, command := range commands {
		got = append(got, strings.Join(command, " "))
	}
	if !slices.Equal(got, []string{
		"nv set interface storage-lag type bond",
		"nv set interface storage-lag bond member swp1",
		"nv set interface storage-lag bond member swp2",
	}) {
		t.Fatal("named bond must declare its type once before both members", got)
	}
}

func TestCumulusBGPAddressFamiliesAndAdvertisedPrefixes(t *testing.T) {
	var target f.FabricNetworkConfiguration
	if err := json.Unmarshal([]byte(`{"routing":{"vrf":"fabric","local_asn":65100,"router_id":"192.0.2.1","peers":[],"ipv4_unicast_enabled":true,"advertised_ipv4_prefixes":["192.0.2.0/24"],"advertised_ipv6_prefixes":["2001:DB8::/48"]}}`), &target); err != nil {
		t.Fatal(err)
	}
	commands, err := configurationCommands(target, nil)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, command := range commands {
		lines = append(lines, strings.Join(command, " "))
	}
	for _, line := range []string{
		"nv set vrf fabric router bgp address-family ipv4-unicast state enabled",
		"nv set vrf fabric router bgp address-family ipv4-unicast network 192.0.2.0/24",
		"nv set vrf fabric router bgp address-family ipv6-unicast state enabled",
		"nv set vrf fabric router bgp address-family ipv6-unicast network 2001:db8::/48",
	} {
		if !slices.Contains(lines, line) {
			t.Fatal("missing explicit NVUE command", line, lines)
		}
	}
	observed := *target.Routing
	observed.AdvertisedIpv6Prefixes = &[]string{"2001:db8:1::/48", "2001:db8::/48"}
	if !configurationMatches(f.FabricNetworkConfiguration{Routing: &observed}, target) {
		t.Fatal("canonical prefix comparison rejected an extra existing route")
	}
	observed.AdvertisedIpv6Prefixes = nil
	if configurationMatches(f.FabricNetworkConfiguration{Routing: &observed}, target) {
		t.Fatal("missing observed prefix incorrectly passed")
	}
	target.Routing.AdvertisedIpv4Prefixes = &[]string{"192.0.2.1/24"}
	if _, err := configurationCommands(target, nil); err == nil {
		t.Fatal("host bits were silently rounded in a BGP advertisement")
	}
}

func TestEngineeringDispatchKeepsLargeDeviceCommandsInOneTarget(t *testing.T) {
	commands := make([][]string, 0, 6*128)
	for port := 1; port <= 128; port++ {
		name := fmt.Sprintf("swp%d", port)
		for _, field := range []string{"state", "speed", "fec", "breakout", "mtu", "description"} {
			commands = append(commands, []string{"nv", "set", "interface", name, "link", field, "representative-reviewed-value"})
		}
	}
	payload := map[string]any{"commands": commands, "asset_id": uuid.New(), "adapter": "cumulus-nvue-5.16.v1"}
	raw, err := json.Marshal(payload)
	if err != nil || len(raw) <= 32768 {
		t.Fatalf("fixture must exceed the target limit: %d, %v", len(raw), err)
	}
	packed, err := packConfigurationInput(payload)
	if err != nil {
		t.Fatal(err)
	}
	encoded, ok := packed["fabric_input_gzip"].(string)
	if !ok || len(encoded) >= 32768 {
		t.Fatal("the exact command set must fit in one target envelope")
	}
	reader, err := gzip.NewReader(base64.NewDecoder(base64.StdEncoding, bytes.NewBufferString(encoded)))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	decoded, err := io.ReadAll(reader)
	if err != nil || !bytes.Equal(raw, decoded) {
		t.Fatal("dispatch changed the frozen payload", err)
	}
}

func TestDeviceCompilationKeepsCompleteModulesAndDependencyOrder(t *testing.T) {
	port := uuid.New()
	host := "leaf-01"
	mtu := 9216
	ports := []f.FabricPortConfig{{PortId: port, Mtu: &mtu}}
	c := f.FabricNetworkConfiguration{Baseline: &f.FabricBaselineConfig{Hostname: &host}, Ports: &ports, Routing: &f.FabricRoutingConfig{Vrf: "default"}, Roce: &f.FabricRoCEConfig{Mode: "lossless"}}
	target := f.FabricConfigTarget{}
	valid, commands := compileDeviceModules(c, map[uuid.UUID]string{port: "swp1"}, &target)
	if len(commands) != 3 || commands[0][2] != "system" || commands[1][2] != "interface" || commands[2][2] != "qos" {
		t.Fatal("lost a valid module or dependency order", commands)
	}
	if valid.Routing != nil || valid.Roce == nil || target.ModuleIssues == nil || len(*target.ModuleIssues) != 1 || (*target.ModuleIssues)[0].Domain != "routing" {
		t.Fatal("missing route blocked other modules or silently passed", valid, target.ModuleIssues)
	}
}
func TestDeviceCompilationMissingPortDoesNotDiscardLosslessOrHostname(t *testing.T) {
	host := "leaf-02"
	mtu := 9216
	ports := []f.FabricPortConfig{{PortId: uuid.New(), Mtu: &mtu}}
	c := f.FabricNetworkConfiguration{Baseline: &f.FabricBaselineConfig{Hostname: &host}, Ports: &ports, Roce: &f.FabricRoCEConfig{Mode: "lossless"}}
	target := f.FabricConfigTarget{}
	valid, commands := compileDeviceModules(c, nil, &target)
	if len(commands) != 2 || valid.Ports != nil || target.ModuleIssues == nil || (*target.ModuleIssues)[0].Domain != "port" {
		t.Fatal("missing port discarded entire device", commands)
	}
}

func TestCumulusRoCECommandsFollowReleasedPrioritiesAndECN(t *testing.T) {
	ecn := false
	config := f.FabricNetworkConfiguration{Roce: &f.FabricRoCEConfig{
		Mode: "lossless", PfcPriorities: &[]int{4}, EcnEnabled: &ecn,
		TrafficMark: &f.KickoffTrafficMark{Field: "dscp", Value: 26, Priority: 4},
	}}
	target := f.FabricConfigTarget{}
	compiled, commands := compileDeviceModulesFor(cumulusAdapter, config, nil, &target)
	want := []string{
		"nv set qos roce mode lossless",
		"nv set qos pfc default-global switch-priority 4",
		"nv set qos egress-queue-mapping default-global switch-priority 4 traffic-class 3",
		"nv set qos egress-queue-mapping default-global switch-priority 3 traffic-class 0",
		"nv set qos mapping default-global trust l3",
		"nv set qos mapping default-global dscp 26 switch-priority 4",
		"nv set qos congestion-control default-global traffic-class 3 ecn disable",
	}
	var got []string
	for _, command := range commands {
		got = append(got, strings.Join(command, " "))
	}
	if compiled.Roce == nil || target.ModuleIssues != nil || !slices.Equal(got, want) {
		t.Fatalf("unexpected RoCE commands or issues: %v, %v", got, target.ModuleIssues)
	}
	t.Logf("regenerated RoCEv2 preview:\n%s", strings.Join(got, "\n"))

	// A marking that would steer traffic away from the data queue should surface
	// as a module issue, with no partial RoCE target in the change.
	config.Roce.TrafficMark.Priority = 3
	target = f.FabricConfigTarget{}
	compiled, commands = compileDeviceModulesFor(cumulusAdapter, config, nil, &target)
	if compiled.Roce != nil || len(commands) != 0 || target.ModuleIssues == nil ||
		len(*target.ModuleIssues) != 1 || (*target.ModuleIssues)[0].Domain != "roce" {
		t.Fatalf("conflicting priority was compiled: %v, %v", commands, target.ModuleIssues)
	}
}

func TestStageCumulusBreakoutTargetsObservedParentThenObservedChildren(t *testing.T) {
	parent, a, b, native := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	speed := f.FabricPortConfigSpeed("400G")
	ports := []f.FabricPortConfig{{PortId: a, Speed: &speed}, {PortId: b, Speed: &speed}, {PortId: native, Speed: &speed}}
	config := f.FabricNetworkConfiguration{Ports: &ports}
	cages := map[uuid.UUID]cmdb.FabricBreakoutCage{
		a: {ParentPortID: parent, ChannelCount: 2},
		b: {ParentPortID: parent, ChannelCount: 2},
	}
	current := cmdb.NetworkConfigurationState{PortNames: map[uuid.UUID]string{parent: "swp1", native: "swp3"}}
	target := f.FabricConfigTarget{}
	staged := stageCumulusBreakout(config, current, cages, &target)
	valid, commands := compileDeviceModules(staged, current.PortNames, &target)
	if len(commands) != 2 || len(*valid.Ports) != 2 || (*valid.Ports)[1].PortId != parent ||
		!slices.Equal(commands[1], []string{"nv", "set", "interface", "swp1", "link", "breakout", "2x"}) {
		t.Fatalf("expected the known native port and the parent mode once, got %v", commands)
	}
	if target.ModuleIssues == nil || len(*target.ModuleIssues) != 1 || (*target.ModuleIssues)[0].Code != "BREAKOUT_REDISCOVERY_REQUIRED" {
		t.Fatalf("missing channel continuation: %#v", target.ModuleIssues)
	}
	current.PortNames[a], current.PortNames[b] = "swp1s0", "swp1s1"
	target = f.FabricConfigTarget{}
	observed := stageCumulusBreakout(config, current, cages, &target)
	valid, commands = compileDeviceModules(observed, current.PortNames, &target)
	if len(commands) != 3 || len(*valid.Ports) != 3 || commands[0][3] != "swp1s0" || commands[1][3] != "swp1s1" || target.ModuleIssues != nil {
		t.Fatalf("expected stable channel settings after discovery: %v", commands)
	}
}

func TestAssignmentResolutionPreservesExactDevicePortsAndDoesNotMutateProfile(t *testing.T) {
	a, b, p1, p2 := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	mtu := 9216
	profile := f.FabricConfigProfile{Domain: "port", PortDefaults: &f.FabricPortSettings{Mtu: &mtu}}
	assignment := f.FabricPlanAssignment{Domain: "port", AssetIds: []uuid.UUID{a, b}, DeviceTargets: &[]f.FabricPlanDeviceTarget{{AssetId: a, PortIds: &[]uuid.UUID{p2}}}}
	config, _, issue := assignmentDeviceConfiguration(assignment, profile, a, []uuid.UUID{p1})
	if issue != "" || config.Ports == nil || len(*config.Ports) != 1 || (*config.Ports)[0].PortId != p2 {
		t.Fatal("explicit per-device port override lost", config, issue)
	}
	var baseline f.FabricNetworkConfiguration
	_ = json.Unmarshal([]byte(`{"baseline":{"hostname":"template-host"}}`), &baseline)
	profile.Target = baseline
	assignment.Domain = "baseline"
	_, _, _ = assignmentDeviceConfiguration(assignment, profile, a, nil)
	if *profile.Target.Baseline.Hostname != "template-host" {
		t.Fatal("resolving one device mutated the immutable template")
	}
}
