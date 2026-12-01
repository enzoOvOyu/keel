package planning

import (
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
	"strings"
	"testing"
)

func TestGenerationPowerReserveAndPhaseCallbacks(t *testing.T) {
	in, models := fixture(64, 64)
	for i := range in.Resources {
		in.Resources[i].AvailablePowerW = ptr(float32(25000))
	}
	in.Policy.PowerReserveRatio = ptr(float32(.30))
	phases := []string{}
	result, err := ComputeWithProgress(in, c.KickoffEngineeringProposal{}, models, nil, nil, func(stage string) error { phases = append(phases, stage); return nil })
	if err != nil || len(result.Solutions) == 0 {
		t.Fatal(err)
	}
	for _, solution := range result.Solutions {
		if solution.UnplacedCount != 0 || solution.RackCount != 64 {
			t.Fatalf("64 high-power servers must use 64 racks at this declared capacity: %+v", solution)
		}
		for _, r := range solution.Racks {
			if value(r.PlanningPowerW) > 17500 || r.DeviceCount != 1 {
				t.Fatal("reserve exceeded", r)
			}
		}
	}
	if len(phases) == 0 || phases[0] != "placement/balanced" {
		t.Fatal(phases)
	}
	_, err = ComputeWithProgress(in, c.KickoffEngineeringProposal{}, models, nil, nil, func(stage string) error { return fmt.Errorf("cancelled generation") })
	if err == nil {
		t.Fatal("phase cancellation swallowed")
	}
}
func TestGenerationRebindsManagementToNearbySwitch(t *testing.T) {
	in, models := fixture(1, 2)
	p := Policy(in)
	rs, _ := makeRacks(in, models, p)
	hostPorts := []cm.CmdbPortTemplate{{Name: "BMC", TemplatePath: "management/bmc", PortKind: "ethernet", Connector: ptr("RJ45"), SupportedSpeedBps: []int{1000000000}}}
	switchPorts := []cm.CmdbPortTemplate{{Name: "1", TemplatePath: "data/1", PortKind: "ethernet", Connector: ptr("RJ45"), SupportedSpeedBps: []int{1000000000}}}
	ds := []device{{key: "host", kind: "server", rack: in.Resources[1].ResourceKey, model: cm.CmdbModelRevision{PortTemplates: &hostPorts}},
		{key: "a-far", kind: "switch", role: "oob_switch", rack: in.Resources[0].ResourceKey, model: cm.CmdbModelRevision{PortTemplates: &switchPorts}},
		{key: "z-near", kind: "switch", role: "oob_switch", rack: in.Resources[1].ResourceKey, model: cm.CmdbModelRevision{PortTemplates: &switchPorts}}}
	pairs, _ := network(ds, c.KickoffEngineeringProposal{PatternIds: []string{"oob-fanout"}}, routingForPlacement(rs, in, p))
	if len(pairs) != 1 || pairs[0].b != "z-near" {
		t.Fatalf("layout ignored: %+v", pairs)
	}
}
func TestGenerationOpticFiberSkuAndPhysicalModuleCounts(t *testing.T) {
	in, models := fixture(1, 1)
	p := Policy(in)
	p.InternalLengthMinM = ptr(float32(1))
	p.InternalLengthMaxM = ptr(float32(1))
	in.CablingMethod = ptr(c.KickoffInteractiveInputCablingMethod("apc"))
	p.ServiceSlackM = 2
	racks, _ := makeRacks(in, models, p)
	g, m := channelFixture()
	planned, _ := planningModel(g, m)
	ports := Slots(planned, "compute")
	remote := cm.CmdbPortTemplate{Name: "p", Connector: ptr("QSFP112"), SupportedSpeedBps: []int{400000000000}}
	pairs := []pair{}
	for i, port := range ports {
		pairs = append(pairs, pair{a: "host", b: fmt.Sprintf("leaf%d", i), pa: port.Name, pb: "p", ap: port, bp: remote, plane: "compute", technology: "ethernet"})
	}
	ds := []device{{key: "host", rack: in.Resources[0].ResourceKey, start: 1, height: 1}, {key: "leaf0", rack: in.Resources[0].ResourceKey, start: 2, height: 1}, {key: "leaf1", rack: in.Resources[0].ResourceKey, start: 3, height: 1}}
	catalog := []cm.CmdbModelRevision{}
	kinds := ModelKinds{}
	add := func(kind cm.CmdbModelType, ext map[string]interface{}) uuid.UUID {
		id := uuid.New()
		catalog = append(catalog, cm.CmdbModelRevision{ModelRevisionId: id, Specification: cm.CmdbModelSpecification{Extensions: &ext}})
		kinds[id] = kind
		return id
	}
	hostOptic := add("optic", map[string]interface{}{"electrical_connector": "OSFP", "optical_connector": "2x MPO-12/APC", "optical_port_count": 2, "per_optical_port_speed_bps": int64(400000000000), "aggregate_speed_bps": int64(800000000000), "fiber_mode": "single_mode", "wavelength_nm": 1310, "reach_m": 500, "protocols": []string{"Ethernet"}})
	remoteOptic := add("optic", map[string]interface{}{"electrical_connector": "QSFP112", "optical_connector": "MPO-12/APC", "optical_port_count": 1, "aggregate_speed_bps": int64(400000000000), "fiber_mode": "single_mode", "wavelength_nm": 1310, "reach_m": 500, "protocols": []string{"Ethernet"}})
	add("optic", map[string]interface{}{"electrical_connector": "OSFP", "optical_connector": "2x MPO-12/UPC", "optical_port_count": 2, "per_optical_port_speed_bps": int64(400000000000), "aggregate_speed_bps": int64(800000000000), "fiber_mode": "single_mode", "wavelength_nm": 1310, "reach_m": 500, "protocols": []string{"Ethernet"}})
	add("optic", map[string]interface{}{"electrical_connector": "QSFP112", "optical_connector": "MPO-12/UPC", "optical_port_count": 1, "aggregate_speed_bps": int64(400000000000), "fiber_mode": "single_mode", "wavelength_nm": 1310, "reach_m": 500, "protocols": []string{"Ethernet"}})
	add("cable", map[string]interface{}{"connector_a": "MPO-12/UPC", "connector_b": "MPO-12/UPC", "cable_construction": "passive_fiber", "fiber_mode": "single_mode", "length_m": 9})
	add("cable", map[string]interface{}{"connector_a": "MPO-12/APC", "connector_b": "MPO-12/APC", "cable_construction": "passive_fiber", "fiber_mode": "single_mode", "length_m": 1})
	fiber := add("cable", map[string]interface{}{"connector_a": "MPO-12/APC", "connector_b": "MPO-12/APC", "cable_construction": "passive_fiber", "fiber_mode": "single_mode", "length_m": 10})
	records, bom, _, length, _, issues := planCables(ds, racks, pairs, catalog, in, p, kinds)
	if length == nil || *length != 20 {
		t.Fatalf("fiber plan missing: length=%v issues=%+v", length, issues)
	}
	for _, r := range records {
		if r.Kind == "connection" && (value(r.ModelRevisionId) != fiber || value(r.LengthMaxM) < 4 || value(r.LengthM) < value(r.LengthMaxM)) {
			t.Fatal("installation allowance omitted or wrong fiber", r)
		}
	}
	for _, r := range records {
		if r.Kind != "connection" {
			continue
		}
		eng := value(r.Item.Attributes.Engineering)
		if eng["cable.length"] != "10m" || eng["cable.media_type"] != "fiber" || eng["cable.speed"] != "" {
			t.Fatal("selected cable SKU facts are not a valid planned instance", eng)
		}
		if eng["cable.route_length_max_m"] != "" {
			t.Fatal("route solver output leaked to CMDB")
		}
	}
	counts := map[uuid.UUID]int{}
	for _, r := range bom {
		if r.ModelRevisionId != nil {
			counts[*r.ModelRevisionId] += value(r.Quantity)
		}
	}
	if counts[hostOptic] != 1 || counts[remoteOptic] != 2 || counts[fiber] != 2 {
		t.Fatal("logical lanes double-counted physical modules", counts)
	}
	if physicalCableCount(bom) != 2 {
		t.Fatal("optic mixed into cable count")
	}
}
func TestGenerationCandidateModesCannotReplaceExplicitCatalogBinding(t *testing.T) {
	g, m := channelFixture()
	g.ModelRevisionId = &m.ModelRevisionId
	in := c.KickoffInteractiveInput{DeviceGroups: []c.KickoffInteractiveDeviceGroup{g}}
	var proposal c.KickoffEngineeringProposal
	if err := json.Unmarshal([]byte(`{"group_port_modes":[{"group_key":"compute","port_modes":[{"template_path":"invented","mode_name":"fake"}]}]}`), &proposal); err != nil {
		t.Fatal(err)
	}
	actual, _ := ApplyProposalModes(in, proposal, map[uuid.UUID]cm.CmdbModelRevision{m.ModelRevisionId: m})
	if value(actual.DeviceGroups[0].PortModes)[0].TemplatePath != "cluster/cage1" {
		t.Fatal("explicit mode overwritten")
	}
	in.DeviceGroups[0].PortModes = nil
	actual, issues := ApplyProposalModes(in, proposal, map[uuid.UUID]cm.CmdbModelRevision{m.ModelRevisionId: m})
	if len(value(actual.DeviceGroups[0].PortModes)) != 0 || len(issues) != 1 {
		t.Fatal("invented mode accepted")
	}
}

