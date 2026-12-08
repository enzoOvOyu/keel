package planning

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

func TestStorageSwitchKeepsPortsWithLegacyHostBondSelection(t *testing.T) {
	model := cm.CmdbModelRevision{PortTemplates: ptr([]cm.CmdbPortTemplate{
		{TemplatePath: "storage/uplink1", PortKind: "ethernet", SupportedSpeedBps: []int{400_000_000_000}},
		{TemplatePath: "storage/uplink2", PortKind: "ethernet", SupportedSpeedBps: []int{400_000_000_000}},
	})}
	input := c.KickoffInteractiveDeviceGroup{AssetType: "switch", StorageBondPorts: ptr([]string{"storage/host1", "storage/host2"})}
	actual := deviceEndpointSlots(device{kind: "switch", groupInput: input, model: model}, "storage")
	demand := demandSlots(input, model, nil, "storage")
	if len(actual) != 2 || len(demand) != 2 {
		t.Fatalf("host Bond filtered storage switch ports: pairing=%d sizing=%d", len(actual), len(demand))
	}
}

func TestStorageBreakoutDemandCountsEveryRackTray(t *testing.T) {
	const rate = 200_000_000_000
	model := cm.CmdbModelRevision{
		AssemblyTemplates: ptr([]cm.CmdbAssemblyTemplate{{
			AssetType: "compute_tray", Quantity: 18, PortTemplatePrefix: ptr("compute-tray"),
			ExternalNetworkPurposes: ptr([]cm.CmdbAssemblyTemplateExternalNetworkPurposes{"storage"}),
		}}),
		PortTemplates: ptr([]cm.CmdbPortTemplate{
			{TemplatePath: "compute-tray/storage/S1", PortKind: "ethernet", SupportedSpeedBps: []int{rate}},
			{TemplatePath: "compute-tray/storage/S2", PortKind: "ethernet", SupportedSpeedBps: []int{rate}},
			{TemplatePath: "compute-tray/inband/M1", PortKind: "ethernet", SupportedSpeedBps: []int{rate}},
		}),
	}
	plan := c.KickoffSiteStorageGroup{
		Mode: "dedicated", MinimumMemberCount: ptr(2), MinimumHostGbps: ptr(float32(400)),
		Intent: &c.StorageNetworkIntent{LinkGbps: 400, HostLinkGbps: ptr(200)},
	}
	group := c.KickoffInteractiveDeviceGroup{AssetType: "rack_scale_system"}
	if got := storageFrontLinkDemand(group, model, nil, plan, rate); got != 36 {
		t.Fatalf("got %d 200G switch links, want 36 across the 18 trays", got)
	}
}

func TestSitePowerWithoutZoneReportsOnlyOccupiedUncoveredRacks(t *testing.T) {
	ds := []device{{rack: "R1"}, {rack: "R1"}, {rack: "R2"}, {rack: ""}}
	in := c.KickoffInteractiveInput{SiteConstraints: &c.KickoffSitePlanningConstraints{
		FacilityGroups: ptr([]c.KickoffSiteFacilityGroup{{Kind: "power", Label: "Declared supply", RackKeys: []string{"R1"}, AvailableW: ptr(float32(8000))}}),
	}}
	got := siteFacilityIssues(in, ds)
	if len(got) != 1 || got[0].Code != "SITE_POWER_ZONE_UNCONFIRMED" || got[0].Severity != "info" || got[0].Count != 1 {
		t.Fatalf("expected an advisory for the uncovered occupied rack only: %+v", got)
	}
}

func TestSiteSharedPowerUsesOneCapacityForAllRacks(t *testing.T) {
	site := &c.KickoffSitePlanningConstraints{FacilityGroups: ptr([]c.KickoffSiteFacilityGroup{
		{Kind: "power", Label: "electrical zone", RackKeys: []string{"a", "b"}, AvailableW: ptr(float32(20000)), AvailableAfterFailureW: ptr(float32(16000))},
	})}
	a := &rack{input: c.KickoffInteractiveRackResource{ResourceKey: "a"}}
	b := &rack{input: c.KickoffInteractiveRackResource{ResourceKey: "b"}}
	bindSitePower(site, []*rack{a, b}, true)
	a.addDevicePower(device{power: ptr(float32(10000))})
	if !b.powerFits(device{power: ptr(float32(6000))}, c.KickoffPlanningPolicy{}) ||
		b.powerFits(device{power: ptr(float32(6001))}, c.KickoffPlanningPolicy{}) {
		t.Fatal("rack B did not consume the same surviving supply allowance as rack A")
	}
}

