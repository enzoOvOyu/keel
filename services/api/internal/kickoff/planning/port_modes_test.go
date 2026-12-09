package planning

import (
	"slices"
	"testing"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

func channelFixture() (c.KickoffInteractiveDeviceGroup, cm.CmdbModelRevision) {
	mode := cm.CmdbBreakoutMode{ModeName: "2x400G", ChildCount: 2, ChildSpeedBps: 400000000000, SourceSoftware: "reviewed fixture"}
	ports := []cm.CmdbPortTemplate{{TemplatePath: "cluster/cage1", Name: "cage1", PortKind: "physical", Connector: ptr("OSFP"), SupportedSpeedBps: []int{800000000000}, BreakoutModes: &[]cm.CmdbBreakoutMode{mode}}}
	return c.KickoffInteractiveDeviceGroup{GroupKey: "compute", AssetType: "server", Quantity: 64, PortModes: &[]c.KickoffPlanningPortMode{{TemplatePath: "cluster/cage1", ModeName: "2x400G"}}}, cm.CmdbModelRevision{ModelRevisionId: uuid.New(), PortTemplates: &ports}
}
func TestPlanningPortModesPreserveCatalogAndExcludedCages(t *testing.T) {
	g, m := channelFixture()
	planned, issues := planningModel(g, m)
	if len(issues) != 0 || len(Slots(planned, "compute")) != 2 {
		t.Fatalf("channel expansion failed: %+v", issues)
	}
	if len(*m.PortTemplates) != 1 || (*m.PortTemplates)[0].Name != "cage1" {
		t.Fatal("mutated model")
	}
	for _, port := range Slots(planned, "compute") {
		if speed(port) != 400000000000 {
			t.Fatal("aggregate mistaken for per-channel rate")
		}
		if portPlanningMetadata(port)["network.template_path"] != "cluster/cage1" {
			t.Fatal("planning channel masquerades as a catalog template")
		}
		parent, mode := modeParent(port)
		if parent != "cage1" || mode != "2x400G" {
			t.Fatal("lost stable parent/mode")
		}
	}
	first := (*m.PortTemplates)[0]
	second := first
	second.TemplatePath = "cluster/cage2"
	second.Name = "cage2"
	mode := (*first.BreakoutModes)[0]
	mode.RequiresDisabledTemplatePaths = []string{second.TemplatePath}
	first.BreakoutModes = &[]cm.CmdbBreakoutMode{mode}
	reverse := mode
	reverse.RequiresDisabledTemplatePaths = []string{first.TemplatePath}
	second.BreakoutModes = &[]cm.CmdbBreakoutMode{reverse}
	m.PortTemplates = &[]cm.CmdbPortTemplate{second, first}
	*g.PortModes = append(*g.PortModes, c.KickoffPlanningPortMode{TemplatePath: second.TemplatePath, ModeName: mode.ModeName})
	result, _ := planningModel(g, m)
	if len(Slots(result, "compute")) != 2 {
		t.Fatal("bulk mode ignored mutually exclusive catalog cages")
	}
}

func TestCableRecalculationUsesEachGroupsEffectivePortTemplates(t *testing.T) {
	split, model := channelFixture()
	split.GroupKey, split.Quantity = "split", 1
	split.ModelRevisionId = &model.ModelRevisionId
	native := split
	native.GroupKey, native.Quantity, native.PortModes = "native", 2, nil
	// 已存在的同名端口按模板路径的自然排序取靠后一项。
	*model.PortTemplates = append(*model.PortTemplates,
		cm.CmdbPortTemplate{Name: "uplink", TemplatePath: "cluster/p10", PortKind: "ethernet", SupportedSpeedBps: []int{400000000000}},
		cm.CmdbPortTemplate{Name: "uplink", TemplatePath: "cluster/p2", PortKind: "ethernet", SupportedSpeedBps: []int{100000000000}},
	)
	in := c.KickoffInteractiveInput{DeviceGroups: []c.KickoffInteractiveDeviceGroup{split, native}}
	prior := c.KickoffPlanningSolution{SolutionKey: engineeringSolutionKey, ConnectionCount: 2}
	rows := []c.KickoffPlanningRecord{
		{Kind: "device", Label: "a", GroupKey: &split.GroupKey, AssetType: ptr("server"), ModelRevisionId: &model.ModelRevisionId},
		{Kind: "device", Label: "b", GroupKey: &native.GroupKey, AssetType: ptr("server"), ModelRevisionId: &model.ModelRevisionId},
		{Kind: "device", Label: "c", GroupKey: &native.GroupKey, AssetType: ptr("server"), ModelRevisionId: &model.ModelRevisionId},
		{Kind: "connection", Plane: ptr("compute"), Technology: ptr("ethernet"), Item: connectionItem("split-link", pair{a: "a", pa: "cage1[2x400G:1]", b: "b", pb: "uplink"}, nil)},
		{Kind: "connection", Plane: ptr("compute"), Technology: ptr("ethernet"), Item: connectionItem("native-link", pair{a: "b", pa: "cage1", b: "c", pb: "cage1"}, nil)},
	}
	result := RecalculateCables(in, map[uuid.UUID]cm.CmdbModelRevision{model.ModelRevisionId: model}, nil, prior, rows, nil)
	want := map[string]int{"a/cage1[2x400G:1]": 400000000000, "b/uplink": 400000000000, "b/cage1": 800000000000, "c/cage1": 800000000000}
	for _, record := range result.Records[engineeringSolutionKey] {
		if record.Kind != "port" {
			continue
		}
		speeds := value(record.Item.Attributes.SupportedSpeedBps)
		if rate, ok := want[record.Label]; !ok || len(speeds) != 1 || speeds[0] != rate {
			t.Errorf("unexpected recalculated port %q with speeds %v", record.Label, speeds)
		}
		delete(want, record.Label)
	}
	if len(want) != 0 || result.Solutions[0].ConnectionCount != 2 {
		t.Fatalf("recalculation lost planned ports or connections: missing %v", want)
	}
}

func TestMixedRateUplinkCapacityAndCableMethod(t *testing.T) {
	ports := []cm.CmdbPortTemplate{{SupportedSpeedBps: []int{400000000000}}, {SupportedSpeedBps: []int{400000000000}}, {SupportedSpeedBps: []int{800000000000}}}
	if downlinkCapacity(ports, 400000000000) != 2 {
		t.Fatal("mixed 400/800 uplink capacity counted as equal cages")
	}
	m := cm.CmdbModelRevision{Specification: cm.CmdbModelSpecification{Extensions: &map[string]interface{}{"cable_construction": "passive_copper"}}}
	in := c.KickoffInteractiveInput{CablingMethod: ptr(c.KickoffInteractiveInputCablingMethodDac)}
	if !methodAllows(m, in) {
		t.Fatal("DAC request excluded copper")
	}
	in.CablingMethod = ptr(c.KickoffInteractiveInputCablingMethodAoc)
	if methodAllows(m, in) {
		t.Fatal("AOC request silently chose copper")
	}
}
func TestOpticModesAndPhysicalAssemblyCounts(t *testing.T) {
	g, m := channelFixture()
	model, _ := planningModel(g, m)
	ports := Slots(model, "compute")
	remote := cm.CmdbPortTemplate{Name: "p", Connector: ptr("QSFP112"), SupportedSpeedBps: []int{400000000000}}
	pairs := []pair{{a: "host", b: "leaf1", pa: ports[0].Name, pb: "p", ap: ports[0], bp: remote, plane: "compute", technology: "ethernet"}, {a: "host", b: "leaf2", pa: ports[1].Name, pb: "p", ap: ports[1], bp: remote, plane: "compute", technology: "ethernet"}}
	records := []c.KickoffPlanningRecord{}
	for _, p := range pairs {
		records = append(records, c.KickoffPlanningRecord{Kind: "connection", EndpointA: ptr(p.a + "/" + p.pa), EndpointB: ptr(p.b + "/" + p.pb)})
	}
	dual := cm.CmdbModelRevision{ModelRevisionId: uuid.New(), Specification: cm.CmdbModelSpecification{Extensions: &map[string]interface{}{"electrical_connector": "OSFP", "optical_connector": "MPO", "aggregate_speed_bps": float64(800000000000), "optical_port_count": float64(2), "per_optical_port_speed_bps": float64(400000000000), "protocols": []interface{}{"Ethernet"}}}}
	native := dual
	native.ModelRevisionId = uuid.New()
	native.Specification.Extensions = &map[string]interface{}{"electrical_connector": "OSFP", "aggregate_speed_bps": float64(800000000000), "optical_port_count": float64(1), "per_optical_port_speed_bps": float64(800000000000), "protocols": []interface{}{"Ethernet"}}
	requirements := opticRequirements(pairs, records, makeCableIndex([]cm.CmdbModelRevision{dual, native}, catalogTypes([]cm.CmdbModelRevision{dual, native}, "optic")), nil, c.KickoffInteractiveInput{})
	found := false
	for _, r := range requirements {
		if value(r.ConnectorA) == "OSFP" {
			found = true
			if value(r.Quantity) != 1 || len(value(r.CableCandidates)) != 1 || value(r.CableCandidates)[0].ModelRevisionId != dual.ModelRevisionId {
				t.Fatalf("dual 400 modules miscounted or treated as native 800: %+v", r)
			}
		}
	}
	if !found {
		t.Fatal("no physical cage requirement")
	}
	cable := cm.CmdbModelRevision{ModelRevisionId: uuid.New(), Specification: cm.CmdbModelSpecification{Extensions: &map[string]interface{}{
		"cable_topology": "splitter", "aggregate_speed_bps": 800_000_000_000, "branch_count": 2,
		"branch_speed_bps": 400_000_000_000, "connector_a": "OSFP", "connector_b": "2x QSFP112", "protocols": []interface{}{"Ethernet"},
	}}}
	wrong := cable
	wrong.ModelRevisionId = uuid.New()
	wrong.Specification.Extensions = &map[string]interface{}{
		"cable_topology": "splitter", "aggregate_speed_bps": 800_000_000_000, "branch_count": 4,
		"branch_speed_bps": 200_000_000_000, "connector_a": "OSFP", "connector_b": "4x QSFP112", "protocols": []interface{}{"Ethernet"},
	}
	catalog := []cm.CmdbModelRevision{cable, wrong}
	assemblies := channelAssemblies(pairs, catalog, catalogTypes(catalog, "cable"), c.KickoffInteractiveInput{})
	if len(assemblies) != 1 || value(assemblies[0].Quantity) != 1 ||
		len(value(assemblies[0].CableCandidates)) != 1 || value(assemblies[0].CableCandidates)[0].ModelRevisionId != cable.ModelRevisionId {
		t.Fatal("two channel links counted as two split cables")
	}
	(*cable.Specification.Extensions)["length_m"] = 5
	index := makeCableIndex(catalog, catalogTypes(catalog, "cable"))
	record := func(i int) c.KickoffPlanningRecord {
		return c.KickoffPlanningRecord{RecordKey: "40-" + plannedConnectionKey(pairs[i]), Kind: "connection", Status: "assembly_required"}
	}
	route := func(pair, string) (float32, float32, string) { return 4, 5, "measured" }
	partial := []c.KickoffPlanningRecord{record(0)}
	if bom, count, _, _ := selectChannelAssemblies(pairs[:1], partial, index, c.KickoffInteractiveInput{}, nil, route, nil); count != 1 || len(bom) != 1 ||
		value(bom[0].Quantity) != 1 || partial[0].Status != "assembly_sku" {
		t.Fatalf("an unused branch must not make a compatible single assembly unselectable: %+v", partial)
	}
	occupied := []c.KickoffPlanningRecord{record(0), record(1)}
	occupied[1].Status = "catalog_sku"
	if _, count, _, _ := selectChannelAssemblies(pairs, occupied, index, c.KickoffInteractiveInput{}, nil, route, nil); count != 0 {
		t.Fatal("a splitter would share its cage with a separately selected assembly")
	}
}
func TestNetworkIntentAndInformationalNotes(t *testing.T) {
	in, models := fixture(2, 1)
	in.Constraints = []string{"Use the approved customer implementation standard"}
	in.ComputePattern = ptr(c.EthernetDualPlane)
	in.IncludeOob = ptr(true)
	p := ApplyNetworkIntent(in, c.KickoffEngineeringProposal{PatternIds: []string{"roce-rail-leaf-spine", "oob-fanout"}})
	if len(p.PatternIds) != 2 || p.PatternIds[0] != "ethernet-dual-plane" || p.PatternIds[1] != "oob-fanout" {
		t.Fatal("explicit pattern ignored")
	}
	for _, solution := range Compute(in, p, models, nil, nil).Solutions {
		for _, i := range solution.Issues {
			if i.Code == "PROJECT_CONSTRAINT_REVIEW" {
				t.Fatal("every note became a manual task")
			}
		}
	}
	other := in
	other.CablingMethod = ptr(c.KickoffInteractiveInputCablingMethodDac)
	if !SamePlacementInputs(in, other) {
		t.Fatal("cable method invalidated fixed placements")
	}
}

func TestPlaneCheckboxesControlActualPatternExpansion(t *testing.T) {
	in := c.KickoffInteractiveInput{IncludeOob: ptr(false), IncludeStorage: ptr(true)}
	p := ApplyNetworkIntent(in, c.KickoffEngineeringProposal{PatternIds: []string{"roce-rail-leaf-spine", "oob-fanout"}, NetworkPlanes: []string{"compute", "oob"}})
	if len(p.PatternIds) != 2 || p.PatternIds[1] != "storage-fanout" || len(p.NetworkPlanes) != 2 || p.NetworkPlanes[1] != "storage" {
		t.Fatal("network scope checkbox did not control generated planes")
	}
}

func TestNetworkIntentDoesNotInventOptionalNetworks(t *testing.T) {
	proposal := c.KickoffEngineeringProposal{PatternIds: []string{"ethernet-dual-plane", "oob-fanout", "storage-fanout", skill.HostManagementPattern}}
	in := c.KickoffInteractiveInput{}
	got := ApplyNetworkIntent(in, proposal)
	if len(got.PatternIds) != 1 || got.PatternIds[0] != "ethernet-dual-plane" {
		t.Fatalf("AI enabled optional networks not requested by the user: %v", got.PatternIds)
	}
	in.DeviceGroups = []c.KickoffInteractiveDeviceGroup{{AssetType: "switch", Purpose: "management", Quantity: 2}}
	in.SiteConstraints = &c.KickoffSitePlanningConstraints{StorageGroups: ptr([]c.KickoffSiteStorageGroup{{NetworkGroup: "storage", Mode: "dedicated"}})}
	got = ApplyNetworkIntent(in, proposal)
	if !slices.Contains(got.PatternIds, skill.HostManagementPattern) || !slices.Contains(got.PatternIds, "storage-fanout") || slices.Contains(got.PatternIds, "oob-fanout") {
		t.Fatalf("explicit storage and management selections did not retain their own modes: %v", got.PatternIds)
	}
}
