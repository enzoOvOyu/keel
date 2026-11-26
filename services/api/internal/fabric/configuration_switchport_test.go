package fabric

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
)

func TestSwitchportCommandsCompileAccessAndSharedBondTrunk(t *testing.T) {
	member1, member2, access := uuid.New(), uuid.New(), uuid.New()
	bond := "bond1"
	tagged := []int{212, 210, 211}
	native, accessVLAN := 200, 101
	trunk := f.FabricSwitchportIntent{Mode: "trunk", AllowedVlans: &tagged, NativeVlan: &native}
	ports := []f.FabricPortConfig{
		{PortId: member1, BondName: &bond, Switchport: &trunk},
		{PortId: member2, BondName: &bond, Switchport: &trunk},
		{PortId: access, Switchport: &f.FabricSwitchportIntent{Mode: "access", AccessVlan: &accessVLAN}},
	}
	names := map[uuid.UUID]string{member1: "swp1", member2: "swp2", access: "swp3"}
	commands, err := configurationCommands(f.FabricNetworkConfiguration{Ports: &ports}, names)
	if err != nil {
		t.Fatal(err)
	}
	actual := []string{}
	for _, args := range commands {
		actual = append(actual, strings.Join(args, " "))
	}
	want := []string{
		"nv set interface bond1 bond member swp1",
		"nv set interface bond1 bond member swp2",
		"nv set bridge domain br_default type vlan-aware",
		"nv set bridge domain br_default vlan 101,200,210-212",
		"nv set interface bond1 bridge domain br_default",
		"nv unset interface bond1 bridge domain br_default vlan 1-4094",
		"nv unset interface bond1 bridge domain br_default access",
		"nv set interface bond1 bridge domain br_default vlan 210-212",
		"nv set interface bond1 bridge domain br_default untagged 200",
		"nv set interface swp3 bridge domain br_default",
		"nv unset interface swp3 bridge domain br_default vlan 1-4094",
		"nv unset interface swp3 bridge domain br_default untagged",
		"nv set interface swp3 bridge domain br_default access 101",
	}
	if !slices.Equal(actual, want) || !slices.Equal(tagged, []int{212, 210, 211}) {
		t.Fatalf("unexpected VLAN commands or mutated intent: %v", actual)
	}
	conflict := trunk
	conflict.NativeVlan = nil
	ports[1].Switchport = &conflict
	if _, err := configurationCommands(f.FabricNetworkConfiguration{Ports: &ports}, names); err == nil {
		t.Fatal("conflicting VLAN intents for the same bond were accepted")
	}
}

func TestSwitchportWritebackOnlyUsesConfirmedReadback(t *testing.T) {
	port := uuid.New()
	bridge := "br_default"
	tagged := []int{312, 310}
	wanted := []f.FabricPortConfig{{PortId: port, Switchport: &f.FabricSwitchportIntent{Mode: "trunk", AllowedVlans: &tagged}}}
	measured := []f.FabricPortConfig{{PortId: port, Switchport: &f.FabricSwitchportIntent{Mode: "trunk", BridgeName: &bridge, AllowedVlans: &tagged}}}
	expected := f.FabricNetworkConfiguration{Ports: &wanted}
	result := f.FabricConfiguredTarget{Status: "success", Configuration: f.FabricNetworkConfiguration{Ports: &measured}}
	actual, err := cmdbObservedConfiguration(result, observedSwitchports(result, expected))
	if err != nil || actual.Ports == nil || (*actual.Ports)[0].Switchport != nil {
		t.Fatal("uncorroborated VLAN payload became CMDB fact", actual, err)
	}
	checks := []f.FabricOperationalCheck{{Code: "switchport_vlan", Checked: 1}}
	result.OperationalChecks = &checks
	actual, err = cmdbObservedConfiguration(result, observedSwitchports(result, expected))
	if err != nil || actual.Ports == nil {
		t.Fatal(err)
	}
	vlan := (*actual.Ports)[0].Switchport
	if vlan == nil || vlan.BridgeName != bridge || vlan.AllowedVlans == nil || !slices.Equal(*vlan.AllowedVlans, []int{310, 312}) {
		t.Fatal("missing measured VLAN configuration", vlan)
	}
}

