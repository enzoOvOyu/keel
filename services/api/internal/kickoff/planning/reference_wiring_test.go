package planning

import (
	"fmt"
	"slices"
	"strings"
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
		compact               bool
	}{
		{"hgx-b300", 32, 8, 4, false}, {"hgx-b300", 48, 16, 6, false}, {"hgx-b300", 64, 16, 8, false}, {"hgx-b300", 128, 32, 16, false},
		{"dgx-b300-spectrum", 2, 2, 0, true}, {"dgx-b300-spectrum", 4, 2, 0, true}, {"dgx-b300-spectrum", 63, 16, 8, false}, {"dgx-b300-spectrum", 64, 16, 8, false},
	} {
		t.Run(fmt.Sprintf("%s/%d/compact=%v", tc.reference, tc.nodes, tc.compact), func(t *testing.T) {
			proposal := c.KickoffEngineeringProposal{ReferenceId: tc.reference, PatternIds: []string{"ethernet-dual-plane"}}
			if tc.reference == "dgx-b300-spectrum" {
				server := models[serverID]
				server.ModelId = uuid.MustParse("22d2d008-7f9a-53a9-be9d-9c204bb69193")
				models[serverID] = server
			}
			site := &c.KickoffSitePlanningConstraints{NetworkRequirements: ptr([]c.KickoffSiteNetworkRequirement{{Plane: "compute", CompactReferenceSu: ptr(tc.compact)}})}
			in := c.KickoffInteractiveInput{SiteConstraints: site, DeviceGroups: []c.KickoffInteractiveDeviceGroup{
				{AssetType: "server", GroupKey: "server", Quantity: tc.nodes, ModelRevisionId: &serverID, Platform: ptr(c.KickoffInteractiveDeviceGroupPlatform("b300"))},
				{AssetType: "switch", GroupKey: "switch", Quantity: 64, ModelRevisionId: &switchID},
			}}
			in, issues := ApplyProposalModes(in, proposal, models)
			if len(issues) != 0 {
				t.Fatal(issues)
			}
			if tc.reference == "dgx-b300-spectrum" && tc.nodes == 4 {
				withInventory := in
				leaf, spine := in.DeviceGroups[1], in.DeviceGroups[1]
				leaf.GroupKey, leaf.Quantity, leaf.Role = "leaf", 16, ptr("leaf")
				spine.GroupKey, spine.Quantity, spine.Role = "spine", 8, ptr("spine")
				withInventory.DeviceGroups = []c.KickoffInteractiveDeviceGroup{in.DeviceGroups[0], leaf, spine}
				checks := strings.Join(CheckDeviceDemand(withInventory, models, "en"), "\n")
				if !strings.Contains(checks, "add 60 to reach 64") || !strings.Contains(checks, "14 will be recorded as spares") {
					t.Fatalf("device demand failed to show the SU shortfall and spares: %s", checks)
				}
				sized, findings := SizeSwitches(withInventory, proposal, models)
				spares := PlannedSpareRecords(withInventory, findings)
				counts := map[string]int{}
				for _, group := range sized.DeviceGroups {
					counts[group.GroupKey] = group.Quantity
				}
				if len(spares) != 24 || counts["leaf"] != 2 || counts["spine"] != 0 ||
					spares[1].Status != "planned_spare" || value(spares[1].Item.Attributes.Engineering)["planning.inventory_role"] != "spare" {
					t.Fatalf("expected 14 Leaf and 8 Spine spares, got %d with findings %+v", len(spares), findings)
				}
				// 历史采购状态只作记录，已选数量约束仍允许这些交换机参与规划。
				leaf.Procurement = ptr(c.KickoffInteractiveDeviceGroupProcurement("purchase"))
				withInventory.DeviceGroups[1] = leaf
				withInventory.SiteConstraints = &c.KickoffSitePlanningConstraints{
					NetworkRequirements: ptr([]c.KickoffSiteNetworkRequirement{{Plane: "compute", ExistingSwitchesOnly: ptr(true)}}),
				}
				sized, _ = SizeSwitches(withInventory, proposal, models)
				if !slices.ContainsFunc(sized.DeviceGroups, func(group c.KickoffInteractiveDeviceGroup) bool {
					return group.GroupKey == leaf.GroupKey && group.Quantity == leaf.Quantity
				}) {
					t.Fatal("the selected leaf group was dropped because of historical procurement metadata")
				}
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
			pairs, findings, tiers := networkWithSiteReservations(devices, proposal, site, nil)
			if required, ok := tiers[""]; !ok || required != (tc.spines > 0) {
				t.Fatalf("handoff differs from sizing: %+v", tiers)
			}
			if tc.spines == 0 && slices.ContainsFunc(findings, func(i c.KickoffPlanningIssue) bool {
				return i.Code == "UPLINK_CAPACITY_GAP" || i.Code == "SPINE_GROUP_REQUIRED"
			}) {
				t.Fatalf("compact single-Leaf planes cannot require Spine: %+v", findings)
			}
			planeBySwitch, railByLeaf := map[string]string{}, map[string]int{}
			railsByPlane := map[string]map[int]bool{"A": {}, "B": {}}
			links := map[string]int{}
			ports := map[string]bool{}
			smallDGX := tc.reference == "dgx-b300-spectrum" && tc.nodes < dgxB300ReferenceNodes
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
						if smallDGX {
							group = 1
						}
					}
					if prior := railByLeaf[pair.b]; prior != 0 && prior != group {
						t.Fatalf("leaf %s spans unrelated rail groups", pair.b)
					}
					railByLeaf[pair.b] = group
				}
			}
			expectedUplinks := tc.nodes * 16
			if tc.spines == 0 {
				expectedUplinks = 0
			} else if tc.reference == "dgx-b300-spectrum" && !smallDGX {
				expectedUplinks = tc.leaves * 64
			}
			if links[""] != tc.nodes*16 || links["leaf"] != expectedUplinks || len(railByLeaf) != tc.leaves {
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

func TestComputeRecipesScopeMixedReferencesByNetworkGroup(t *testing.T) {
	newGroup := func(key, platform, kind, model string) (c.KickoffInteractiveDeviceGroup, cm.CmdbModelRevision) {
		p := c.KickoffInteractiveDeviceGroupPlatform(platform)
		rev := uuid.New()
		return c.KickoffInteractiveDeviceGroup{GroupKey: key, NetworkGroup: &key, Platform: &p, AssetType: kind, ModelRevisionId: &rev},
			cm.CmdbModelRevision{ModelId: uuid.MustParse(model), ModelRevisionId: rev}
	}
	b300, dgx := newGroup("spectrum", "b300", "server", "22d2d008-7f9a-53a9-be9d-9c204bb69193")
	gb200, rack := newGroup("quantum", "gb200", "rack_scale_system", "e1225982-5eda-52e5-853b-8b6e37320a63")
	models := map[uuid.UUID]cm.CmdbModelRevision{dgx.ModelRevisionId: dgx, rack.ModelRevisionId: rack}
	for _, modes := range [][]string{
		{"oob-fanout", "ethernet-dual-plane", "ib-rail-leaf-spine"},
		{"ib-rail-leaf-spine", "ethernet-dual-plane", "oob-fanout"},
	} {
		p := c.KickoffEngineeringProposal{ReferenceId: "dgx-b300-spectrum", ReferenceIds: ptr([]string{"gb200-nvl72"}), PatternIds: modes}
		recipes := matchComputeRecipes(p, []c.KickoffInteractiveDeviceGroup{b300, gb200}, models)
		if recipes["spectrum"] != (computeRecipe{reference: "dgx-b300-spectrum", pattern: "ethernet-dual-plane"}) ||
			recipes["quantum"] != (computeRecipe{reference: "gb200-nvl72", pattern: "ib-rail-leaf-spine"}) {
			t.Fatalf("independent groups must select their exact reference and pattern: %+v", recipes)
		}
		sameGroup := gb200
		sameGroup.NetworkGroup = b300.NetworkGroup
		recipe := matchComputeRecipes(p, []c.KickoffInteractiveDeviceGroup{b300, sameGroup}, models)["spectrum"]
		scoped := scopeComputeProposal(p, recipe)
		if !recipe.conflict || len(scoped.PatternIds) != 1 || scoped.PatternIds[0] != "oob-fanout" {
			t.Fatalf("one group with incompatible fabrics must preserve only independent planes: %+v / %+v", recipe, scoped)
		}
	}
}

func TestMixedComputeRecipesWireEachTechnologyIndependently(t *testing.T) {
	group := func(key, platform string) c.KickoffInteractiveDeviceGroup {
		return c.KickoffInteractiveDeviceGroup{GroupKey: key, NetworkGroup: &key, Platform: ptr(c.KickoffInteractiveDeviceGroupPlatform(platform))}
	}
	port := func(path, kind string) cm.CmdbPortTemplate {
		return cm.CmdbPortTemplate{Name: path, TemplatePath: path, PortKind: kind, SupportedSpeedBps: []int{400_000_000_000}}
	}
	ethernet := group("spectrum", "b300")
	ib := group("quantum", "gb200")
	server := device{key: "b300", group: ethernet.GroupKey, kind: "server", groupInput: ethernet}
	server.model.ModelId = uuid.MustParse("22d2d008-7f9a-53a9-be9d-9c204bb69193")
	server.model.ModelRevisionId = uuid.New()
	var split []cm.CmdbPortTemplate
	for _, lane := range []string{"1", "2"} {
		p := port("cluster/OSFP1"+planningModePath+"2x400G/"+lane, "ethernet")
		p.BreakoutModes = ptr([]cm.CmdbBreakoutMode{{ModeName: "2x400G", ChildCount: 2, ChildSpeedBps: 400_000_000_000}})
		split = append(split, p)
	}
	server.model.PortTemplates = &split
	rack := device{key: "gb200", group: ib.GroupKey, kind: "rack_scale_system", groupInput: ib}
	rack.model.ModelId = uuid.MustParse("e1225982-5eda-52e5-853b-8b6e37320a63")
	rack.model.ModelRevisionId = uuid.New()
	tray := device{key: "gb200/tray", kind: "compute_tray", groupInput: ib, parent: rack.key,
		referenceModelID: rack.model.ModelId, externalPurposes: []string{"compute"}}
	tray.model.PortTemplates = ptr([]cm.CmdbPortTemplate{port("cluster/OSFP1", "infiniband")})
	leaf := func(name, kind string, g c.KickoffInteractiveDeviceGroup) device {
		d := device{key: name, kind: "switch", role: "leaf", groupInput: g}
		d.model.PortTemplates = ptr([]cm.CmdbPortTemplate{port("ports/1", kind)})
		return d
	}
	p := c.KickoffEngineeringProposal{ReferenceId: "dgx-b300-spectrum", ReferenceIds: ptr([]string{"gb200-nvl72"}),
		PatternIds: []string{"ethernet-dual-plane", "ib-rail-leaf-spine"}}
	pairs, findings := network([]device{server, rack, tray, leaf("eth-a", "ethernet", ethernet),
		leaf("eth-b", "ethernet", ethernet), leaf("ib-leaf", "infiniband", ib)}, p)
	if len(pairs) != 3 {
		t.Fatalf("expected two Spectrum and one IB access links, got %+v / %+v", pairs, findings)
	}
	for _, pair := range pairs {
		if pair.a == "b300" && pair.technology != "ethernet" ||
			pair.a == "gb200/tray" && (pair.technology != "infiniband" || pair.b != "ib-leaf") {
			t.Fatalf("wired outside of exact architecture: %+v", pair)
		}
	}
}

func TestFabricManagerUsesTwoDistinctLeafPortsWithinItsIBGroup(t *testing.T) {
	group := c.KickoffInteractiveDeviceGroup{GroupKey: "IB", NetworkGroup: ptr("IB")}
	port := func(name, kind string) cm.CmdbPortTemplate {
		return cm.CmdbPortTemplate{Name: name, TemplatePath: "compute/" + name,
			PortKind: kind, SupportedSpeedBps: []int{400_000_000_000}}
	}
	setup := func(name, role, kind string, group c.KickoffInteractiveDeviceGroup, ports ...cm.CmdbPortTemplate) device {
		return device{key: name, role: role, kind: kind, groupInput: group,
			model: cm.CmdbModelRevision{PortTemplates: &ports}}
	}
	otherGroup := group
	otherGroup.NetworkGroup = ptr("Other")
	ib := "infiniband"
	devices := []device{
		setup("gpu", "gpu_compute", "server", group, port("OSFP1", ib)),
		setup("ufm", fabricManagerRole, "server", group, port("OSFP1", ib), port("OSFP2", ib)),
		setup("leaf1", "leaf", "switch", group, port("p1", ib), port("p2", ib)),
		setup("leaf2", "leaf", "switch", group, port("p1", ib)),
		setup("isolated", "leaf", "switch", otherGroup, port("p1", ib)),
	}
	links, issues := network(devices, c.KickoffEngineeringProposal{PatternIds: []string{"ib-rail-leaf-spine"}})
	peers := map[string]bool{}
	for _, link := range links {
		if link.a == "ufm" {
			peers[link.b] = true
		}
		if link.a == "ufm" && (link.technology != ib || link.group != "IB" || link.rail != "") {
			t.Fatalf("unexpected UFM link: %+v", link)
		}
	}
	if len(peers) != 2 || !peers["leaf1"] || !peers["leaf2"] ||
		slices.ContainsFunc(issues, func(i c.KickoffPlanningIssue) bool { return i.Code == "REFERENCE_IB_UFM_UNPLANNED" }) {
		t.Fatalf("expected two separate IB peers for UFM, got %+v / %+v", links, issues)
	}
	// With a single port on both leaves, UFM keeps both reservations when
	// competing with an earlier-sorted GPU input.
	for i := range devices {
		if devices[i].key == "leaf1" {
			devices[i].model.PortTemplates = ptr([]cm.CmdbPortTemplate{port("p1", ib)})
		}
	}
	links, _ = network(devices, c.KickoffEngineeringProposal{PatternIds: []string{"ib-rail-leaf-spine"}})
	if len(links) != 2 || links[0].a != "ufm" || links[1].a != "ufm" {
		t.Fatalf("UFM reservations were consumed by compute: %+v", links)
	}

}

func TestGB300ReferenceLimitsEachRailLeafToTwoRacks(t *testing.T) {
	rack := cm.CmdbModelRevision{ModelId: uuid.MustParse("d37b6f83-8317-4e1b-b8ff-abeff468f980"), ModelRevisionId: uuid.New()}
	proposal := c.KickoffEngineeringProposal{ReferenceId: "gb300-nvl72", PatternIds: []string{"ethernet-dual-plane"}}
	group := c.KickoffInteractiveDeviceGroup{Platform: ptr(c.KickoffInteractiveDeviceGroupPlatform("gb300")), NetworkGroup: ptr("GB300")}
	var devices []device
	port := func(name string) cm.CmdbPortTemplate {
		return cm.CmdbPortTemplate{Name: name, PortKind: "ethernet", SupportedSpeedBps: []int{400_000_000_000}}
	}
	var trayPorts []cm.CmdbPortTemplate
	for rail := 1; rail <= 4; rail++ {
		for channel := 1; channel <= 2; channel++ {
			p := port(fmt.Sprintf("p%d-%d", rail, channel))
			p.TemplatePath = fmt.Sprintf("cluster/OSFP%d%s2x400G/%d", rail, planningModePath, channel)
			p.BreakoutModes = ptr([]cm.CmdbBreakoutMode{{ChildCount: 2}})
			trayPorts = append(trayPorts, p)
		}
	}
	trayModel := cm.CmdbModelRevision{PortTemplates: &trayPorts}
	parentByTray := map[string]string{}
	for n := 1; n <= 8; n++ {
		root := fmt.Sprintf("rack-%d", n)
		devices = append(devices, device{key: root, kind: "rack_scale_system", model: rack, groupInput: group})
		for t := 1; t <= 18; t++ {
			key := fmt.Sprintf("%s/tray-%02d", root, t)
			parentByTray[key] = root
			devices = append(devices, device{key: key, parent: root, kind: "compute_tray", role: "gpu_compute", model: trayModel, referenceModelID: rack.ModelId, groupInput: group, externalPurposes: []string{"compute"}})
		}
	}
	var switchPorts []cm.CmdbPortTemplate
	for p := 1; p <= 128; p++ {
		switchPorts = append(switchPorts, port(fmt.Sprintf("port-%03d", p)))
	}
	switchModel := cm.CmdbModelRevision{PortTemplates: &switchPorts}
	for n := 1; n <= 32; n++ {
		devices = append(devices, device{key: fmt.Sprintf("leaf-%02d", n), kind: "switch", role: "leaf", model: switchModel, groupInput: group})
	}
	for n := 1; n <= 12; n++ {
		devices = append(devices, device{key: fmt.Sprintf("spine-%02d", n), kind: "switch", role: "spine", model: switchModel, groupInput: group})
	}
	rule := skill.ReferenceWiringForModel(proposal, "gb300", rack.ModelId)
	for _, want := range []struct{ racks, leaves, spines int }{{1, 8, 0}, {2, 8, 4}, {3, 16, 8}, {4, 16, 8}, {5, 24, 12}, {8, 32, 12}} {
		layout := referenceDualLayout(rule, want.racks)
		if layout.leafCount(rule, want.racks) != want.leaves || layout.minimumSpines != want.spines {
			t.Fatalf("wrong GB300 tier for %d racks: %+v", want.racks, layout)
		}
		active := slices.DeleteFunc(slices.Clone(devices), func(d device) bool {
			key := d.key
			if d.parent != "" {
				key = d.parent
			}
			_, ordinal, _ := strings.Cut(key, "-")
			var n int
			_, _ = fmt.Sscan(ordinal, &n)
			switch d.role {
			case "leaf":
				return n > want.leaves
			case "spine":
				return n > max(want.spines, 2) // An unused Spine must not affect single-rack wiring.
			default:
				return n > want.racks
			}
		})
		pairs, issues := network(active, proposal)
		if slices.ContainsFunc(issues, func(i c.KickoffPlanningIssue) bool { return i.Code == "REFERENCE_DUAL_PLANE_ADAPTED" }) {
			t.Fatal("NVL72 must not use the generic eight-link 4+4 description")
		}
		racksByLeaf := map[string]map[string]bool{}
		access, uplinks := 0, 0
		planes := map[string]string{}
		for _, p := range pairs {
			for _, key := range []string{p.a, p.b} {
				if strings.HasPrefix(key, "leaf-") || strings.HasPrefix(key, "spine-") {
					if planes[key] != "" && planes[key] != p.planningPlane {
						t.Fatalf("switch %s joined both planes", key)
					}
					planes[key] = p.planningPlane
				}
			}
			if root := parentByTray[p.a]; root != "" {
				if racksByLeaf[p.b] == nil {
					racksByLeaf[p.b] = map[string]bool{}
				}
				racksByLeaf[p.b][root] = true
				access++
			} else if p.plane == "compute" {
				uplinks++
			}
		}
		for leaf, racks := range racksByLeaf {
			if len(racks) > 2 {
				t.Fatalf("%s serves more than two racks: %v", leaf, racks)
			}
		}
		wantUplinks := 0
		if want.racks > 1 {
			wantUplinks = want.racks * 18 * 8
		}
		if access != want.racks*18*8 || uplinks != wantUplinks || len(racksByLeaf) != want.leaves {
			t.Fatalf("%d racks: got %d access and %d uplinks on %d leaves, issues: %+v", want.racks, access, uplinks, len(racksByLeaf), issues)
		}
		if want.racks == 1 {
			for i := range active {
				active[i].rack = "placement:" + active[i].key
			}
			site := &c.KickoffSitePlanningConstraints{NetworkRequirements: ptr([]c.KickoffSiteNetworkRequirement{{
				NetworkGroup: "GB300", Plane: "compute", ComputeReference: ptr("gb300-nvl72"), MinimumSurvivingGbps: ptr(1600),
			}})}
			checks := computeRequirementIssues(c.KickoffInteractiveInput{SiteConstraints: site}, active, pairs, proposal.PatternIds)
			if len(checks) != 1 || checks[0].Severity != "info" || value(checks[0].Detail.Available) != 2800 {
				t.Fatalf("single-rack access must count the seven intact channels after one leaf fails: %+v", checks)
			}
		}
	}
}

func TestOOBSizingReservesRackClientsForLocalSwitches(t *testing.T) {
	group := c.KickoffInteractiveDeviceGroup{AssetType: "rack_scale_system"}
	purpose := []cm.CmdbAssemblyTemplateExternalNetworkPurposes{"oob"}
	model := cm.CmdbModelRevision{
		AssemblyTemplates: &[]cm.CmdbAssemblyTemplate{
			{AssetType: "switch", TemplatePath: "switch", PortTemplatePrefix: ptr("switch"), Quantity: 2, ExternalNetworkPurposes: &purpose},
			{AssetType: "compute_tray", TemplatePath: "tray", PortTemplatePrefix: ptr("tray"), Quantity: 3, ExternalNetworkPurposes: &purpose},
		},
		PortTemplates: &[]cm.CmdbPortTemplate{
			{TemplatePath: "switch/oob/management/eth0", PortKind: "ethernet"},
			{TemplatePath: "tray/oob/management/bmc", PortKind: "ethernet"},
		},
	}
	if got := len(demandSlots(group, model, nil, "oob")); got != 0 {
		t.Fatalf("rack clients must not increase the site access demand, got %d", got)
	}
}
