package fabric

import (
	"reflect"
	"slices"
	"testing"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
)

func TestNativeSwitchPlanningProfilesAndCommands(t *testing.T) {
	for _, test := range []struct {
		model, adapter, train, observedVersion, portName string
		portCommand                                      []string
	}{
		{"NVIDIA QM9700", mlnxAdapter, "3.12", "3.12.5000", "IB1/1/2", []string{"interface", "ib", "1/1/2", "no", "shutdown"}},
		{"N9K-C93108TC-FX", nxosAdapter, "10.4", "10.4(3)F", "Ethernet1/1", []string{"interface", "Ethernet1/1"}},
	} {
		t.Run(test.adapter, func(t *testing.T) {
			rev, port := uuid.New(), uuid.New()
			asset := cm.CmdbAsset{AssetType: "switch", ModelName: &test.model, ModelRevisionId: &rev}
			workspace := f.FabricWorkspace{ProjectId: uuid.New()}
			for _, domain := range []string{"baseline", "port"} {
				profile, ok := referencePlanningProfile(workspace, asset, domain)
				if !ok || string(profile.Adapter) != test.adapter || profile.NosVersionPrefix != test.train {
					t.Fatalf("incorrect adapter profile for %s: %+v", domain, profile)
				}
			}
			if _, ok := referencePlanningProfile(workspace, asset, "roce"); ok {
				t.Fatal("native management/IB switch selected an Ethernet RoCE profile")
			}
			if !cliVersionMatches(test.adapter, test.train, test.observedVersion) || cliVersionMatches(test.adapter, test.train, test.train+"0") {
				t.Fatal("version detection confused different NOS trains")
			}
			hostname := "leaf-01"
			up := f.FabricPortConfigAdminState("up")
			ports := []f.FabricPortConfig{{PortId: port, AdminState: &up}}
			vrf := "mgmt"
			addresses := []f.FabricInterfaceAddressTarget{{Purpose: "management", InterfaceName: "eth0", Vrf: &vrf, Addresses: []string{"192.0.2.1/24"}}}
			config := nativeManagementAddressing(test.adapter, f.FabricNetworkConfiguration{
				Baseline: &f.FabricBaselineConfig{Hostname: &hostname}, Ports: &ports, Addressing: &addresses,
			})
			if got := (*config.Addressing)[0]; got.InterfaceName != "mgmt0" || got.Vrf != nil || addresses[0].InterfaceName != "eth0" {
				t.Fatalf("Cumulus defaults leaked into native addressing: %+v", got)
			}
			var target f.FabricConfigTarget
			_, commands := compileDeviceModulesFor(test.adapter, config, map[uuid.UUID]string{port: test.portName}, &target)
			script := renderConfigurationScript(test.adapter, commands)
			roundtrip, err := parseReviewedCommandsFor(test.adapter, script)
			if err != nil || !reflect.DeepEqual(roundtrip, commands) ||
				!slices.ContainsFunc(commands, func(cmd []string) bool { return slices.Equal(cmd, test.portCommand) }) {
				t.Fatalf("incorrect command round trip: %q, %v", script, err)
			}
			if _, err := parseReviewedCommandsFor(test.adapter, "nv set system hostname unexpected"); err == nil {
				t.Fatal("native adapter accepted an unrelated NOS command")
			}
		})
	}
}