func TestPlacementProjectionDoesNotConsumeSharedSupply(t *testing.T) {
	in, models := fixture(2, 2)
	in.SiteConstraints = &c.KickoffSitePlanningConstraints{FacilityGroups: ptr([]c.KickoffSiteFacilityGroup{
		{Kind: "power", Label: "room", RackKeys: []string{"R00", "R01"}, AvailableW: ptr(float32(30000))},
	})}
	result := Compute(in, c.KickoffEngineeringProposal{}, models, nil, nil)
	if count := result.Solutions[0].UnplacedCount; count != 0 {
		t.Fatalf("projection consumed shared supply: %d devices unplaced", count)
	}
}

func TestSitePathCapacityUsesTheSelectedMedium(t *testing.T) {
	id := uuid.New()
	in := c.KickoffInteractiveInput{
		Resources: []c.KickoffInteractiveRackResource{{ResourceKey: "a", PathNode: ptr("a")}, {ResourceKey: "b", PathNode: ptr("b")}},
		PathSegments: ptr([]c.KickoffPlanningPath{
			{SegmentKey: "short fiber route", FromNode: "a", ToNode: "b", LengthM: 1, Media: ptr([]string{"fiber"})},
			{SegmentKey: "copper route", FromNode: "a", ToNode: "b", LengthM: 4, Media: ptr([]string{"copper"}), AvailableCables: ptr(1)},
		}),
	}
	ds := []device{{key: "a1", rack: "a"}, {key: "b1", rack: "b"}}
	a := pair{a: "a1", b: "b1", pa: "p1", pb: "p1"}
	b := pair{a: "a1", b: "b1", pa: "p2", pb: "p2"}
	records := []c.KickoffPlanningRecord{
		{Kind: "connection", RecordKey: "40-" + plannedConnectionKey(a), Item: connectionItem(plannedConnectionKey(a), a, nil), ModelRevisionId: &id},
		{Kind: "connection", RecordKey: "40-" + plannedConnectionKey(b), Item: connectionItem(plannedConnectionKey(b), b, nil), ModelRevisionId: &id},
	}
	model := cm.CmdbModelRevision{ModelRevisionId: id}
	model.Specification.Extensions = ptr(map[string]any{"cable_construction": "dac"})
	issues := sitePathIssues(in, ds, []pair{a, b}, records, []cm.CmdbModelRevision{model})
	if len(issues) != 1 || issues[0].Code != "SITE_PATH_CAPACITY" || issues[0].Subject != "copper route" || issues[0].Count != 1 {
		t.Fatalf("unexpected capacity diagnostics: %+v", issues)
	}
}

func TestSiteUnknownExternalPeerReservesOnlyTheExactLocalPort(t *testing.T) {
	model := cm.CmdbModelRevision{PortTemplates: ptr([]cm.CmdbPortTemplate{{Name: "swp1", TemplatePath: "fabric/swp1", PortKind: "ethernet", SupportedSpeedBps: []int{100_000_000_000}, Connector: ptr("QSFP28")}})}
	site := &c.KickoffSitePlanningConstraints{ExternalLinks: ptr([]c.KickoffSiteExternalLink{{
		Label: "customer edge", Network: "management",
		Local: c.KickoffSiteEndpoint{Device: "leaf-00001", Port: "fabric/swp1"},
	}})}
	used := map[string]bool{}
	reservations := map[string][]sitePortReservation{}
	pairs, issues := siteExternalPairs([]device{{key: "leaf-00001", kind: "switch", model: model}}, site, used, reservations)
	if len(pairs) != 0 || !used["leaf-00001/swp1"] || len(issues) != 1 || issues[0].Code != "SITE_HANDOFF_REMOTE" {
		t.Fatalf("expected only the exact port reservation while the peer is unknown: %+v %+v %+v", pairs, issues, used)
	}
	records := appendSiteReservations([]c.KickoffPlanningRecord{{
		Kind: "device", Label: "leaf-00001", AssetType: ptr("switch"), Item: &c.KickoffInteractiveItem{},
	}}, reservations)
	if len(records) != 2 || records[1].Item == nil || value(records[1].Item.Attributes.PortName) != "swp1" ||
		value(records[0].Item.Attributes.Engineering)["network.site_handoffs"] != `[{"port":"swp1","label":"customer edge","network":"management"}]` {
		t.Fatalf("fixed local port and handoff details are missing: %+v", records)
	}
}

