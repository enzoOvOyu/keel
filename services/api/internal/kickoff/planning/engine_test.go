package planning

import (
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
	"strings"
	"testing"
	"time"
)

func TestSinglePoweredDeviceStillUsesTheSurvivingFeed(t *testing.T) {
	r := &rack{
		feedLimits:     map[string]float32{"A": 4000, "B": 4000},
		failoverLimits: map[string]float32{"A": 3000, "B": 3000},
		feedLoads:      map[string]float32{},
		failoverLoads:  map[string]float32{},
		outletsUsed:    map[string]int{},
	}
	deviceOn := func(w float32, feeds ...string) device {
		return device{power: &w, groupInput: c.KickoffInteractiveDeviceGroup{PsuFeeds: &feeds}}
	}
	r.addDevicePower(deviceOn(1200, "A"))
	if r.singleFeedDevices != 1 || r.failoverLoads["A"] != 1200 || r.failoverLoads["B"] != 0 {
		t.Fatalf("single-feed device has unexpected failover load: %+v", r.failoverLoads)
	}
	if r.powerFits(deviceOn(2000, "A", "B"), c.KickoffPlanningPolicy{}) {
		t.Fatal("normal loads fit, but the surviving A circuit would exceed capacity")
	}
}

func fixture(n, racks int) (c.KickoffInteractiveInput, map[uuid.UUID]cm.CmdbModelRevision) {
	id, rid := uuid.New(), uuid.New()
	in := c.KickoffInteractiveInput{DisplayName: "planning", DeviceGroups: []c.KickoffInteractiveDeviceGroup{{GroupKey: "GPU", AssetType: "server", Quantity: n, ModelDescription: "exact fixture", ModelRevisionId: &id, Purpose: "training"}}, Resources: []c.KickoffInteractiveRackResource{}, Policy: &c.KickoffPlanningPolicy{PowerBasis: "maximum"}}
	models := map[uuid.UUID]cm.CmdbModelRevision{id: {ModelRevisionId: id, Specification: cm.CmdbModelSpecification{UHeight: ptr(float32(10)), Infrastructure: &cm.CmdbInfrastructureProfile{MaximumPowerW: ptr(float32(15000))}}}, rid: {ModelRevisionId: rid, Specification: cm.CmdbModelSpecification{Infrastructure: &cm.CmdbInfrastructureProfile{RackHeightU: ptr(52)}}}}
	for i := 0; i < racks; i++ {
		r := c.KickoffInteractiveRackResource{ResourceKey: fmt.Sprintf("R%02d", i), ModelRevisionId: &rid, AvailablePowerW: ptr(float32(90000))}
		r.AvailableU = append(r.AvailableU, struct {
			Height float32 `json:"height"`
			Start  float32 `json:"start"`
		}{52, 1})
		in.Resources = append(in.Resources, r)
	}
	return in, models
}
func TestSpacePowerAndDeterminism(t *testing.T) {
	for _, v := range [][2]int{{64, 16}, {128, 32}} {
		in, models := fixture(v[0], v[1])
		p := c.KickoffEngineeringProposal{PatternIds: []string{}}
		a, b := Compute(in, p, models, nil, nil), Compute(in, p, models, nil, nil)
		if len(a.Solutions) != 1 || len(a.Records) != 1 || a.Solutions[0].SolutionKey != engineeringSolutionKey {
			t.Fatalf("expected one persisted engineering result, got %d summaries and %d record sets", len(a.Solutions), len(a.Records))
		}
		aa, _ := json.Marshal(a.Records)
		bb, _ := json.Marshal(b.Records)
		if string(aa) != string(bb) {
			t.Fatal("non-deterministic records")
		}
		for _, s := range a.Solutions {
			if s.UnplacedCount != 0 {
				t.Fatal(s)
			}
			seen := map[string]map[int]bool{}
			for _, r := range a.Records[s.SolutionKey] {
				if r.Kind != "placement" {
					continue
				}
				key := *r.RackKey
				if seen[key] == nil {
					seen[key] = map[int]bool{}
				}
				for u := int(*r.UStart * 2); u < int((*r.UStart+*r.UHeight)*2); u++ {
					if seen[key][u] {
						t.Fatal("overlapping U")
					}
					seen[key][u] = true
				}
			}
			for _, r := range s.Racks {
				if *r.PlanningPowerW > 90000 {
					t.Fatal("overloaded")
				}
			}
		}
	}
}
func TestFragmentedIntervalsAndNMinusOne(t *testing.T) {
	in, models := fixture(2, 1)
	in.Resources[0].AvailableU = nil
	for _, v := range [][2]float32{{1, 8}, {15, 8}} {
		in.Resources[0].AvailableU = append(in.Resources[0].AvailableU, struct {
			Height float32 `json:"height"`
			Start  float32 `json:"start"`
		}{v[1], v[0]})
	}
	r := Compute(in, c.KickoffEngineeringProposal{}, models, nil, nil)
	if r.Solutions[0].UnplacedCount != 2 {
		t.Fatal("fragmented free U incorrectly combined")
	}
	in, models = fixture(1, 1)
	in.Policy.RequireNMinusOne = true
	feeds := []c.KickoffPlanningFeed{{FeedKey: "A", CapacityW: 20000, ExistingLoadW: ptr(float32(5000)), ReservedW: ptr(float32(0))}, {FeedKey: "B", CapacityW: 20000, ExistingLoadW: ptr(float32(5000)), ReservedW: ptr(float32(0))}}
	in.Resources[0].Feeds = &feeds
	r = Compute(in, c.KickoffEngineeringProposal{}, models, nil, nil)
	if r.Solutions[0].UnplacedCount != 1 {
		t.Fatal("N-1 ignored transferred existing load")
	}
	in, models = fixture(1, 1)
	model := models[*in.DeviceGroups[0].ModelRevisionId]
	model.Specification.Infrastructure.MaximumPowerW = nil
	models[model.ModelRevisionId] = model
	r = Compute(in, c.KickoffEngineeringProposal{}, models, nil, nil)
	if r.Solutions[0].UnplacedCount != 0 || r.Solutions[0].Racks[0].PlanningPowerW != nil {
		t.Fatal("unknown power must remain unknown and not block placement")
	}
}
func TestHalfUAndFaceIsolation(t *testing.T) {
	in, models := fixture(2, 1)
	m := models[*in.DeviceGroups[0].ModelRevisionId]
	m.Specification.UHeight = ptr(float32(.5))
	models[m.ModelRevisionId] = m
	in.Resources[0].AvailableU[0].Height = 1
	in.DeviceGroups[0].MountingFace = ptr(c.KickoffInteractiveDeviceGroupMountingFace("front"))
	occupied := []c.KickoffPlanningInterval{{Start: 1, Height: 1, Face: ptr(c.KickoffPlanningIntervalFace("rear"))}}
	in.Resources[0].OccupiedU = &occupied
	r := Compute(in, c.KickoffEngineeringProposal{}, models, nil, nil)
	if r.Solutions[0].UnplacedCount != 0 {
		t.Fatal("rear occupancy incorrectly blocks independent front placement")
	}
}