func TestGenerationCompletesOnlyUniqueCompatibleSwitchModes(t *testing.T) {
	g, m := channelFixture()
	g.ModelRevisionId = &m.ModelRevisionId
	switchModel := m
	switchModel.ModelRevisionId = uuid.New()
	ports := append([]cm.CmdbPortTemplate{}, *m.PortTemplates...)
	ports[0].TemplatePath = "ports/1"
	ports[0].SupportedSpeedBps = []int{400000000000, 800000000000}
	switchModel.PortTemplates = &ports
	in := c.KickoffInteractiveInput{DeviceGroups: []c.KickoffInteractiveDeviceGroup{g, {GroupKey: "switches", AssetType: "switch", Purpose: "compute", Quantity: 2, ModelRevisionId: &switchModel.ModelRevisionId}}}
	out, _ := ApplyProposalModes(in, c.KickoffEngineeringProposal{}, map[uuid.UUID]cm.CmdbModelRevision{m.ModelRevisionId: m, switchModel.ModelRevisionId: switchModel})
	if len(value(out.DeviceGroups[1].PortModes)) != 1 || value(out.DeviceGroups[1].PortModes)[0].ModeName != "2x400G" {
		t.Fatal("known compatible switch mode not consumed", out.DeviceGroups[1])
	}
	if len(*switchModel.PortTemplates) != 1 {
		t.Fatal("catalog changed")
	}
}
func TestGenerationDualPlanesHaveIndependentSpineUplinks(t *testing.T) {
	port := func(n int) cm.CmdbPortTemplate {
		return cm.CmdbPortTemplate{TemplatePath: fmt.Sprintf("ports/%d", n), Name: fmt.Sprint(n), PortKind: "ethernet", SupportedSpeedBps: []int{400000000000}}
	}
	host := cm.CmdbModelRevision{}
	for n := 0; n < 4; n++ {
		if host.PortTemplates == nil {
			host.PortTemplates = &[]cm.CmdbPortTemplate{}
		}
		p := port(n)
		p.TemplatePath = fmt.Sprintf("cluster/%d", n)
		*host.PortTemplates = append(*host.PortTemplates, p)
	}
	leaf := cm.CmdbModelRevision{PortTemplates: &[]cm.CmdbPortTemplate{port(0), port(1), port(2), port(3)}}
	spine := leaf
	spinePorts := []cm.CmdbPortTemplate{}
	for n := 0; n < 8; n++ {
		spinePorts = append(spinePorts, port(n))
	}
	spine.PortTemplates = &spinePorts
	ds := []device{{key: "server0", kind: "server", model: host}, {key: "server1", kind: "server", model: host}}
	for n := 0; n < 4; n++ {
		ds = append(ds, device{key: fmt.Sprintf("leaf%d", n), kind: "switch", role: "leaf", model: leaf})
	}
	for n := 0; n < 2; n++ {
		ds = append(ds, device{key: fmt.Sprintf("spine%d", n), kind: "switch", role: "spine", model: spine})
	}
	pairs, issues := network(ds, c.KickoffEngineeringProposal{PatternIds: []string{"ethernet-dual-plane"}})
	uplinks := 0
	for _, p := range pairs {
		if len(p.a) > 4 && p.a[:4] == "leaf" {
			uplinks++
			if (p.a == "leaf0" || p.a == "leaf2") != (p.b == "spine0") {
				t.Fatal("planes crossed", p)
			}
		}
	}
	if uplinks != 8 {
		t.Fatalf("dual plane reduced to disconnected fanout: %d %+v", uplinks, issues)
	}
}