func TestSwitchportDiffRequiresExactNativeAndTaggedMembership(t *testing.T) {
	port := uuid.New()
	tagged, unordered := []int{200, 201}, []int{201, 200}
	native := 1
	bridge := "br_default"
	wantPorts := []f.FabricPortConfig{{PortId: port, Switchport: &f.FabricSwitchportIntent{Mode: "trunk", AllowedVlans: &tagged}}}
	want := f.FabricNetworkConfiguration{Ports: &wantPorts}
	readback := f.FabricSwitchportIntent{Mode: "trunk", BridgeName: &bridge, AllowedVlans: &unordered, NativeVlan: &native}
	measured := map[uuid.UUID]*f.FabricSwitchportIntent{port: &readback}
	actual, err := configurationWithSwitchports(cm.CmdbNetworkConfiguration{}, want, measured)
	if err != nil || configurationMatches(actual, want) {
		t.Fatal("extra native VLAN passed verification", err)
	}
	readback.NativeVlan = nil
	if !configurationMatches(actual, want) {
		t.Fatal("identical tagged membership in a different order failed verification")
	}
	measured[port] = nil
	actual, err = configurationWithSwitchports(cm.CmdbNetworkConfiguration{}, want, measured)
	if err != nil || configurationMatches(actual, want) {
		t.Fatal("absent readback passed verification", err)
	}
	if _, err := normalizedSwitchport(f.FabricSwitchportIntent{Mode: "trunk", AllowedVlans: &tagged, NativeVlan: &tagged[0]}); err == nil {
		t.Fatal("a VLAN was accepted as both native and tagged")
	}
	commands, err := configurationCommands(want, map[uuid.UUID]string{port: "swp1"})
	if err != nil || !slices.ContainsFunc(commands, func(command []string) bool {
		return slices.Equal(command, []string{"nv", "set", "interface", "swp1", "bridge", "domain", "br_default", "untagged", "none"})
	}) {
		t.Fatal("tagged-only trunk inherited the bridge PVID", err)
	}

	result := f.FabricConfiguredTarget{Status: "success", ObservedAt: time.Now()}
	if switchportsVerified(result, want) {
		t.Fatal("a transport-success result passed without the switchport coverage check")
	}
	read := observedSwitchports(result, want)
	if read == nil {
		t.Fatal("unknown readback lost its covered port identity")
	}
	if value, exists := read.Ports[port]; !exists || value != nil {
		t.Fatal("unknown readback must supersede an older verified value")
	}
	var resultConfiguration f.FabricNetworkConfiguration
	if err := json.Unmarshal(jsonBytes(want), &resultConfiguration); err != nil {
		t.Fatal(err)
	}
	checks := []f.FabricOperationalCheck{{Code: "switchport_vlan", Status: "pass", Checked: 1, Passed: 1}}
	result.Configuration, result.OperationalChecks = resultConfiguration, &checks
	if !switchportsVerified(result, want) || observedSwitchports(result, want).Ports[port] == nil {
		t.Fatal("measured exact membership did not verify")
	}
}

func TestSwitchportBridgeMoveUsesOnlyObservedMember(t *testing.T) {
	port, unrelated := uuid.New(), uuid.New()
	oldBridge, newBridge := "br_old", "br_new"
	vlan := 200
	old := f.FabricSwitchportIntent{Mode: "access", BridgeName: &oldBridge, AccessVlan: &vlan}
	target := f.FabricSwitchportIntent{Mode: "access", BridgeName: &newBridge, AccessVlan: &vlan}
	ports := []f.FabricPortConfig{{PortId: port, Switchport: &target}}
	moves := switchportBridgeMoves(
		f.FabricNetworkConfiguration{Ports: &ports},
		cm.CmdbNetworkConfiguration{},
		map[uuid.UUID]string{port: "swp1", unrelated: "swp2"},
		map[uuid.UUID]*f.FabricSwitchportIntent{port: &old, unrelated: &old},
	)
	if len(moves) != 1 || strings.Join(moves[0], " ") != "nv unset interface swp1 bridge domain br_old" {
		t.Fatalf("move touched unrelated or unmeasured membership: %v", moves)
	}
}
