package fabric

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"io"
	f "keel/services/api/internal/fabricclient"
	"testing"
)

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