func TestComputeUsesSameStorageIntentForSizingAndWiring(t *testing.T) {
	group := ptr("workload")
	port := func(name, path, connector string, rate int) cm.CmdbPortTemplate {
		return cm.CmdbPortTemplate{Name: name, TemplatePath: path, Connector: ptr(connector), PortKind: "ethernet", SupportedSpeedBps: []int{rate}}
	}
	const gigabit = 1_000_000_000
	for _, tt := range []struct {
		name         string
		mode         c.KickoffSiteStorageGroupMode
		highPorts    int
		minimumGbps  float32
		wantIssue    bool
		wantCapacity bool
		bond         bool
	}{
		{name: "two independent storage peers", mode: "converged", highPorts: 2, minimumGbps: 200},
		{name: "two explicit storage bond members", mode: "converged", highPorts: 2, minimumGbps: 200, bond: true},
		{name: "ordinary management rate cannot complete storage budget", mode: "converged", highPorts: 2, minimumGbps: 201, wantIssue: true},
		{name: "no switch ports behind the management interface", mode: "converged", minimumGbps: 100, wantIssue: true, wantCapacity: true},
		{name: "disabled group overrides the older dedicated switch flag", mode: "none"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			in, models := fixture(1, 2)
			server := &in.DeviceGroups[0]
			server.NetworkGroup = group
			if tt.bond {
				server.StorageBondPorts = ptr([]string{"storage-inband/p1", "storage-inband/p2"})
			}
			model := models[*server.ModelRevisionId]
			model.PortTemplates = ptr([]cm.CmdbPortTemplate{
				port("host", "management/host", "RJ45", gigabit),
				port("sf1", "storage-inband/p1", "QSFP28", 100*gigabit),
				port("sf2", "storage-inband/p2", "QSFP28", 100*gigabit),
			})
			models[model.ModelRevisionId] = model
			in.IncludeStorage = ptr(true)
			in.SiteConstraints = &c.KickoffSitePlanningConstraints{StorageGroups: ptr([]c.KickoffSiteStorageGroup{{
				NetworkGroup: *group, Mode: tt.mode, MinimumHostGbps: &tt.minimumGbps, MinimumMemberCount: ptr(2),
			}})}
			switchID := uuid.New()
			switchPorts := []cm.CmdbPortTemplate{port("lan", "ports/p1", "RJ45", gigabit)}
			if tt.highPorts > 0 {
				switchPorts = append(switchPorts, port("swp2", "ports/p2", "QSFP28", 100*gigabit), port("swp3", "ports/p3", "QSFP28", 100*gigabit))
			}
			models[switchID] = cm.CmdbModelRevision{ModelRevisionId: switchID, PortTemplates: &switchPorts,
				Specification: cm.CmdbModelSpecification{UHeight: ptr(float32(1)), Infrastructure: &cm.CmdbInfrastructureProfile{Category: "switch", MaximumPowerW: ptr(float32(1000))}}}
			quantity := 2
			if tt.highPorts == 0 {
				quantity = 1
			}
			in.DeviceGroups = append(in.DeviceGroups, c.KickoffInteractiveDeviceGroup{
				GroupKey: "mgmt", AssetType: "switch", Quantity: quantity, ModelRevisionId: &switchID, Role: ptr(ManagementSwitchRole), NetworkGroup: group,
			})
			proposal := c.KickoffEngineeringProposal{PatternIds: []string{"storage-fanout"}}
			in, sizing := SizeSwitches(in, proposal, models)
			recommended := false
			for _, issue := range sizing {
				if issue.Scope == "network" && value(issue.Detail).Plane != nil && *issue.Detail.Plane == "storage" {
					t.Fatalf("dedicated storage was incorrectly retained: %+v", issue)
				}
				recommended = recommended || issue.Code == "SITE_STORAGE_SWITCH_CAPABILITY"
			}
			if recommended != tt.wantCapacity {
				t.Fatalf("management sizing recommendation = %t: %+v", recommended, sizing)
			}
			out := Compute(in, proposal, models, nil, nil)
			if len(out.Solutions) == 0 {
				t.Fatal("generator returned no solutions")
			}
			solution := out.Solutions[0]
			gotIssue := false
			for _, issue := range solution.Issues {
				gotIssue = gotIssue || issue.Code == "SITE_STORAGE_CAPACITY"
			}
			peers := map[string]bool{}
			sharedInterfaces, annotated := 0, 0
			for _, record := range out.Records[solution.SolutionKey] {
				if record.Kind == "interface" && record.Item != nil && value(record.Item.Attributes.NetworkPurpose) == "storage_inband" {
					sharedInterfaces++
				}
				if record.Kind != "connection" || record.Item == nil {
					continue
				}
				if value(record.Plane) == "storage" {
					t.Fatalf("unexpected dedicated storage link: %+v", record)
				}
				eng := value(record.Item.Attributes.Engineering)
				if eng["network.planning_bond_count"] == "2" && eng["network.planning_bond_owner"] == value(record.Item.Attributes.EndpointADevice) {
					annotated++
				}
				if eng["network.storage_on_inband"] == "true" {
					peers[value(record.Item.Attributes.EndpointBDevice)] = true
				}
			}
			expectedAnnotations := 0
			if tt.bond {
				expectedAnnotations = tt.highPorts
			}
			if annotated != expectedAnnotations {
				t.Fatalf("planned bond members = %d, want %d", annotated, expectedAnnotations)
			}
			if sharedInterfaces != 2*tt.highPorts {
				t.Fatalf("expected both planned interfaces per shared connection; got %d", sharedInterfaces)
			}
			if gotIssue != tt.wantIssue || len(peers) != tt.highPorts {
				t.Fatalf("got storage shortfall=%t and peers=%v, issues=%+v", gotIssue, peers, solution.Issues)
			}
		})
	}
}