func TestSizingConsumesPreparedModesBeforeAddingPurchases(t *testing.T) {
	g, server := channelFixture()
	g.Quantity = 64
	g.ModelRevisionId = &server.ModelRevisionId
	g.Purpose = "compute"
	serverPorts := []cm.CmdbPortTemplate{}
	serverModes := []c.KickoffPlanningPortMode{}
	for n := 1; n <= 8; n++ {
		p := (*server.PortTemplates)[0]
		p.TemplatePath = fmt.Sprintf("cluster/%d", n)
		p.Name = fmt.Sprint(n)
		serverPorts = append(serverPorts, p)
		serverModes = append(serverModes, c.KickoffPlanningPortMode{TemplatePath: p.TemplatePath, ModeName: "2x400G"})
	}
	server.PortTemplates = &serverPorts
	g.PortModes = &serverModes
	switchModel := cm.CmdbModelRevision{ModelRevisionId: uuid.New(), Specification: cm.CmdbModelSpecification{Infrastructure: &cm.CmdbInfrastructureProfile{Category: "switch"}}}
	switchPorts := []cm.CmdbPortTemplate{}
	for n := 1; n <= 64; n++ {
		p := serverPorts[0]
		p.TemplatePath = fmt.Sprintf("ports/%d", n)
		p.Name = fmt.Sprint(n)
		switchPorts = append(switchPorts, p)
	}
	switchModel.PortTemplates = &switchPorts
	models := map[uuid.UUID]cm.CmdbModelRevision{server.ModelRevisionId: server, switchModel.ModelRevisionId: switchModel}
	in := c.KickoffInteractiveInput{DeviceGroups: []c.KickoffInteractiveDeviceGroup{g, {GroupKey: "switches", AssetType: "switch", Purpose: "compute", Quantity: 24, ModelRevisionId: &switchModel.ModelRevisionId}}}
	proposal := c.KickoffEngineeringProposal{PatternIds: []string{"ethernet-dual-plane"}}
	prepared, _ := ApplyProposalModes(in, proposal, models)
	assigned := AssignSwitches(prepared, proposal, models)
	counts := map[string]int{}
	for _, g := range assigned.DeviceGroups {
		if g.AssetType == "switch" {
			counts[value(g.Role)] += g.Quantity
			if len(value(g.PortModes)) != 64 {
				t.Fatal("mode decision lost during role split")
			}
		}
	}
	if counts["leaf"] != 16 || counts["spine"] != 8 || len(assigned.DeviceGroups) != 3 {
		t.Fatal("raw cage count invented extra purchases", counts, len(assigned.DeviceGroups))
	}
}