func TestConfirmedRackFactsPreservePowerAndExplicitPSUPlan(t *testing.T) {
	in, models := fixture(1, 1)
	in.Policy.RequireNMinusOne = true
	in.DeviceGroups[0].PsuFeeds = ptr([]string{"B", "A"})
	in.Resources[0].Feeds = ptr([]c.KickoffPlanningFeed{
		{FeedKey: "A", CapacityW: 60000, ExistingLoadW: ptr(float32(0)), ReservedW: ptr(float32(0)), FailureDomain: ptr("feed-a")},
		{FeedKey: "B", CapacityW: 60000, ExistingLoadW: ptr(float32(0)), ReservedW: ptr(float32(0)), FailureDomain: ptr("feed-b")},
	})
	result := Compute(in, c.KickoffEngineeringProposal{}, models, nil, nil)
	for _, solution := range result.Solutions {
		if len(solution.Racks) != 1 {
			t.Fatal("expected one occupied rack", solution.Racks)
		}
		metric := solution.Racks[0]
		found := map[c.KickoffPlanningRecordKind]bool{}
		for _, rec := range result.Records[solution.SolutionKey] {
			if rec.Item == nil {
				continue
			}
			eng := value(rec.Item.Attributes.Engineering)
			switch rec.Kind {
			case "device":
				if eng["power.planned_psu_feeds"] != `["B","A"]` || eng["location.rack_resource_key"] != metric.RackKey {
					t.Fatal("written PSU intent differs from the planning input", eng)
				}
			case "resource":
				loads, _ := json.Marshal(metric.FeedLoads)
				failover, _ := json.Marshal(metric.FeedFailoverLoads)
				if eng["power.planned_feed_loads_w"] != string(loads) || eng["power.planned_feed_failover_loads_w"] != string(failover) ||
					eng["power.planning_coverage"] != metric.PowerCoverage {
					t.Fatal("confirmed rack fields differ from the displayed calculation", eng, metric)
				}
			case "placement":
				if eng["location.rack_resource_key"] != metric.RackKey {
					t.Fatal("placement lost the explicit rack resource key", eng)
				}
			}
			found[rec.Kind] = true
		}
		if !found["device"] || !found["resource"] || !found["placement"] {
			t.Fatal("expected device, placement and rack facts", found)
		}
	}
}
func TestShortestPath(t *testing.T) {
	g := map[string][]pathEdge{"a": {{"b", 5, nil}, {"c", 1, nil}}, "c": {{"b", 2, nil}}}
	if distances(g, "a", "")["b"] != 3 {
		t.Fatal("shortest path")
	}
}
func TestLargeNetworkExpansion(t *testing.T) {
	// Capacity-respecting synthetic calculation benchmark, never production evidence.
	for _, n := range []int{1000, 10000, 20000} {
		in, models := fixture(1, 1)
		id := *in.DeviceGroups[0].ModelRevisionId
		m := models[id]
		ports := []cm.CmdbPortTemplate{}
		for j := 0; j < 8; j++ {
			ports = append(ports, cm.CmdbPortTemplate{TemplatePath: fmt.Sprintf("cluster/%d", j), Name: fmt.Sprintf("p%d", j), PortKind: "physical", SupportedSpeedBps: []int{400000000000}})
		}
		m.PortTemplates = &ports
		models[id] = m
		in.DeviceGroups[0].Quantity = n / 8
		sid := uuid.New()
		switchPorts := []cm.CmdbPortTemplate{}
		for j := 0; j < 64; j++ {
			switchPorts = append(switchPorts, cm.CmdbPortTemplate{TemplatePath: fmt.Sprintf("data/%03d", j), Name: fmt.Sprintf("p%d", j), PortKind: "physical", SupportedSpeedBps: []int{400000000000}})
		}
		models[sid] = cm.CmdbModelRevision{ModelRevisionId: sid, PortTemplates: &switchPorts}
		in.DeviceGroups = append(in.DeviceGroups, c.KickoffInteractiveDeviceGroup{GroupKey: "LEAF", AssetType: "switch", Role: ptr("leaf"), Quantity: (n+31)/32 + 8, ModelRevisionId: &sid})
		ds := []device{}
		for _, g := range in.DeviceGroups {
			for i := 0; i < g.Quantity; i++ {
				ds = append(ds, device{key: fmt.Sprintf("%s-%d", g.GroupKey, i), kind: g.AssetType, role: value(g.Role), model: models[*g.ModelRevisionId]})
			}
		}
		start := time.Now()
		pairs, issues := network(ds, c.KickoffEngineeringProposal{PatternIds: []string{"roce-rail-leaf-spine"}})
		if len(pairs) != n {
			t.Fatalf("%d: got %d %v", n, len(pairs), issues)
		}
		used := map[string]bool{}
		for _, p := range pairs {
			for _, e := range []string{p.a + "/" + p.pa, p.b + "/" + p.pb} {
				if used[e] {
					t.Fatal("port reused")
				}
				used[e] = true
			}
		}
		t.Logf("%d physical planning pairs: %s", n, time.Since(start))
	}
}