func TestGPUAndCPUDefinitionsProduceSeparateNetworkTargets(t *testing.T) {
	port := func(path string) cm.CmdbPortTemplate {
		return cm.CmdbPortTemplate{Name: path, TemplatePath: path, PortKind: "ethernet",
			Connector: ptr("RJ45"), SupportedSpeedBps: []int{1_000_000_000}}
	}
	in, models := fixture(1, 2)
	gpu := models[*in.DeviceGroups[0].ModelRevisionId]
	// The same optional port capability can exist in different server
	// configurations; only the selected GPU role consumes the GPU fabric.
	gpu.PortTemplates = ptr([]cm.CmdbPortTemplate{port("cluster/p1"), port("management/host"), port("oob/bmc")})
	models[gpu.ModelRevisionId] = gpu
	cpu := gpu
	cpu.ModelRevisionId = uuid.New()
	models[cpu.ModelRevisionId] = cpu
	in.DeviceGroups = append(in.DeviceGroups, c.KickoffInteractiveDeviceGroup{
		GroupKey: "CPU", AssetType: "server", Quantity: 1, Purpose: "cpu_compute", ModelRevisionId: &cpu.ModelRevisionId,
	})
	for _, role := range []string{"leaf", ManagementSwitchRole, "oob_switch"} {
		id := uuid.New()
		models[id] = cm.CmdbModelRevision{ModelRevisionId: id,
			Specification: cm.CmdbModelSpecification{UHeight: ptr(float32(1)), Infrastructure: &cm.CmdbInfrastructureProfile{Category: "switch", MaximumPowerW: ptr(float32(100))}},
			PortTemplates: ptr([]cm.CmdbPortTemplate{port("ports/p1"), port("ports/p2")})}
		in.DeviceGroups = append(in.DeviceGroups, c.KickoffInteractiveDeviceGroup{
			GroupKey: role, AssetType: "switch", Role: ptr(role), Quantity: 1, ModelRevisionId: &id,
		})
	}
	in.SiteConstraints = &c.KickoffSitePlanningConstraints{
		ExpansionGroups: ptr([]c.KickoffSiteExpansionGroup{{GroupKey: "GPU", TargetQuantity: 64}}),
	}
	proposal := c.KickoffEngineeringProposal{PatternIds: []string{"roce-rail-leaf-spine", "oob-fanout"}}
	in, _ = SizeSwitches(in, proposal, models)
	out := Compute(in, proposal, models, nil, nil)
	if len(out.Solutions) == 0 {
		t.Fatal("expected a generated solution")
	}
	solution := out.Solutions[0]
	for _, issue := range solution.Issues {
		if strings.HasPrefix(issue.Code, "SITE_EXPANSION") {
			t.Fatalf("historical expansion input affected the current generation: %+v", issue)
		}
	}
	endpoints, roles := map[string]bool{}, map[string]string{}
	for _, record := range out.Records[solution.SolutionKey] {
		switch record.Kind {
		case "connection":
			if record.Item != nil {
				endpoints[value(record.Item.Attributes.EndpointADevice)+"/"+value(record.Item.Attributes.EndpointAPort)] = true
			}
		case "device":
			roles[record.Label] = value(record.DeviceRole)
		}
	}
	if roles["CPU-00001"] != "cpu_compute" || roles["GPU-00001"] != "gpu_compute" ||
		endpoints["CPU-00001/cluster/p1"] || !endpoints["GPU-00001/cluster/p1"] ||
		!endpoints["CPU-00001/management/host"] || !endpoints["CPU-00001/oob/bmc"] {
		t.Fatalf("incorrect generated endpoints or roles: %+v %+v", endpoints, roles)
	}
}