func TestGenerationRepairsSmallDeviceFragmentationBeforeCost(t *testing.T) {
	in, models := fixture(1, 2)
	p := Policy(in)
	host := models[*in.DeviceGroups[0].ModelRevisionId]
	small := host
	small.Specification.UHeight = ptr(float32(2))
	small.Specification.Infrastructure = nil
	ds := []device{{key: "host", kind: "server", height: 10, model: host, power: ptr(float32(15000))}}
	// R00 has 44U occupied, while R01 has room for the displaced switches.
	for i := 0; i < 22; i++ {
		ds = append(ds, device{key: fmt.Sprintf("s%d", i), kind: "switch", rack: in.Resources[0].ResourceKey, start: float32(1 + i*2), height: 2, model: small})
	}
	// Force the pending host's rack, while permitting small devices to relocate.
	ds[0].groupInput.FixedRack = &in.Resources[0].ResourceKey
	racks, ok := rebuildRacks(ds, in, models, p)
	if !ok {
		t.Fatal("fixture placement is invalid")
	}
	repairPlacement(ds, racks, in, models, p)
	if ds[0].rack != in.Resources[0].ResourceKey {
		t.Fatal("feasible host left unplaced")
	}
	if _, ok := rebuildRacks(ds, in, models, p); !ok {
		t.Fatal("repair created overlap or capacity violation")
	}
}

