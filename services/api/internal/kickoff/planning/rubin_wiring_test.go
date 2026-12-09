package planning

import (
	"fmt"
	"testing"

	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

func TestRubinReferencePairsKeepEachChannelUnique(t *testing.T) {
	variant := rubinNCPImplementations[2]
	sizing := rubinNCPSizing(14, variant, 252)
	var trayPorts, cages []cm.CmdbPortTemplate
	for _, lane := range value(sizing.TrayLanes) {
		path := rubinNCPTrayLane(lane.Plane, lane.Rail).templatePath()
		trayPorts = append(trayPorts, cm.CmdbPortTemplate{TemplatePath: path, Name: path, SupportedSpeedBps: []int{rubinLaneRate}})
	}
	for i := 1; i <= 512; i++ {
		path := fmt.Sprintf("cpo/connectors/%d", i)
		cages = append(cages, cm.CmdbPortTemplate{TemplatePath: path, Name: path, Connector: ptr("MMC-16")})
	}
	var devices []device
	for r := 0; r < sizing.Racks; r++ {
		key := fmt.Sprintf("rack-%02d", r)
		devices = append(devices, device{key: key, kind: "rack_scale_system"})
		for i := 0; i < rubinTraysPerRack; i++ {
			devices = append(devices, device{key: fmt.Sprintf("%s/tray-%02d", key, i), parent: key,
				kind: "compute_tray", externalPurposes: []string{"compute"}, model: cm.CmdbModelRevision{PortTemplates: &trayPorts}})
		}
	}
	for _, tier := range []struct {
		role  string
		count int
	}{{"leaf", sizing.LeafCount}, {"spine", sizing.SpineCount}} {
		for i := 0; i < tier.count; i++ {
			devices = append(devices, device{key: fmt.Sprintf("%s-%02d", tier.role, i),
				kind: "switch", role: tier.role, model: cm.CmdbModelRevision{PortTemplates: &cages}})
		}
	}
	links, err := rubinReferencePairs("compute", devices, sizing)
	if err != nil {
		t.Fatal(err)
	}
	if len(links) != 16128 {
		t.Fatalf("got %d reference lanes, want 8064 access plus 8064 uplink", len(links))
	}
	occupied := map[[2]string]bool{}
	for _, link := range links {
		if link.planningUnit != computeUnitKey(rubinNCPReference, 1) {
			t.Fatalf("access and uplinks must share the rack SU identity, got %s", link.planningUnit)
		}
		if !link.referenceOnly || pairRate(link) != rubinLaneRate || link.planningPlane == "" || link.rail == "" {
			t.Fatalf("invalid planned lane: %+v", link)
		}
		for _, port := range [][2]string{{link.a, link.ap.TemplatePath}, {link.b, link.bp.TemplatePath}} {
			if occupied[port] {
				t.Fatalf("reused channel %v", port)
			}
			occupied[port] = true
		}
	}
}

func TestRubinWiringUsesQualifiedCandidateInventoryAfterScheduleImport(t *testing.T) {
	group := "compute"
	racks := c.KickoffInteractiveDeviceGroup{GroupKey: "GPU", AssetType: "rack_scale_system", NetworkGroup: &group, Quantity: 14}
	stock := c.KickoffInteractiveDeviceGroup{GroupKey: "FAB", AssetType: "switch", NetworkGroup: &group, Quantity: 12}
	routes := []c.KickoffOpticalShuffleRoute{{SourceDevice: "GPU-00001/tray-01", DestinationDevice: "FAB-leaf-00001"}}
	routes[0].PlannedCompute = &struct {
		LineRateBps int64   `json:"line_rate_bps"`
		Plane       string  `json:"plane"`
		Rail        *string `json:"rail,omitempty"`
	}{LineRateBps: rubinLaneRate, Plane: "1", Rail: ptr("1")}
	input := c.KickoffInteractiveInput{DeviceGroups: []c.KickoffInteractiveDeviceGroup{racks, stock},
		SiteConstraints: &c.KickoffSitePlanningConstraints{OpticalShuffleRoutes: &routes}}
	leaf, spine := stock, stock
	leaf.GroupKey, leaf.Role, leaf.Quantity = "FAB-leaf", ptr("leaf"), 8
	spine.GroupKey, spine.Role, spine.Quantity = "FAB-spine", ptr("spine"), 4
	sizing := rubinNCPSizing(14, rubinNCPImplementations[2], 252)
	choice := c.KickoffComputeArchitectureChoice{ArchitectureId: ptr("verified"),
		DeviceGroups:    ptr([]c.KickoffInteractiveDeviceGroup{racks, leaf, spine}),
		ReferenceSizing: &sizing, Feasible: ptr(true)}
	unverified := choice
	unverified.ArchitectureId, unverified.Feasible = ptr("unverified"), ptr(false)
	designs := RubinDesigns([]ReferencePlan{{Input: input}},
		[]c.KickoffPlanningReferenceChoices{{NetworkGroup: group, Choices: []c.KickoffComputeArchitectureChoice{unverified, choice}}})
	if len(designs) != 1 || len(designs[0].Input.DeviceGroups) != 3 || designs[0].Input.DeviceGroups[1].GroupKey != leaf.GroupKey {
		t.Fatalf("expected only the qualified inventory, got %+v", designs)
	}
	schedule := scheduledCompute{groups: map[string]bool{group: true}}
	if issues := compileRubinWiring(nil, designs[0].Rubin, &schedule); len(issues) != 0 || len(schedule.links) != 0 {
		t.Fatalf("the installed schedule must not be replaced by reference lanes: %+v", issues)
	}
}

func TestRubinWiringKeepsConfirmedReferenceVariant(t *testing.T) {
	group := "compute"
	stock := c.KickoffInteractiveDeviceGroup{GroupKey: "SW", AssetType: "switch", NetworkGroup: &group}
	makeChoice := func(variant int, id string) c.KickoffComputeArchitectureChoice {
		sizing := rubinNCPSizing(28, rubinNCPImplementations[variant], 252)
		leaf, spine := stock, stock
		leaf.GroupKey, leaf.Role, leaf.Quantity = id+"-leaf", ptr("leaf"), sizing.LeafCount
		spine.GroupKey, spine.Role, spine.Quantity = id+"-spine", ptr("spine"), sizing.SpineCount
		return c.KickoffComputeArchitectureChoice{
			ArchitectureId: ptr(id), ReferenceSizing: &sizing,
			DeviceGroups: ptr([]c.KickoffInteractiveDeviceGroup{leaf, spine}),
			Findings:     ptr([]c.KickoffPlanningIssue{{Code: "RUBIN_NCP_PHYSICAL_WIRING_REQUIRED"}}),
		}
	}
	first, confirmed := makeChoice(0, "single"), makeChoice(2, "multi")
	if !selectableRubinReference(confirmed) || value(confirmed.Feasible) {
		t.Fatal("a reference with only pending physical wiring must remain selectable for draft planning")
	}
	input := setRubinDesignGroup(c.KickoffInteractiveInput{DeviceGroups: []c.KickoffInteractiveDeviceGroup{stock}}, group, confirmed)
	designs := RubinDesigns([]ReferencePlan{{Input: input}}, []c.KickoffPlanningReferenceChoices{{
		NetworkGroup: group, Choices: []c.KickoffComputeArchitectureChoice{first, confirmed},
	}})
	if len(designs) != 1 || designs[0].Rubin[group].Implementation != "SN6800-LD" ||
		designs[0].Input.DeviceGroups[0].GroupKey != "multi-leaf" {
		t.Fatalf("confirmed reference must drive the physical inventory and sizing of the run: %+v", designs)
	}
}

func TestReferenceFiberExitsDoNotTurnFanoutIntoPatchCables(t *testing.T) {
	port := cm.CmdbPortTemplate{Connector: ptr("OSFP"), TemplatePath: "ports/21/planning-mode/8x200G/5"}
	if exit := rubinSwitchSocket(port); exit != "ports/21/MPO-2" {
		t.Fatalf("unexpected transceiver exit %q", exit)
	}
	links := []pair{
		{a: "leaf1", refSocketA: "MPO1", b: "spine1", refSocketB: "MPO1", refDirectSpan: true},
		{a: "leaf1", refSocketA: "MPO1", b: "spine2", refSocketB: "MPO1", refDirectSpan: true},
		{a: "leaf2", refSocketA: "MPO1", b: "spine1", refSocketB: "MPO2", refDirectSpan: true},
		{a: "tray", refSocketA: "MPO1", b: "leaf1", refSocketB: "MPO7", refDirectSpan: false},
	}
	qualifyDirectSocketPairs(links)
	if links[0].refDirectSpan || links[1].refDirectSpan || !links[2].refDirectSpan || links[3].refDirectSpan {
		t.Fatalf("shared or shuffled lanes counted as direct fiber assemblies")
	}
}

func TestRecommendationRequiresExecutablePlaneRailMap(t *testing.T) {
	sizing := rubinNCPSizing(14, rubinNCPImplementations[0], 252)
	choice := c.KickoffComputeArchitectureChoice{ReferenceLayout: &c.KickoffComputeReferenceLayout{Planes: 2},
		Findings: ptr([]c.KickoffPlanningIssue{{Code: "RUBIN_NCP_PHYSICAL_WIRING_REQUIRED"}})}
	if SelectableArchitecture(choice) {
		t.Fatal("scale envelope was offered without a wiring program")
	}
	choice.ReferenceLayout = nil
	choice.ReferenceSizing = &sizing
	if !SelectableArchitecture(choice) {
		t.Fatal("complete reference wiring program was omitted")
	}
	lanes := *sizing.TrayLanes
	lanes[1] = lanes[0]
	if SelectableArchitecture(choice) {
		t.Fatal("duplicate coordinate concealed a missing plane/rail")
	}
}