func TestDedicatedStorageUsesSelectedRateAndKeepsPeersForEveryHost(t *testing.T) {
	const rate = 200_000_000_000
	const faster = 400_000_000_000
	group := c.KickoffInteractiveDeviceGroup{NetworkGroup: ptr("gpu")}
	model := func(prefix string, count int, rates ...int) cm.CmdbModelRevision {
		var templates []cm.CmdbPortTemplate
		for i := 0; i < count; i++ {
			name := fmt.Sprintf("p%d", i+1)
			templates = append(templates, cm.CmdbPortTemplate{
				Name: name, TemplatePath: prefix + "/" + name,
				PortKind: "ethernet", SupportedSpeedBps: rates,
			})
		}
		return cm.CmdbModelRevision{PortTemplates: &templates}
	}
	host := model("storage", 4, rate, faster)
	hosts := []device{
		{key: "gpu1", kind: "server", groupInput: group, model: host},
		{key: "gpu2", kind: "server", groupInput: group, model: host},
		{key: "cpu1", kind: "server", role: "cpu_compute", groupInput: group, model: model("management", 2, rate)},
		{key: "storage1", kind: "storage", groupInput: group, model: model("storage", 2, rate)},
		{key: "switch-a", kind: "switch", role: "storage_switch", groupInput: group, model: model("ports", 3, rate, faster)},
		{key: "switch-b", kind: "switch", role: "storage_switch", groupInput: group, model: model("ports", 3, rate, faster)},
		{key: "other-gpu", kind: "server", groupInput: c.KickoffInteractiveDeviceGroup{NetworkGroup: ptr("independent")}, model: host},
	}
	site := &c.KickoffSitePlanningConstraints{StorageGroups: ptr([]c.KickoffSiteStorageGroup{{
		NetworkGroup: "gpu", Mode: "dedicated", Source: ptr(c.KickoffSiteStorageGroupSource("project")),
		MinimumMemberCount: ptr(2), MinimumHostGbps: ptr(float32(400)),
		AggregateReadGbps: ptr(float32(800)),
		Intent:            &c.StorageNetworkIntent{Solution: "ddn_ai400x3", Transport: "roce", LinkGbps: 200},
	}})}
	pairs, issues := networkWithSite(hosts, c.KickoffEngineeringProposal{PatternIds: []string{"storage-fanout"}}, site)
	if len(pairs) != 6 || len(issues) != 1 || issues[0].Code != "SITE_STORAGE_CONCURRENT_CUT" ||
		value(issues[0].Detail.Required) != 800 || value(issues[0].Detail.Available) != 400 {
		t.Fatalf("expected intact host links, with 800G concurrent demand against a 400G appliance cut, got %d and %+v", len(pairs), issues)
	}
	(*site.StorageGroups)[0].AggregateReadGbps = nil
	_, noAggregateIssues := networkWithSite(hosts, c.KickoffEngineeringProposal{PatternIds: []string{"storage-fanout"}}, site)
	if len(noAggregateIssues) != 0 {
		t.Fatalf("a per-host minimum must not imply an aggregate workload: %+v", noAggregateIssues)
	}
	(*site.StorageGroups)[0].AggregateWriteGbps = ptr(float32(300))
	_, writeIssues := networkWithSite(hosts, c.KickoffEngineeringProposal{PatternIds: []string{"storage-fanout"}}, site)
	if len(writeIssues) != 1 || writeIssues[0].Code != "SITE_STORAGE_CONCURRENT_CAPACITY" ||
		value(writeIssues[0].Detail.Available) != 400 || writeIssues[0].Severity != "info" {
		t.Fatalf("expected the explicit 300G write target to fit the 400G network: %+v", writeIssues)
	}

	peers := map[string]map[string]bool{}
	for _, link := range pairs {
		if pairRate(link) != rate || commonSpeed(cableLinkProfile(link).ap, cableLinkProfile(link).bp) != rate {
			t.Fatal("the generated link or cable matcher lost the configured rate")
		}
		if peers[link.a] == nil {
			peers[link.a] = map[string]bool{}
		}
		peers[link.a][link.b] = true
	}
	if len(peers["gpu1"]) != 2 || len(peers["gpu2"]) != 2 || len(peers["cpu1"]) != 0 {
		t.Fatalf("unexpected storage peers: %+v", peers)
	}
}