func TestFinalEngineeringOutputSeparatesInterfaceAndCableFacts(t *testing.T) {
	p := cm.CmdbPortTemplate{Name: "cage1[2x400G:1]", TemplatePath: "cluster/cage1/planning-mode/2x400G/1", Connector: ptr("OSFP"), SupportedSpeedBps: []int{400000000000}}
	i := plannedInterface("i", "owner", "ethernet", interfacePurpose("compute", "ethernet", "roce"), p)
	if value(i.Attributes.NetworkPurpose) != "roce" || value(i.Attributes.PortName) != p.Name || value(i.Attributes.InterfaceName) == p.Name {
		t.Fatal("network plane or explicit port binding lost", i)
	}
	physical := portItem("p", "owner", "ethernet", "compute", p)
	if physical.Attributes.NetworkPurpose != nil {
		t.Fatal("interface-only purpose put into port request")
	}
	if outputDeviceRole("oob_switch") != "oob-switch" {
		t.Fatal("OOB role incompatible with frozen consumer")
	}
	in, models := fixture(1, 1)
	in.Resources[0].InputVoltageV = ptr(float32(400))
	in.Resources[0].DualFeed = ptr(true)
	racks, _ := makeRacks(in, models, Policy(in))
	eng := rackEngineering(racks[0])
	if eng["power.available_power_w"] != "90000" || eng["power.input_voltage_v"] != "400" || eng["power.dual_feed_declared"] != "true" {
		t.Fatal("declared facility facts lost", eng)
	}
	if _, ok := eng["power.planning_reserve_ratio"]; ok {
		t.Fatal("optimizer policy leaked into CMDB payload")
	}
}

func TestOpticSelectionsReplacePriorExpectedConfiguration(t *testing.T) {
	old := map[string]string{"expected.optic.old.model_revision_id": "old", "location.site": "site"}
	d := c.KickoffPlanningRecord{Kind: "device", Label: "server", Item: item("d", "device", map[string]any{"engineering": old}, nil)}
	eng := map[string]string{"optics.a.model_revision_id": "new", "optics.a.port_name": "OSFP1"}
	e := pair{a: "server", pa: "OSFP1[2x400G:1]", b: "switch", pb: "p1"}
	records := []c.KickoffPlanningRecord{d}
	retainOpticSelections(records, []c.KickoffPlanningRecord{{Kind: "connection", Item: connectionItem("c", e, eng)}})
	got := value(d.Item.Attributes.Engineering)
	if got["expected.optic.OSFP1.model_revision_id"] != "new" || got["expected.optic.old.model_revision_id"] != "" || got["location.site"] != "site" {
		t.Fatal("cable recalculation retained stale module selection or lost independent facts", got)
	}
	retainOpticSelections(records, nil)
	if got["expected.optic.OSFP1.model_revision_id"] != "" {
		t.Fatal("removed optical assembly left a stale selection")
	}
}

func TestGenerationKeepsFixedUAndDoesNotInstantiateRecommendations(t *testing.T) {
	in, models := fixture(3, 1)
	g := &in.DeviceGroups[0]
	g.FixedRack = ptr(in.Resources[0].ResourceKey)
	g.FixedUStart = ptr(float32(5))
	model := models[*g.ModelRevisionId]
	model.Specification.UHeight = ptr(float32(2))
	model.PortTemplates = &[]cm.CmdbPortTemplate{{Name: "eth0", TemplatePath: "cluster/1", PortKind: "ethernet", SupportedSpeedBps: []int{100000000000}}}
	models[model.ModelRevisionId] = model

	proposal := c.KickoffEngineeringProposal{}
	result := Compute(in, proposal, models, nil, nil)
	want := map[string]float32{"GPU-00001": 5, "GPU-00002": 7, "GPU-00003": 9}
	for _, solution := range result.Solutions {
		for _, record := range result.Records[solution.SolutionKey] {
			if record.Kind == "placement" {
				if expected, ok := want[record.Label]; !ok || value(record.UStart) != expected {
					t.Fatalf("unexpected fixed placement: %+v", record)
				}
			}
		}
		if solution.UnplacedCount != 0 || solution.DeviceCount != len(want) {
			t.Fatal(solution)
		}
	}

	sw := cm.CmdbModelRevision{ModelRevisionId: uuid.New()}
	swPorts := []cm.CmdbPortTemplate{
		{Name: "one", TemplatePath: "ports/1", PortKind: "ethernet", SupportedSpeedBps: []int{100000000000}},
		{Name: "two", TemplatePath: "ports/2", PortKind: "ethernet", SupportedSpeedBps: []int{100000000000}},
	}
	sw.PortTemplates = &swPorts
	models[sw.ModelRevisionId] = sw
	in.DeviceGroups = append(in.DeviceGroups, c.KickoffInteractiveDeviceGroup{AssetType: "switch", GroupKey: "leaf", Role: ptr("leaf"), Quantity: 1, ModelRevisionId: &sw.ModelRevisionId})
	proposal.PatternIds = []string{"roce-rail-leaf-spine"}
	sized, issues := SizeSwitches(in, proposal, models)
	if len(sized.DeviceGroups) != 2 || len(issues) != 1 || issues[0].Code != "SWITCH_QUANTITY_RECOMMENDED" {
		t.Fatalf("recommendation must be an issue, outside the device list: %v, %v", sized.DeviceGroups, issues)
	}
}