func TestCableLengthSelectionAndPinnedRecalculation(t *testing.T) {
	in, models := fixture(1, 3)
	policy := Policy(in)
	policy.InternalLengthMinM = ptr(float32(1))
	policy.InternalLengthMaxM = ptr(float32(1))
	in.Policy = &policy
	for n := range in.Resources {
		in.Resources[n].PathNode = ptr(fmt.Sprintf("r%d", n))
	}
	paths := []c.KickoffPlanningPath{{SegmentKey: "one", FromNode: "r0", ToNode: "r1", LengthM: 1}, {SegmentKey: "two", FromNode: "r0", ToNode: "r2", LengthM: 6}}
	in.PathSegments = &paths
	ports := []cm.CmdbPortTemplate{{Name: "1", Connector: ptr("RJ45"), SupportedSpeedBps: []int{1000000000}}, {Name: "2", Connector: ptr("RJ45"), SupportedSpeedBps: []int{1000000000}}}
	ds := []device{{key: "a", rack: in.Resources[0].ResourceKey}, {key: "b", rack: in.Resources[1].ResourceKey}, {key: "c", rack: in.Resources[2].ResourceKey}}
	pairs := []pair{{a: "a", b: "b", pa: "1", pb: "1", ap: ports[0], bp: ports[0], plane: "oob", technology: "ethernet"}, {a: "a", b: "c", pa: "2", pb: "2", ap: ports[1], bp: ports[1], plane: "oob", technology: "ethernet"}}
	catalog := []cm.CmdbModelRevision{}
	for _, length := range []float64{5, 10} {
		ext := map[string]interface{}{"product_kind": "cable", "connector_a": "RJ45", "connector_b": "RJ45", "length_m": length, "aggregate_speed_bps": float64(1000000000), "protocols": []interface{}{"Ethernet"}}
		catalog = append(catalog, cm.CmdbModelRevision{ModelRevisionId: uuid.New(), Specification: cm.CmdbModelSpecification{Extensions: &ext}})
	}
	racks, _ := makeRacks(in, models, policy)
	_, bom, _, length, _, issues := planCables(ds, racks, pairs, catalog, in, policy, catalogTypes(catalog, "cable"))
	if len(bom) != 2 || value(length) != 15 {
		t.Fatal("select the minimum suitable standard length for each route", bom, length, issues)
	}
	stockInput := in
	stockInput.MaterialDemands = &[]c.KickoffPlanningMaterialDemand{{ModelRevisionId: catalog[1].ModelRevisionId, MaterialType: "cable", Quantity: 3, Applications: &[]c.KickoffMaterialApplication{"oob_access"}}}
	stockInput.PathSegments = &[]c.KickoffPlanningPath{{SegmentKey: "tray-entry", FromNode: "r0", ToNode: "tray-A", LengthM: 1, Kind: ptr("overhead")}, {SegmentKey: "tray-near", FromNode: "tray-A", ToNode: "r1", LengthM: 1, Kind: ptr("overhead")}, {SegmentKey: "tray-far", FromNode: "tray-A", ToNode: "r2", LengthM: 5, Kind: ptr("overhead")}}
	_, stockBOM, _, stockMeters, _, _ := planCables(ds, racks, pairs, catalog, stockInput, policy, catalogTypes(catalog, "cable"))
	if len(stockBOM) != 1 || value(stockBOM[0].ModelRevisionId) != catalog[1].ModelRevisionId || value(stockBOM[0].Quantity) != 2 || value(stockMeters) != 20 {
		t.Fatalf("BOM did not constrain both tray runs: %+v", stockBOM)
	}
	if u := value(stockBOM[0].MaterialUses); len(u) != 1 || u[0].Application != "oob_access" {
		t.Fatalf("wrong stock use: %+v", u)
	}
	if !SamePlacementInputs(in, stockInput) {
		t.Fatal("material stock recalculated placements")
	}
	clone := in
	newPaths := append([]c.KickoffPlanningPath{}, *in.PathSegments...)
	newPaths[0].LengthM = 2
	clone.PathSegments = &newPaths
	if !SamePlacementInputs(in, clone) {
		t.Fatal("path-only change invalidated placement")
	}
	clone.DeviceGroups = append([]c.KickoffInteractiveDeviceGroup{}, in.DeviceGroups...)
	clone.DeviceGroups[0].Quantity++
	if SamePlacementInputs(in, clone) {
		t.Fatal("demand change reused stale placement")
	}
}
func TestExplicitRoleAndExpectedPortKinds(t *testing.T) {
	in, models := fixture(64, 16)
	id := *in.DeviceGroups[0].ModelRevisionId
	server := models[id]
	serverPorts := []cm.CmdbPortTemplate{}
	for n := 0; n < 8; n++ {
		serverPorts = append(serverPorts, cm.CmdbPortTemplate{TemplatePath: fmt.Sprintf("cluster/%d", n), Name: fmt.Sprint(n), PortKind: "ethernet", SupportedSpeedBps: []int{800000000000}})
	}
	server.PortTemplates = &serverPorts
	models[id] = server
	sid := uuid.New()
	ports := []cm.CmdbPortTemplate{}
	for n := 0; n < 64; n++ {
		ports = append(ports, cm.CmdbPortTemplate{TemplatePath: fmt.Sprint(n), Name: fmt.Sprint(n), PortKind: "ethernet", SupportedSpeedBps: []int{800000000000}})
	}
	models[sid] = cm.CmdbModelRevision{ModelRevisionId: sid, PortTemplates: &ports}
	in.ComputePattern = ptr(c.KickoffInteractiveInputComputePattern("roce-rail-leaf-spine"))
	in.DeviceGroups = append(in.DeviceGroups, c.KickoffInteractiveDeviceGroup{GroupKey: "network", AssetType: "switch", Quantity: 36, ModelRevisionId: &sid})
	out := AssignSwitches(in, c.KickoffEngineeringProposal{PatternIds: []string{"roce-rail-leaf-spine"}}, models)
	counts := map[string]int{}
	for _, g := range out.DeviceGroups {
		counts[value(g.Role)] += g.Quantity
	}
	if counts["leaf"] != 16 || counts["spine"] != 8 {
		t.Fatal("role and port budget", counts)
	}
	checks := strings.Join(CheckDeviceDemand(in, models, "en"), "\n")
	if !strings.Contains(checks, "network · 12 switches") {
		t.Fatalf("input check did not report the unassigned remainder: %s", checks)
	}
	result := Compute(out, c.KickoffEngineeringProposal{}, models, nil, nil)
	if len(result.Solutions) == 0 {
		t.Fatal("expected a generated plan")
	}
	for _, solution := range result.Solutions {
		found := false
		for _, issue := range solution.Issues {
			found = found || issue.Code == "SWITCH_ROLE_PENDING" && issue.Subject == "network" && issue.Count == 12
		}
		if !found {
			t.Fatalf("plan did not report the unassigned remainder: %v", solution.Issues)
		}
		switches, pending := 0, 0
		for _, record := range result.Records[solution.SolutionKey] {
			if record.Kind == "device" && value(record.AssetType) == "switch" {
				switches++
				if switchRolePending(c.KickoffInteractiveDeviceGroup{AssetType: "switch", Role: record.DeviceRole}) {
					pending++
				}
			}
		}
		if switches != 36 || pending != 12 {
			t.Fatalf("generated %d switch records, %d pending; want 36 and 12", switches, pending)
		}
	}
}