func TestComputeSwitchPlanesKeepWholeFailureDomains(t *testing.T) {
	leaves := []device{{rack: "b"}, {rack: "c"}, {rack: "d"}, {rack: "d"}}
	spines := []device{{rack: "a"}, {rack: "c"}, {rack: "c"}, {rack: "d"}}
	domain := func(d device) string { return d.rack }
	orderSwitchesByDomain(leaves, spines, nil, domain)
	routing := []placementRouting{{domain: domain}}
	if issues := planeDomainIssues("qa", leaves, spines, routing); len(issues) != 0 {
		t.Fatalf("feasible A/B isolation split a fault domain: %+v", issues)
	}
}

func TestDedicatedStorageKeepsHostApplianceAndBackendRatesIndependent(t *testing.T) {
	const hostRate, applianceRate, backendRate = 400_000_000_000, 200_000_000_000, 100_000_000_000
	port := func(path string, rates ...int) cm.CmdbPortTemplate {
		return cm.CmdbPortTemplate{TemplatePath: path, Name: path, PortKind: "ethernet", SupportedSpeedBps: rates}
	}
	ds := []device{
		{key: "host", kind: "server", model: cm.CmdbModelRevision{PortTemplates: ptr([]cm.CmdbPortTemplate{port("storage/host", hostRate)})}},
		{key: "array", kind: "storage", model: cm.CmdbModelRevision{PortTemplates: ptr([]cm.CmdbPortTemplate{
			port("storage/data", applianceRate), port("storage-backend/backend", backendRate),
		})}},
		{key: "front", kind: "switch", role: "storage_switch", model: cm.CmdbModelRevision{PortTemplates: ptr([]cm.CmdbPortTemplate{
			port("data/1", hostRate), port("data/2", applianceRate),
		})}},
		{key: "back", kind: "switch", role: "storage_backend_switch", model: cm.CmdbModelRevision{PortTemplates: ptr([]cm.CmdbPortTemplate{
			port("data/1", backendRate),
		})}},
	}
	site := &c.KickoffSitePlanningConstraints{StorageGroups: ptr([]c.KickoffSiteStorageGroup{{
		Mode: "dedicated", Source: ptr(c.KickoffSiteStorageGroupSource("project")),
		Intent: &c.StorageNetworkIntent{Solution: "custom", Transport: "ethernet", LinkGbps: 200, HostLinkGbps: ptr(400), BackendLinkGbps: ptr(100)},
	}})}
	links, issues := networkWithSite(ds, c.KickoffEngineeringProposal{PatternIds: []string{"storage-fanout"}}, site)
	want := map[string]int{"host/front": hostRate, "array/front": applianceRate, "array/back": backendRate}
	if len(links) != len(want) {
		t.Fatalf("expected three independent links, got %v and %v", links, issues)
	}
	for _, link := range links {
		if pairRate(link) != want[link.a+"/"+link.b] || (link.b == "back") != (link.plane == "storage_backend") {
			t.Fatalf("incorrect storage link: %+v", link)
		}
	}
}