func TestMixedOOBFleetUsesActualGroupCapacity(t *testing.T) {
	port := cm.CmdbPortTemplate{Name: "mgmt", TemplatePath: "management/bmc", PortKind: "ethernet", Connector: ptr("RJ45"), SupportedSpeedBps: []int{1000000000}}
	host := cm.CmdbModelRevision{ModelRevisionId: uuid.New(), PortTemplates: ptr([]cm.CmdbPortTemplate{port})}
	models := map[uuid.UUID]cm.CmdbModelRevision{host.ModelRevisionId: host}
	groups := []c.KickoffInteractiveDeviceGroup{{GroupKey: "hosts", AssetType: "server", Quantity: 97, ModelRevisionId: &host.ModelRevisionId}}
	for _, n := range []int{32, 64} {
		ports := make([]cm.CmdbPortTemplate, n)
		for i := range ports {
			ports[i] = port
			ports[i].Name = fmt.Sprint(i)
			ports[i].TemplatePath = "ports/" + ports[i].Name
		}
		id := uuid.New()
		models[id] = cm.CmdbModelRevision{ModelRevisionId: id, PortTemplates: &ports}
		groups = append(groups, c.KickoffInteractiveDeviceGroup{GroupKey: fmt.Sprint(n), AssetType: "switch", Quantity: 1, Role: ptr("oob_switch"), ModelRevisionId: &id})
	}
	for i := 0; i < 2; i++ {
		_, issues := SizeSwitches(c.KickoffInteractiveInput{DeviceGroups: groups}, c.KickoffEngineeringProposal{PatternIds: []string{"oob-fanout"}}, models)
		if len(issues) != 1 || issues[0].Count != 1 {
			t.Fatalf("97 management ports, 96 access ports: %+v", issues)
		}
		groups[1], groups[2] = groups[2], groups[1]
	}
}

func TestRecommendedRoCEKeepsPhysicalTechnologyAndPurpose(t *testing.T) {
	port := cm.CmdbPortTemplate{Name: "1", TemplatePath: "cluster/1", PortKind: "ethernet", SupportedSpeedBps: []int{100000000000}}
	host := device{key: "host", kind: "server", model: cm.CmdbModelRevision{PortTemplates: ptr([]cm.CmdbPortTemplate{port})}}
	port.TemplatePath = "ports/1"
	leaf := device{key: "leaf", kind: "switch", role: "leaf", model: cm.CmdbModelRevision{PortTemplates: ptr([]cm.CmdbPortTemplate{port})}}
	ds := []device{host, leaf}
	pairs, _ := network(ds, c.KickoffEngineeringProposal{PatternIds: []string{"roce-rail-leaf-spine"}})
	if len(pairs) != 1 {
		t.Fatal(pairs)
	}
	for _, tc := range []struct {
		technology c.KickoffInteractiveInputNetworkTechnology
		want       string
	}{{"recommend", "roce"}, {"ethernet", "ethernet"}} {
		in := c.KickoffInteractiveInput{NetworkTechnology: tc.technology}
		records, _, _, _, _, _ := planCables(ds, nil, pairs, nil, in, c.KickoffPlanningPolicy{}, nil)
		for _, r := range records {
			switch r.Kind {
			case "connection":
				e := value(r.Item.Attributes.Engineering)
				if e["network.purpose"] != tc.want || e["network.technology"] != "ethernet" {
					t.Fatal(e)
				}
			case "interface":
				if value(r.Item.Attributes.NetworkPurpose) != tc.want {
					t.Fatal(r.Item.Attributes)
				}
			}
		}
	}
}

