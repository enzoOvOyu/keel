package fabric

import (
	"encoding/json"
	"github.com/google/uuid"
	f "keel/services/api/internal/fabricclient"
	"testing"
)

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