func TestCableSpatialEnvelopeAndCatalogQuantity(t *testing.T) {
	port := cm.CmdbPortTemplate{Name: "eth1", Connector: ptr("RJ45"), SupportedSpeedBps: []int{1000000000}}
	mk := func(length float64) cm.CmdbModelRevision {
		x := map[string]interface{}{"product_kind": "cable", "connector_a": "RJ45", "connector_b": "RJ45", "length_m": length, "protocols": []interface{}{"Ethernet"}, "aggregate_speed_bps": float64(1000000000)}
		return cm.CmdbModelRevision{ModelRevisionId: uuid.New(), Specification: cm.CmdbModelSpecification{Extensions: &x}}
	}
	r := &rack{input: c.KickoffInteractiveRackResource{ResourceKey: "R1"}, heightU: 52, depthM: 1, widthM: 0.6}
	a := device{key: "server", rack: "R1", start: 2, height: 1}
	b := device{key: "switch", rack: "R1", start: 42, height: 1}
	p := c.KickoffPlanningPolicy{}
	lo, hi, basis := cableRouteRange(a, b, r, r, nil, nil, p)
	if basis == "unknown" || lo < 1.7 || hi < 3.42 || hi > 3.43 {
		t.Fatalf("U/geometry not included: %g–%g %s", lo, hi, basis)
	}
	near := b
	near.start = 3
	_, nearHi, _ := cableRouteRange(a, near, r, r, nil, nil, p)
	if nearHi >= hi {
		t.Fatal("changing U placement did not change spatial estimate")
	}
	pairs := []pair{{a: "server", b: "switch", pa: "eth1", pb: "eth1", ap: port, bp: port, plane: "oob", technology: "ethernet"}}
	ds := []device{a, b}
	catalog := []cm.CmdbModelRevision{mk(2), mk(4), mk(5)}
	records, bom, _, _, _, _ := planCables(ds, []*rack{r}, pairs, catalog, c.KickoffInteractiveInput{}, p, catalogTypes(catalog, "cable"))
	if len(bom) != 1 || value(bom[0].LengthM) != 4 || value(bom[0].Quantity) != 1 {
		t.Fatal("spatial bound did not select the fitting catalog SKU", bom)
	}
	for _, v := range records {
		if v.Kind == "connection" && v.Item != nil && v.Item.Attributes.Engineering != nil {
			if length := (*v.Item.Attributes.Engineering)["cable.length"]; length != "4m" {
				t.Fatal("selected nominal SKU length missing from planned cable payload", length)
			}
			if _, exists := (*v.Item.Attributes.Engineering)["cable.route_length_max_m"]; exists {
				t.Fatal("calculated route leaked into CMDB instance payload")
			}
		}
	}
	// Unknown route retains all specification options and the complete demand count.
	ds[1].rack = "R2"
	r2 := &rack{input: c.KickoffInteractiveRackResource{ResourceKey: "R2"}, heightU: 52, depthM: 1, widthM: 0.6}
	_, bom, _, total, _, _ := planCables(ds, []*rack{r, r2}, pairs, catalog, c.KickoffInteractiveInput{}, p, catalogTypes(catalog, "cable"))
	if len(bom) != 1 || bom[0].ModelRevisionId != nil || value(bom[0].Quantity) != 1 || len(value(bom[0].CableCandidates)) != len(catalog) || total != nil {
		t.Fatal("unknown path lost demand or silently chose shortest SKU", bom)
	}
}

func TestMaterialBOMOpticUseFollowsNetworkAndEndpoint(t *testing.T) {
	model := cm.CmdbModelRevision{ModelRevisionId: uuid.New()}
	d := c.KickoffPlanningMaterialDemand{ModelRevisionId: model.ModelRevisionId, MaterialType: "optic", Quantity: 2, SourceUses: ptr([]string{"RDMA-TOR两端 + TCP-LF侧"}), Applications: ptr([]c.KickoffMaterialApplication{"compute_uplink", "management_uplink"})}
	rules := newMaterialPolicy(c.KickoffInteractiveInput{MaterialDemands: &[]c.KickoffPlanningMaterialDemand{d}}, nil)
	lower, upper := device{kind: "switch", role: "leaf"}, device{kind: "switch", role: "spine"}
	if !rules.opticAllowed("compute_uplink", lower, model) || !rules.opticAllowed("compute_uplink", upper, model) || rules.opticAllowed("management_uplink", lower, model) || !rules.opticAllowed("management_uplink", upper, model) || rules.opticAllowed("oob_access", lower, model) {
		t.Fatal("optic applied outside its stated service or endpoint")
	}
}
