package planning

import (
	"fmt"
	"testing"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

func TestB300ReferenceWiringUsesRailGroupsAtDifferentScales(t *testing.T) {
	serverID, switchID := uuid.New(), uuid.New()
	template := func(path string) cm.CmdbPortTemplate {
		return cm.CmdbPortTemplate{Name: path, TemplatePath: path, PortKind: "ethernet",
			SupportedSpeedBps: []int{800000000000},
			BreakoutModes:     &[]cm.CmdbBreakoutMode{{ModeName: "2x400G", ChildCount: 2, ChildSpeedBps: 400000000000}}}
	}
	var serverPorts, switchPorts []cm.CmdbPortTemplate
	for n := 1; n <= 8; n++ {
		serverPorts = append(serverPorts, template(fmt.Sprintf("cluster/OSFP%d", n)))
	}
	for n := 1; n <= 64; n++ {
		switchPorts = append(switchPorts, template(fmt.Sprintf("ports/%d", n)))
	}
	models := map[uuid.UUID]cm.CmdbModelRevision{
		serverID: {ModelRevisionId: serverID, PortTemplates: &serverPorts},
		switchID: {ModelRevisionId: switchID, PortTemplates: &switchPorts},
	}
	for _, tc := range []struct {
		reference             string
		nodes, leaves, spines int
	}{
		{"hgx-b300", 32, 8, 4}, {"hgx-b300", 48, 16, 6}, {"hgx-b300", 64, 16, 8}, {"hgx-b300", 128, 32, 16},
		{"dgx-b300-spectrum", 2, 2, 2}, {"dgx-b300-spectrum", 64, 16, 8},
	} {
		t.Run(fmt.Sprintf("%s/%d", tc.reference, tc.nodes), func(t *testing.T) {
			proposal := c.KickoffEngineeringProposal{ReferenceId: tc.reference, PatternIds: []string{"ethernet-dual-plane"}}
			if tc.reference == "dgx-b300-spectrum" {
				server := models[serverID]
				server.ModelId = uuid.MustParse("22d2d008-7f9a-53a9-be9d-9c204bb69193")
				models[serverID] = server
			}
			in := c.KickoffInteractiveInput{DeviceGroups: []c.KickoffInteractiveDeviceGroup{
				{AssetType: "server", GroupKey: "server", Quantity: tc.nodes, ModelRevisionId: &serverID, Platform: ptr(c.KickoffInteractiveDeviceGroupPlatform("b300"))},
				{AssetType: "switch", GroupKey: "switch", Quantity: 64, ModelRevisionId: &switchID},
			}}
			in, issues := ApplyProposalModes(in, proposal, models)
			if len(issues) != 0 {
				t.Fatal(issues)
			}
			in = AssignSwitches(in, proposal, models)
			var devices []device
			roles := map[string]string{}
			counts := map[string]int{}
			for _, g := range in.DeviceGroups {
				role := value(g.Role)
				if g.AssetType == "switch" && role == "" {
					continue
				}
				counts[role] += g.Quantity
				m, _ := planningModel(g, models[*g.ModelRevisionId])
				for i := 0; i < g.Quantity; i++ {
					key := fmt.Sprintf("%s-%03d", g.GroupKey, i)
					devices = append(devices, device{key: key, kind: g.AssetType, role: role, model: m, groupInput: g})
					roles[key] = role
				}
			}
			if counts["leaf"] != tc.leaves || counts["spine"] != tc.spines {
				t.Fatalf("sizing %v", counts)
			}
			pairs, _ := network(devices, proposal)
			planeBySwitch, railByLeaf := map[string]string{}, map[string]int{}
			railsByPlane := map[string]map[int]bool{"A": {}, "B": {}}
			links := map[string]int{}
			ports := map[string]bool{}
			for _, pair := range pairs {
				for _, port := range []string{pair.a + "/" + pair.pa, pair.b + "/" + pair.pb} {
					if ports[port] {
						t.Fatalf("duplicate port %s", port)
					}
					ports[port] = true
				}
				for _, key := range []string{pair.a, pair.b} {
					if roles[key] == "" {
						continue
					}
					if plane := planeBySwitch[key]; plane != "" && plane != pair.planningPlane {
						t.Fatalf("switch %s has links on both planes", key)
					}
					planeBySwitch[key] = pair.planningPlane
				}
				if pair.planningPlane != "A" && pair.planningPlane != "B" {
					t.Fatal("missing planning plane")
				}
				links[roles[pair.a]]++
				if roles[pair.a] == "" {
					var rail int
					if _, err := fmt.Sscan(pair.rail, &rail); err != nil || rail < 1 || rail > 8 {
						t.Fatalf("missing or invalid rail %s", pair.rail)
					}
					railsByPlane[pair.planningPlane][rail] = true
					group := (rail-1)%4 + 1
					if tc.reference == "dgx-b300-spectrum" {
						group = rail
						if tc.nodes == 2 {
							group = 1
						}
					}
					if prior := railByLeaf[pair.b]; prior != 0 && prior != group {
						t.Fatalf("leaf %s spans unrelated rail groups", pair.b)
					}
					railByLeaf[pair.b] = group
				}
			}
			if links[""] != tc.nodes*16 || links["leaf"] != tc.nodes*16 || len(railByLeaf) != tc.leaves {
				t.Fatalf("missing downlinks, uplinks or leaf cohorts: %v %v", links, railByLeaf)
			}
			if tc.reference == "dgx-b300-spectrum" && (len(railsByPlane["A"]) != 8 || len(railsByPlane["B"]) != 8) {
				t.Fatalf("missing DGX rail identities: %v", railsByPlane)
			}
		})
	}
}

func TestDGXEightGPURailsUseDocumentedChannels(t *testing.T) {
	for _, platform := range []string{"h100", "h200", "b200"} {
		proposal := c.KickoffEngineeringProposal{ReferenceId: "dgx-" + platform + "-superpod-ib", PatternIds: []string{"ib-rail-leaf-spine"}}
		rule := skill.ReferenceWiring(proposal, platform)
		if rule == nil || rule.SUSize != 32 {
			t.Fatalf("%s is missing a 32-node InfiniBand rule", platform)
		}
		for i, expectedRail := range []string{"8", "5", "7", "6", "3", "2", "4", "1"} {
			p := cm.CmdbPortTemplate{
				TemplatePath: fmt.Sprintf("cluster/OSFP%d%s2x400G/%d", i/2+1, planningModePath, i%2+1),
				PortKind:     "physical", SupportedSpeedBps: []int{400000000000},
				BreakoutModes: &[]cm.CmdbBreakoutMode{{ChildCount: 2}},
			}
			slot, ok := referenceRail(rule, p, false)
			if !ok || slot.label != expectedRail {
				t.Fatalf("%s mapped %s to rail %q", platform, p.TemplatePath, slot.label)
			}
			ethernet := cm.CmdbModelRevision{Specification: cm.CmdbModelSpecification{Infrastructure: &cm.CmdbInfrastructureProfile{SwitchAsic: ptr("NVIDIA Spectrum-4")}}}
			if len(referenceSwitchPorts(rule, ethernet, []cm.CmdbPortTemplate{p})) != 0 {
				t.Fatal("an Ethernet cage was accepted into the InfiniBand fabric")
			}
		}
	}
}

func TestReferenceOOBRetainsAccessAndOnlyConnectsDeclaredAggregation(t *testing.T) {
	port := func(name, path string, rate int) cm.CmdbPortTemplate {
		return cm.CmdbPortTemplate{Name: name, TemplatePath: path, PortKind: "ethernet", Connector: ptr("RJ45"), SupportedSpeedBps: []int{rate}}
	}
	input := []device{
		{key: "host", kind: "server", model: cm.CmdbModelRevision{PortTemplates: &[]cm.CmdbPortTemplate{port("bmc", "management/bmc", 1000000000)}}},
		{key: "access", kind: "switch", role: "oob_switch", model: cm.CmdbModelRevision{PortTemplates: &[]cm.CmdbPortTemplate{
			port("access", "ports/1", 1000000000), port("up1", "ports/2", 100000000000), port("up2", "ports/3", 100000000000),
		}}},
	}
	proposal := c.KickoffEngineeringProposal{ReferenceId: "hgx-b300", PatternIds: []string{"oob-fanout"}}
	pairs, issues := network(input, proposal)
	if len(issues) != 0 || len(pairs) != 1 || pairs[0].a != "host" || pairs[0].b != "access" {
		t.Fatalf("management access should work without an aggregation layer: %v %v", pairs, issues)
	}
	for _, key := range []string{"core-a", "core-b"} {
		input = append(input, device{key: key, kind: "switch", role: OOBUplinkRole, model: cm.CmdbModelRevision{
			PortTemplates: &[]cm.CmdbPortTemplate{port("down", "ports/1", 100000000000)},
		}})
	}
	pairs, _ = network(input, proposal)
	peers := map[string]bool{}
	for _, pair := range pairs {
		if pair.a == "access" && commonSpeed(pair.ap, pair.bp) == 100000000000 {
			peers[pair.b] = true
		}
	}
	if len(pairs) != 3 || len(peers) != 2 || !peers["core-a"] || !peers["core-b"] {
		t.Fatalf("wrong management uplinks: %v", pairs)
	}
}

func TestPlanningPatternConflictsAreIndependentOfSuggestionOrder(t *testing.T) {
	for _, modes := range [][]string{
		{"oob-fanout", "ethernet-dual-plane", "ib-rail-leaf-spine"},
		{"ib-rail-leaf-spine", "ethernet-dual-plane", "oob-fanout"},
	} {
		resolved, conflict := planningPatterns(modes)
		if !conflict || len(resolved) != 1 || resolved[0] != "oob-fanout" {
			t.Fatal(resolved, conflict)
		}
	}
}