func TestSelectedSKUUsesItsOwnMediaPath(t *testing.T) {
	in, models := fixture(1, 2)
	in.Resources[0].PathNode = ptr("a")
	in.Resources[1].PathNode = ptr("b")
	in.PathSegments = ptr([]c.KickoffPlanningPath{
		{FromNode: "a", ToNode: "b", LengthM: 3, Media: ptr([]string{"copper"})},
		{FromNode: "a", ToNode: "b", LengthM: 13, Media: ptr([]string{"fiber"})},
	})
	p := Policy(in)
	p.InternalLengthMinM, p.InternalLengthMaxM = ptr(float32(1)), ptr(float32(1))
	p.ServiceSlackM = 1
	rs, _ := makeRacks(in, models, p)
	ds := []device{{key: "a", rack: rs[0].input.ResourceKey}, {key: "b", rack: rs[1].input.ResourceKey}}
	port := cm.CmdbPortTemplate{Name: "1", Connector: ptr("QSFP"), SupportedSpeedBps: []int{100000000000}}
	link := pair{a: "a", b: "b", pa: "1", pb: "1", ap: port, bp: port, plane: "compute", technology: "ethernet"}
	catalog := []cm.CmdbModelRevision{}
	for i, construction := range []string{"AOC", "DAC"} {
		ext := map[string]interface{}{"cable_construction": construction, "length_m": []int{20, 7}[i], "connector_a": "QSFP", "connector_b": "QSFP", "protocols": []string{"Ethernet"}, "aggregate_speed_bps": int64(100000000000)}
		catalog = append(catalog, cm.CmdbModelRevision{ModelRevisionId: uuid.New(), Specification: cm.CmdbModelSpecification{Extensions: &ext}})
	}
	records, _, _, _, _, _ := planCables(ds, rs, []pair{link}, catalog, in, p, catalogTypes(catalog, "cable"))
	for _, record := range records {
		if record.Kind == "connection" {
			if value(record.LengthMaxM) != 6 || value(record.LengthM) != 7 || value(record.ModelRevisionId) != catalog[1].ModelRevisionId {
				t.Fatal(record)
			}
			return
		}
	}
	t.Fatal("missing connection")
}

func TestNetworkKeepsGPUHostBMCAndStorageEndpointsSeparate(t *testing.T) {
	port := func(path string) cm.CmdbPortTemplate {
		return cm.CmdbPortTemplate{Name: path, TemplatePath: path, Connector: ptr("RJ45"), PortKind: "ethernet", SupportedSpeedBps: []int{1000000000}}
	}
	server := device{key: "server", kind: "server", role: "gpu_compute", model: cm.CmdbModelRevision{PortTemplates: ptr([]cm.CmdbPortTemplate{
		port("cluster/p1"), port("management/BMC"), port("management/host"), port("storage-inband/p1"),
	})}}
	switchFor := func(role string) device {
		return device{key: role, role: role, kind: "switch", model: cm.CmdbModelRevision{PortTemplates: ptr([]cm.CmdbPortTemplate{port("ports/p1"), port("ports/p2"), port("ports/p3")})}}
	}
	ds := []device{server, switchFor("leaf"), switchFor("oob_switch"), switchFor(ManagementSwitchRole), switchFor("storage_switch")}
	proposal := c.KickoffEngineeringProposal{PatternIds: []string{"roce-rail-leaf-spine", "oob-fanout", "storage-fanout"}}
	pairs, _ := network(ds, proposal)
	want := map[string]string{"compute": "cluster/p1", "oob": "management/BMC", "management": "management/host", "storage": "storage-inband/p1"}
	if len(pairs) != len(want) {
		t.Fatalf("wanted four distinct pairings, got %d", len(pairs))
	}
	for _, link := range pairs {
		if link.a != "server" || want[link.plane] != link.pa {
			t.Fatal(link)
		}
		delete(want, link.plane)
	}
}

func TestHostManagementRejectsSameRateQSFPForCopperLAN(t *testing.T) {
	lan := cm.CmdbPortTemplate{Name: "LAN", TemplatePath: "management/host", Connector: ptr("RJ45"), PortKind: "ethernet", SupportedSpeedBps: []int{1000000000}}
	optical := lan
	optical.Name, optical.TemplatePath, optical.Connector = "QSFP", "ports/1", ptr("QSFP28")
	copper := lan
	copper.Name, copper.TemplatePath = "RJ45", "ports/2"
	ds := []device{
		{key: "server", kind: "server", model: cm.CmdbModelRevision{PortTemplates: ptr([]cm.CmdbPortTemplate{lan})}},
		{key: "near", kind: "switch", role: ManagementSwitchRole, model: cm.CmdbModelRevision{PortTemplates: ptr([]cm.CmdbPortTemplate{optical})}},
		{key: "far", kind: "switch", role: ManagementSwitchRole, model: cm.CmdbModelRevision{PortTemplates: ptr([]cm.CmdbPortTemplate{copper})}},
	}
	pairs, issues := network(ds, c.KickoffEngineeringProposal{}, placementRouting{score: func(a, b device) []float32 {
		if b.key == "near" {
			return []float32{1}
		}
		return []float32{2}
	}})
	if len(pairs) != 1 || pairs[0].b != "far" {
		t.Fatalf("wrong copper pairing: %+v %+v", pairs, issues)
	}
}