func TestStorageBreakoutPreservesNativeMixedRates(t *testing.T) {
	model := cm.CmdbModelRevision{PortTemplates: ptr([]cm.CmdbPortTemplate{{
		TemplatePath: "data/1", Name: "p1", PortKind: "ethernet", SupportedSpeedBps: []int{100_000_000_000, 400_000_000_000},
		BreakoutModes: ptr([]cm.CmdbBreakoutMode{{ModeName: "2x400G", ChildCount: 2, ChildSpeedBps: 400_000_000_000}}),
	}})}
	group := c.KickoffInteractiveDeviceGroup{AssetType: "switch", Purpose: "storage"}
	intent := c.StorageNetworkIntent{LinkGbps: 100, HostLinkGbps: ptr(400)}
	if got := selectedStorageSwitchModes(group, model, &intent, map[int]int{100_000_000_000: 1, 400_000_000_000: 2}); len(got) != 0 {
		t.Fatalf("an automatic breakout removed the declared 100G appliance rate: %+v", got)
	}
	ports := append([]cm.CmdbPortTemplate{}, value(model.PortTemplates)...)
	spare := ports[0]
	spare.TemplatePath = "data/2"
	spare.Name = "p2"
	model.PortTemplates = ptr(append(ports, spare))
	if got := selectedStorageSwitchModes(group, model, &intent, map[int]int{100_000_000_000: 1, 400_000_000_000: 2}); len(got) != 1 || got[0].TemplatePath != "data/2" {
		t.Fatalf("expected one breakout and one native cage, got %+v", got)
	}
	switchID, hostID := uuid.New(), uuid.New()
	backend := c.KickoffInteractiveDeviceGroup{GroupKey: "private", AssetType: "switch", Purpose: "storage_backend", ModelRevisionId: &switchID}
	intent.BackendLinkGbps = ptr(100)
	input := c.KickoffInteractiveInput{
		DeviceGroups: []c.KickoffInteractiveDeviceGroup{
			{GroupKey: "gpu", AssetType: "server", Purpose: "compute", ModelRevisionId: &hostID},
			backend,
		},
		SiteConstraints: &c.KickoffSitePlanningConstraints{StorageGroups: ptr([]c.KickoffSiteStorageGroup{{Mode: "dedicated", Intent: &intent}})},
	}
	models := map[uuid.UUID]cm.CmdbModelRevision{
		switchID: model,
		hostID: {PortTemplates: ptr([]cm.CmdbPortTemplate{{
			TemplatePath: "compute/1", Name: "eth1", PortKind: "ethernet", SupportedSpeedBps: []int{400_000_000_000},
		}})},
	}
	proposal := c.KickoffEngineeringProposal{}
	got, _ := ApplyProposalModes(input, proposal, models)
	if len(value(got.DeviceGroups[1].PortModes)) != 0 {
		t.Fatalf("GPU port completion overrode the private 100G storage network: %+v", got.DeviceGroups[1])
	}
}

func TestStorageBreakoutReservesDisabledCageAcrossRates(t *testing.T) {
	const applianceRate, hostRate = 100_000_000_000, 400_000_000_000
	mode := cm.CmdbBreakoutMode{ModeName: "2x400G", ChildCount: 2, ChildSpeedBps: hostRate}
	model := cm.CmdbModelRevision{PortTemplates: ptr([]cm.CmdbPortTemplate{
		{TemplatePath: "data/1", Name: "p1", PortKind: "ethernet", SupportedSpeedBps: []int{800_000_000_000}, BreakoutModes: ptr([]cm.CmdbBreakoutMode{mode,
			{ModeName: "8x100G", ChildCount: 8, ChildSpeedBps: applianceRate, RequiresDisabledTemplatePaths: []string{"data/2"}},
		})},
		{TemplatePath: "data/2", Name: "p2", PortKind: "ethernet", SupportedSpeedBps: []int{800_000_000_000}, BreakoutModes: ptr([]cm.CmdbBreakoutMode{mode})},
		{TemplatePath: "data/3", Name: "p3", PortKind: "ethernet", SupportedSpeedBps: []int{800_000_000_000}, BreakoutModes: ptr([]cm.CmdbBreakoutMode{mode})},
	})}
	group := c.KickoffInteractiveDeviceGroup{AssetType: "switch", Purpose: "storage"}
	intent := c.StorageNetworkIntent{LinkGbps: 100, HostLinkGbps: ptr(400)}
	got := selectedStorageSwitchModes(group, model, &intent, map[int]int{applianceRate: 4, hostRate: 2})
	if len(got) != 2 || got[0].TemplatePath != "data/1" || got[1].TemplatePath != "data/3" {
		t.Fatalf("expected 8x100G on cage 1 and 2x400G on cage 3, got %+v", got)
	}
}

