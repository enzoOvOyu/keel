package planning

import (
	"fmt"
	"runtime"
	"testing"
	"time"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

func TestRoomDimensionsDriveCableEstimateAndGeneratedResources(t *testing.T) {
	in, models := fixture(2, 4)
	rid := *in.Resources[0].ModelRevisionId
	rm := models[rid]
	rm.Specification.WidthMm = ptr(float32(600))
	rm.Specification.DepthMm = ptr(float32(1200))
	models[rid] = rm
	spec := c.KickoffRoomLayoutSpecification{LayoutId: uuid.New(), Room: "Room", RowCounts: []int{2, 2}, FirstRowFacing: "positive_y", Alternating: true, RackGapM: ptr(float32(.1)), ColdAisleM: ptr(float32(1.2)), HotAisleM: ptr(float32(1.2)), RoutingKind: ptr(c.KickoffRoomLayoutSpecificationRoutingKind("overhead")), RoutingOffsetM: ptr(float32(3)), CrossRowAt: ptr(c.KickoffRoomLayoutSpecificationCrossRowAt("row_start"))}
	for n := range in.Resources {
		r := &in.Resources[n]
		r.Room = ptr("Room")
		r.Row = ptr(fmt.Sprintf("%c", 'A'+n/2))
		r.RowOrder = ptr(n%2 + 1)
	}
	in.RoomLayouts = &[]c.KickoffRoomLayoutSpecification{spec}
	rs, issues := makeRacks(in, models, Policy(in))
	if len(issues) != 0 {
		t.Fatal(issues)
	}
	a := device{key: "a", rack: rs[0].input.ResourceKey, start: 1, height: 2, face: "front"}
	b := device{key: "b", rack: rs[2].input.ResourceKey, start: 10, height: 2, face: "front"}
	lo, hi, basis := cableRouteRange(a, b, rs[0], rs[2], nil, map[string]map[string]float32{}, Policy(in))
	if basis != "planning_room_orthogonal_envelope" || hi <= lo || lo <= 0 {
		t.Fatal(lo, hi, basis)
	}
	// Wider aisle and a higher tray must affect the upper requirement, not merely the canvas.
	(*in.RoomLayouts)[0].ColdAisleM = ptr(float32(3.2))
	(*in.RoomLayouts)[0].RoutingOffsetM = ptr(float32(4))
	wider, _ := makeRacks(in, models, Policy(in))
	_, larger, _ := cableRouteRange(a, b, wider[0], wider[2], nil, map[string]map[string]float32{}, Policy(in))
	if larger <= hi+3.9 {
		t.Fatalf("room dimensions ignored: before %g after %g", hi, larger)
	}
	// Missing cross-row route remains unknown without losing the valid source resources.
	(*in.RoomLayouts)[0].CrossRowAt = nil
	unknown, _ := makeRacks(in, models, Policy(in))
	if _, _, basis = cableRouteRange(a, b, unknown[0], unknown[2], nil, map[string]map[string]float32{}, Policy(in)); basis != "unknown" {
		t.Fatal("invented cross-row route")
	}
	result := Compute(in, c.KickoffEngineeringProposal{}, models, nil, nil)
	count := 0
	for _, r := range result.Records["balanced"] {
		if r.Kind == "resource" {
			count++
			if r.RackLayout == nil || r.RoomLayoutId == nil || r.Item == nil || r.Item.Attributes.Engineering == nil || (*r.Item.Attributes.Engineering)["location.room"] != "Room" {
				t.Fatal("room geometry or reviewed location lost", r)
			}
		}
	}
	if count != 4 {
		t.Fatal(count)
	}
}

func TestDrawingAislesDriveFacingAndConstrainCableEstimate(t *testing.T) {
	in, models := fixture(2, 2)
	aKey, bKey := in.Resources[0].ResourceKey, in.Resources[1].ResourceKey
	for i, row := range []string{"A", "B"} {
		in.Resources[i].Room, in.Resources[i].Row = ptr("CAD"), ptr(row)
		in.Resources[i].RowOrder = ptr(1)
	}
	spec := c.KickoffRoomLayoutSpecification{
		LayoutId: uuid.New(), Room: "CAD", RowNames: ptr([]string{"A", "B"}),
		RowCounts: []int{1, 1}, FirstRowFacing: "positive_y",
		RoutingKind:    ptr(c.KickoffRoomLayoutSpecificationRoutingKind("overhead")),
		RoutingOffsetM: ptr(float32(3)), CrossRowAt: ptr(c.KickoffRoomLayoutSpecificationCrossRowAt("row_start")),
		Drawing: &c.KickoffDrawingLayoutSource{
			SourceDocumentId: uuid.New(), RoomKey: "hall", Page: 1,
			Scale: &c.KickoffDrawingScale{MetersPerPoint: .1},
			Placements: []c.KickoffDrawingPlacement{
				{ResourceKey: aKey, Box: c.KickoffDrawingBox{Width: 6, Height: 12}},
				{ResourceKey: bKey, Box: c.KickoffDrawingBox{X: 44, Y: 30, Width: 6, Height: 12}},
			},
			RowClearances:   ptr([]c.KickoffDrawingClearance{{RowA: "A", RowB: "B", Kind: ptr(c.KickoffDrawingClearanceKind("hot")), Box: c.KickoffDrawingBox{Y: 12, Width: 50, Height: 18}}}),
			SpatialFeatures: ptr([]c.KickoffDrawingSpatialFeature{{Kind: "aisle_containment", Box: c.KickoffDrawingBox{Y: 13, Width: 35, Height: 14}}}),
		},
	}
	in.RoomLayouts = ptr([]c.KickoffRoomLayoutSpecification{spec})
	rs, _ := makeRacks(in, models, Policy(in))
	if rs[0].room.drawing.Facing != "negative_y" || rs[1].room.drawing.Facing != "positive_y" {
		t.Fatal("the facing on generated rack placements must match the hot aisle")
	}
	out := Compute(in, c.KickoffEngineeringProposal{}, models, nil, ModelKinds{})
	facings := map[string]string{aKey: "negative_y", bKey: "positive_y"}
	mapped := 0
	for _, record := range out.Records["balanced"] {
		if record.Kind != "resource" {
			continue
		}
		want := facings[record.Label]
		if record.RackLayout == nil || string(record.RackLayout.Facing) != want || record.Item == nil ||
			record.Item.Attributes.Engineering == nil ||
			(*record.Item.Attributes.Engineering)["location.planning_facing"] != want ||
			(*record.Item.Attributes.Engineering)["location.planning_coordinate_basis"] != "kickoff_room_layout" {
			t.Fatalf("rack %s did not retain its drawing-facing CMDB planning attributes", record.Label)
		}
		mapped++
	}
	if mapped != len(facings) {
		t.Fatalf("expected %d drawing racks in the planning records, got %d", len(facings), mapped)
	}
	a := device{rack: aKey, start: 1, height: 2, face: "rear"}
	b := device{rack: bKey, start: 2, height: 2, face: "rear"}
	if _, _, basis := cableRouteRange(a, b, rs[0], rs[1], nil, nil, Policy(in)); basis != "unknown" {
		t.Fatalf("an estimated route must not cross the drawn enclosure: %s", basis)
	}
	(*in.RoomLayouts)[0].CrossRowAt = ptr(c.KickoffRoomLayoutSpecificationCrossRowAt("row_end"))
	rs, _ = makeRacks(in, models, Policy(in))
	if lo, hi, basis := cableRouteRange(a, b, rs[0], rs[1], nil, nil, Policy(in)); basis == "unknown" || hi <= lo || lo <= 0 {
		t.Fatalf("confirmed unobstructed row end should yield a range: %g %g %s", lo, hi, basis)
	}
}

func TestNetworkDemandDoesNotWireSparePortsOrLoseManagement(t *testing.T) {
	port := func(name, path string) cm.CmdbPortTemplate {
		return cm.CmdbPortTemplate{Name: name, TemplatePath: path, PortKind: "ethernet", Connector: ptr("RJ45"), SupportedSpeedBps: []int{1000000000}}
	}
	serverModel := cm.CmdbModelRevision{PortTemplates: ptr([]cm.CmdbPortTemplate{port("data", "cluster/1"), port("bmc", "management/bmc")})}
	switchModel := cm.CmdbModelRevision{PortTemplates: ptr([]cm.CmdbPortTemplate{port("1", "data/1"), port("2", "data/2"), port("3", "data/3"), port("4", "data/4"), port("mgmt", "management/eth0")})}
	ds := []device{{key: "server", kind: "server", model: serverModel}, {key: "leaf", kind: "switch", role: "leaf", model: switchModel}, {key: "spine", kind: "switch", role: "spine", model: switchModel}, {key: "oob", kind: "switch", role: "oob_switch", model: switchModel}}
	pairs, issues := network(ds, c.KickoffEngineeringProposal{PatternIds: []string{"roce-rail-leaf-spine", "roce-rail-leaf-spine", "oob-fanout"}})
	compute, oob := 0, 0
	seen := map[string]bool{}
	for _, p := range pairs {
		if p.plane == "compute" {
			compute++
			if p.pa == "mgmt" || p.pb == "mgmt" {
				t.Fatal("management cage used as compute")
			}
		} else {
			oob++
		}
		for _, end := range []string{p.a + "/" + p.pa, p.b + "/" + p.pb} {
			if seen[end] {
				t.Fatal("port reused", p)
			}
			seen[end] = true
		}
	}
	if compute != 2 || oob != 3 {
		t.Fatal("wanted one server downlink + one uplink and server/leaf/spine management", compute, oob, issues)
	}
}

func TestNetworkGroupsCannotCrossConnect(t *testing.T) {
	p := []cm.CmdbPortTemplate{{Name: "1", TemplatePath: "cluster/1", PortKind: "ethernet", SupportedSpeedBps: []int{1000000000}}}
	m := cm.CmdbModelRevision{PortTemplates: &p}
	ds := []device{{key: "a", kind: "server", model: m, groupInput: c.KickoffInteractiveDeviceGroup{NetworkGroup: ptr("A")}}, {key: "b-leaf", kind: "switch", role: "leaf", model: m, groupInput: c.KickoffInteractiveDeviceGroup{NetworkGroup: ptr("B")}}}
	pairs, issues := network(ds, c.KickoffEngineeringProposal{PatternIds: []string{"ethernet-dual-plane"}})
	if len(pairs) != 0 || len(issues) == 0 {
		t.Fatal("cross-connected independent network groups", pairs)
	}
}

func TestProcurementPreservesOpticDemandAndDoesNotChooseUnknownLength(t *testing.T) {
	port := cm.CmdbPortTemplate{Name: "1", Connector: ptr("OSFP"), SupportedSpeedBps: []int{800000000000}}
	pairs := []pair{{a: "a", b: "b", pa: "1", pb: "1", ap: port, bp: port, technology: "ethernet", plane: "compute"}}
	x := map[string]interface{}{"product_kind": "optic", "electrical_connector": "OSFP", "optical_connector": "MPO-16/APC", "optical_port_count": float64(1), "aggregate_speed_bps": float64(800000000000), "protocols": []interface{}{"Ethernet"}}
	m := cm.CmdbModelRevision{ModelRevisionId: uuid.New(), Specification: cm.CmdbModelSpecification{Extensions: &x}}
	records, bom, _, _, _, _ := planCables([]device{{key: "a"}, {key: "b"}}, nil, pairs, []cm.CmdbModelRevision{m}, c.KickoffInteractiveInput{}, Policy(c.KickoffInteractiveInput{}), "balanced", ModelKinds{m.ModelRevisionId: "optic"})
	links, requirements, opticEndpoints := 0, 0, 0
	for _, r := range records {
		if r.Kind == "connection" {
			links++
			if r.ModelRevisionId != nil || r.LengthM != nil {
				t.Fatal("invented cable from an optic", r)
			}
		}
	}
	for _, r := range bom {
		if value(r.ProcurementKind) == "optic_requirement" {
			opticEndpoints += value(r.Quantity)
			if len(value(r.CableCandidates)) != 1 {
				t.Fatal("optic candidates lost")
			}
		} else {
			requirements += value(r.Quantity)
		}
	}
	if links != 1 || requirements != 1 || opticEndpoints != 2 {
		t.Fatal("lost or double-counted optical option", links, requirements, opticEndpoints)
	}
	// A sole direct SKU with an unknown path still needs an explicit length decision.
	x = map[string]interface{}{"product_kind": "cable", "connector_a": "OSFP", "connector_b": "OSFP", "length_m": float64(1), "aggregate_speed_bps": float64(800000000000), "protocols": []interface{}{"Ethernet"}}
	m.Specification.Extensions = &x
	records, _, _, _, _, _ = planCables([]device{{key: "a"}, {key: "b"}}, nil, pairs, []cm.CmdbModelRevision{m}, c.KickoffInteractiveInput{}, Policy(c.KickoffInteractiveInput{}), "balanced", ModelKinds{m.ModelRevisionId: "cable"})
	for _, r := range records {
		if r.Kind == "connection" && r.ModelRevisionId != nil {
			t.Fatal("selected length with unknown path")
		}
	}
}

func TestCableRouteHonorsPermittedMedia(t *testing.T) {
	in := c.KickoffInteractiveInput{PathSegments: ptr([]c.KickoffPlanningPath{{FromNode: "a", ToNode: "b", LengthM: 1, Media: ptr([]string{"fiber"})}, {FromNode: "a", ToNode: "c", LengthM: 4, Media: ptr([]string{"copper"})}, {FromNode: "c", ToNode: "b", LengthM: 5, Media: ptr([]string{"copper"})}})}
	if got := distances(mediumGraph(in, "copper"), "a", "")["b"]; got != 9 {
		t.Fatal("copper took fiber-only shortcut", got)
	}
	if got := distances(mediumGraph(in, "fiber"), "a", "")["b"]; got != 1 {
		t.Fatal(got)
	}
}

func TestBatchCableProcurementScale(t *testing.T) {
	for _, count := range []int{1000, 10000, 20000} {
		port := cm.CmdbPortTemplate{Name: "1", Connector: ptr("RJ45"), SupportedSpeedBps: []int{1000000000}}
		rs := []*rack{{input: c.KickoffInteractiveRackResource{ResourceKey: "r"}, heightU: 52, depthM: 1.2, widthM: .6}}
		ds := make([]device, 0, count*2)
		pairs := make([]pair, 0, count)
		for n := 0; n < count; n++ {
			a, b := fmt.Sprintf("a-%d", n), fmt.Sprintf("b-%d", n)
			ds = append(ds, device{key: a, rack: "r", start: 1, height: 1}, device{key: b, rack: "r", start: 2, height: 1})
			pairs = append(pairs, pair{a: a, b: b, pa: "1", pb: "1", ap: port, bp: port, plane: "oob", technology: "ethernet"})
		}
		x := map[string]interface{}{"product_kind": "cable", "connector_a": "RJ45", "connector_b": "RJ45", "length_m": float64(5), "aggregate_speed_bps": float64(1000000000), "protocols": []interface{}{"Ethernet"}}
		catalog := []cm.CmdbModelRevision{{ModelRevisionId: uuid.New(), Specification: cm.CmdbModelSpecification{Extensions: &x}}}
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		start := time.Now()
		records, bom, _, total, _, issues := planCables(ds, rs, pairs, catalog, c.KickoffInteractiveInput{}, Policy(c.KickoffInteractiveInput{}), "balanced", catalogTypes(catalog, "cable"))
		runtime.ReadMemStats(&after)
		if len(records) != count*5 || len(bom) != 1 || value(bom[0].Quantity) != count || total == nil || len(issues) != 0 {
			t.Fatal("batch lost data", count, len(records), bom, issues)
		}
		t.Logf("%d planning connections: %s; allocated %d bytes", count, time.Since(start), after.TotalAlloc-before.TotalAlloc)
	}
}

func TestExplicitPduResourcesBecomeAssetsWithoutInvented0UPlacement(t *testing.T) {
	in, models := fixture(1, 1)
	pdu := c.KickoffPlanningPDU{ResourceKey: "PDU-A", FeedKey: "A"}
	in.Resources[0].Pdus = ptr([]c.KickoffPlanningPDU{pdu, pdu})
	r := Compute(in, c.KickoffEngineeringProposal{}, models, nil, nil)
	count := 0
	for _, v := range r.Records["balanced"] {
		if value(v.AssetType) == "pdu" && v.Kind == "device" {
			count++
			if v.Item == nil || value(v.Item.Attributes.RackName) != in.Resources[0].ResourceKey {
				t.Fatal("PDU identity/rack source dropped")
			}
		}
		if v.Kind == "placement" && value(v.AssetType) == "pdu" {
			t.Fatal("invented positive-U placement")
		}
	}
	if count != 1 || r.Solutions[0].DeviceCount != 2 {
		t.Fatal("PDU missing or duplicated", count, r.Solutions[0])
	}
}