func TestInBandCapacityReportsOnlyCompatiblePorts(t *testing.T) {
	port := func(path, connector string) cm.CmdbPortTemplate {
		return cm.CmdbPortTemplate{Name: path, TemplatePath: path, Connector: ptr(connector),
			PortKind: "ethernet", SupportedSpeedBps: []int{1_000_000_000}}
	}
	lan := port("management/host", "RJ45")
	host := cm.CmdbModelRevision{PortTemplates: ptr([]cm.CmdbPortTemplate{lan})}
	ds := []device{
		{key: "host-a", group: "GPU", kind: "server", model: host},
		{key: "host-b", group: "GPU", kind: "server", model: host},
		{key: "host-c", group: "GPU", kind: "server", model: host},
		{key: "copper", group: "MGMT-COPPER", kind: "switch", role: ManagementSwitchRole,
			model: cm.CmdbModelRevision{PortTemplates: ptr([]cm.CmdbPortTemplate{port("ports/1", "RJ45")})}},
		{key: "optical", group: "MGMT-OPTICAL", kind: "switch", role: ManagementSwitchRole,
			model: cm.CmdbModelRevision{PortTemplates: ptr([]cm.CmdbPortTemplate{port("ports/1", "SFP"), port("ports/2", "SFP")})}},
	}
	links, findings := network(ds, c.KickoffEngineeringProposal{})
	if len(links) != 1 {
		t.Fatalf("expected one compatible in-band port: %+v", links)
	}
	for _, finding := range findings {
		if finding.Code == "ENDPOINT_CAPACITY_GAP" && value(finding.Detail.Plane) == "management" {
			if finding.Count != 2 || !strings.Contains(finding.Message, "铜口 2") ||
				!strings.Contains(finding.Message, "MGMT-COPPER 增加 2 台") {
				t.Fatalf("incorrect compatible-port shortage: %+v", finding)
			}
			return
		}
	}
	t.Fatalf("missing in-band capacity finding: %+v", findings)
}

func TestPlanningAOCRecognizesPublishedCatalogConstruction(t *testing.T) {
	in := c.KickoffInteractiveInput{CablingMethod: ptr(c.KickoffInteractiveInputCablingMethodAoc)}
	for _, check := range []struct {
		construction string
		want         bool
	}{
		{"active optical cable", true},
		{"active_optical", true},
		{"AOC", true},
		{"passive optical cable", false},
		{"DAC", false},
	} {
		spec := cm.CmdbModelSpecification{Extensions: ptr(map[string]interface{}{"cable_construction": check.construction})}
		if got := methodAllows(cm.CmdbModelRevision{Specification: spec}, in); got != check.want {
			t.Errorf("construction %q: got %t, want %t", check.construction, got, check.want)
		}
	}
}

func TestCPUDualHomeKeepsBMCOnSeparatePlane(t *testing.T) {
	port := func(path string) cm.CmdbPortTemplate {
		return cm.CmdbPortTemplate{Name: path, TemplatePath: path, PortKind: "ethernet", Connector: ptr("RJ45"), SupportedSpeedBps: []int{1_000_000_000}}
	}
	ds := []device{{key: "cpu", kind: "server", role: "cpu_compute", model: cm.CmdbModelRevision{PortTemplates: ptr([]cm.CmdbPortTemplate{
		port("management/host/1"), port("management/host/2"), port("management/bmc"),
	})}}}
	for _, item := range [][2]string{{"inband-1", ManagementSwitchRole}, {"inband-2", ManagementSwitchRole}, {"oob-1", "oob_switch"}} {
		ds = append(ds, device{key: item[0], kind: "switch", role: item[1], model: cm.CmdbModelRevision{
			PortTemplates: ptr([]cm.CmdbPortTemplate{port("ports/p1"), port("ports/p2")}),
		}})
	}
	links, _ := network(ds, c.KickoffEngineeringProposal{PatternIds: []string{"oob-fanout"}})
	peers := map[string]bool{}
	oob := 0
	for _, link := range links {
		if link.a == "cpu" && link.plane == "management" {
			peers[link.b] = true
		}
		if link.a == "cpu" && link.plane == "oob" && link.pa == "management/bmc" {
			oob++
		}
	}
	if len(peers) != 2 || oob != 1 {
		t.Fatalf("expected two independent host peers and one BMC link: %+v", links)
	}
}