func TestDedicatedStorageRequiresReachabilityBeforeReportingCapacity(t *testing.T) {
	const rate = 400_000_000_000
	port := func(name string) cm.CmdbPortTemplate {
		return cm.CmdbPortTemplate{Name: name, TemplatePath: name, PortKind: "ethernet",
			Connector: ptr("OSFP"), SupportedSpeedBps: []int{rate}}
	}
	group := c.KickoffInteractiveDeviceGroup{NetworkGroup: ptr("storage")}
	node := func(key, kind, role string, ports ...cm.CmdbPortTemplate) device {
		return device{key: key, group: key, kind: kind, role: role, groupInput: group,
			model: cm.CmdbModelRevision{PortTemplates: &ports}}
	}
	ds := []device{
		node("client-a", "server", "gpu_compute", port("storage/front")),
		node("client-b", "server", "gpu_compute", port("storage/front")),
		node("array", "storage", "storage_server", port("storage/client")),
		node("leaf-a", "switch", "storage_switch", port("ports/1"), port("ports/2"), port("ports/3")),
		node("leaf-b", "switch", "storage_switch", port("ports/1"), port("ports/2"), port("ports/3")),
	}
	site := &c.KickoffSitePlanningConstraints{StorageGroups: ptr([]c.KickoffSiteStorageGroup{{
		NetworkGroup: "storage", Mode: "dedicated", Source: ptr(c.KickoffSiteStorageGroupSource("project")),
		MinimumMemberCount: ptr(2), AggregateReadGbps: ptr(float32(200)),
		Intent: &c.StorageNetworkIntent{Solution: "custom", Transport: "roce", LinkGbps: 400},
	}})}
	link := func(a, b string) pair {
		return pair{a: a, b: b, ap: port("p1"), bp: port("p1"), plane: "storage", group: "storage", linkRateBPS: rate}
	}
	incomplete := []pair{link("client-a", "leaf-a"), link("client-b", "leaf-b"), link("array", "leaf-a")}
	found := checkSiteStorage(ds, site, incomplete)
	if !slices.ContainsFunc(found, func(i c.KickoffPlanningIssue) bool {
		return i.Code == "SITE_STORAGE_HOST_UNREACHABLE" && i.Count == 1 && slices.Contains(value(i.Detail.GroupKeys), "client-b")
	}) || !slices.ContainsFunc(found, func(i c.KickoffPlanningIssue) bool {
		return i.Code == "SITE_STORAGE_CONCURRENT_PARTIAL" && i.Severity != "info"
	}) {
		t.Fatalf("expected missing host reachability despite enough aggregate bandwidth: %+v", found)
	}
	(*site.StorageGroups)[0].MinimumMemberCount = ptr(1)
	wired, found := networkWithSite(ds, c.KickoffEngineeringProposal{PatternIds: []string{"storage-fanout"}}, site)
	if !slices.ContainsFunc(wired, func(p pair) bool { return p.a == "leaf-a" && p.b == "leaf-b" }) ||
		slices.ContainsFunc(found, func(i c.KickoffPlanningIssue) bool { return i.Code == "SITE_STORAGE_HOST_UNREACHABLE" }) {
		t.Fatalf("expected real switch ports to connect the storage fabric: %+v %+v", wired, found)
	}
}

func TestStoragePrefersConfiguredBreakoutOverNearerNativeCage(t *testing.T) {
	for _, tc := range []struct {
		mode        string
		rate, lanes int
	}{{"4x200G", 200, 4}, {"2x400G", 400, 2}} {
		t.Run(tc.mode, func(t *testing.T) {
			rate := tc.rate * 1_000_000_000
			port := func(name, connector string, speeds ...int) cm.CmdbPortTemplate {
				return cm.CmdbPortTemplate{Name: name, TemplatePath: name, PortKind: "ethernet", Connector: ptr(connector), SupportedSpeedBps: speeds}
			}
			node := func(key, kind, role string, ports ...cm.CmdbPortTemplate) device {
				return device{key: key, group: key, kind: kind, role: role,
					groupInput: c.KickoffInteractiveDeviceGroup{NetworkGroup: ptr("storage")},
					model:      cm.CmdbModelRevision{PortTemplates: &ports}}
			}
			mode := &[]cm.CmdbBreakoutMode{{ModeName: tc.mode, ChildCount: tc.lanes, ChildSpeedBps: rate}}
			split := port("ports/2"+planningModePath+tc.mode+"/1", "OSFP", rate)
			split.BreakoutModes = mode
			ds := []device{
				node("host", "server", "gpu_compute", port("storage/front", "QSFP112", rate)),
				node("leaf-a", "switch", "storage_switch", port("ports/1", "OSFP", 800_000_000_000), port("ports/2", "OSFP", rate)),
				node("leaf-b", "switch", "storage_switch", port("ports/1", "OSFP", 800_000_000_000), port("ports/1a", "OSFP", rate), split),
			}
			site := &c.KickoffSitePlanningConstraints{StorageGroups: ptr([]c.KickoffSiteStorageGroup{{
				NetworkGroup: "storage", Mode: "dedicated", MinimumMemberCount: ptr(1),
				Intent: &c.StorageNetworkIntent{Solution: "custom", Transport: "roce", LinkGbps: 200, HostLinkGbps: ptr(tc.rate)},
			}})}
			wired, _ := networkWithSite(ds, c.KickoffEngineeringProposal{PatternIds: []string{"storage-fanout"}}, site)
			if !slices.ContainsFunc(wired, func(link pair) bool {
				return link.a == "host" && link.b == "leaf-b" && isPlannedChannel(link.bp)
			}) {
				t.Fatalf("expected the configured breakout to serve the host, got %+v", wired)
			}
		})
	}
}
