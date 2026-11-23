package roomdrawing

import (
	"os"
	"strings"
	"testing"

	c "keel/services/api/internal/kickoffclient"
)

func TestVectorRowsKeepGapsAndSeparateRegions(t *testing.T) {
	svg := `<svg viewBox="0 0 800 600"><defs><clipPath><path d="M 0 0 L 10 0 L 10 20 L 0 20 Z"/></clipPath></defs>
	<g transform="matrix(0,1,-1,0,80,10)"><path d="M 0 0 L 10 0 L 10 20 L 0 20 Z
	M 10 0 L 20 0 L 20 20 L 10 20 Z M 28 0 L 38 0 L 38 20 L 28 20 Z
	M 150 0 L 160 0 L 160 20 L 150 20 Z M 160 0 L 170 0 L 170 20 L 160 20 Z M 170 0 L 180 0 L 180 20 L 170 20 Z"/></g></svg>`
	g, err := readVectors(strings.NewReader(svg))
	if err != nil {
		t.Fatal(err)
	}
	rooms := groupRooms(g.cabinetRows(.06))
	if len(g.boxes) != 6 || len(rooms) != 2 || len(rooms[0][0].racks) != 3 {
		t.Fatalf("boxes/rooms = %d/%d, wanted 6/2", len(g.boxes), len(rooms))
	}
	r := rooms[0][0].racks
	if r[2].Y-(r[1].Y+r[1].Height) != 8 || r[0].X != 60 {
		t.Fatalf("rotation or gap lost: %+v", r)
	}
}

func TestScaleRequiresMatchingDrawnDimensions(t *testing.T) {
	g := geometry{axes: []segment{
		{point{X: 10, Y: 5}, point{X: 10, Y: 55}},
		{point{X: 110, Y: 5}, point{X: 110, Y: 55}},
		{point{X: 250, Y: 5}, point{X: 250, Y: 55}},
	}}
	w := []word{{text: "1:150"}, {text: "5292", box: box{X: 55, Y: 38, Width: 10, Height: 6}}, {text: "7410", box: box{X: 175, Y: 38, Width: 10, Height: 6}}}
	if s := checkedScale(g, w[:2]); s != nil {
		t.Fatalf("one dimension must not certify the printed scale: %+v", s)
	}
	if s := checkedScale(g, w); s == nil || s.MetersPerPoint < .052 || s.MetersPerPoint > .054 {
		t.Fatalf("expected calibrated scale, got %+v", s)
	}
}

func TestRoomDrawingSample(t *testing.T) {
	pdf := os.Getenv("KEEL_TEST_ROOM_DRAWING")
	if pdf == "" {
		t.Skip("set KEEL_TEST_ROOM_DRAWING to a CAD-exported PDF")
	}
	n, err := PageCount(t.Context(), pdf)
	if err != nil || n < 1 {
		t.Fatalf("read pages: %d %v", n, err)
	}
	p, err := Extract(t.Context(), pdf, 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("pages=%d page=%dx%d scale=%+v preview=%d", n, int(p.Result.Width), int(p.Result.Height), p.Result.Scale, len(p.Preview))
	types := map[string]int{}
	if p.Result.Power != nil {
		for _, power := range *p.Result.Power {
			types[string(power.Kind)]++
		}
	}
	t.Logf("power annotations=%v", types)
	for _, room := range p.Result.Rooms {
		racks, labels, exclusions := 0, 0, 0
		for _, row := range room.Rows {
			racks += len(row.Racks)
			for _, rack := range row.Racks {
				if rack.Label != nil {
					labels++
				}
				if rack.Kind != nil && (*rack.Kind == "mechanical_equipment" || *rack.Kind == "reserved_space") {
					exclusions++
				}
			}
		}
		t.Logf("%s rows=%d positions=%d marks=%d layoutClearances=%d exclusions=%d", room.Name, len(room.Rows), racks, labels, len(*room.RowClearances), exclusions)
	}
	if len(p.Result.Rooms) == 0 || len(p.Preview) == 0 {
		t.Fatal("no rack candidates or PDF preview")
	}
}

func TestMVACPlansJoinEnclosureEvidenceAndInferRackFronts(t *testing.T) {
	room := c.KickoffDrawingRoom{
		Key: "hall", RowAxis: "x", Box: box{Width: 120, Height: 100},
		Rows: []c.KickoffDrawingRow{{Key: "A"}, {Key: "B"}, {Key: "C"}, {Key: "D"}},
		RowClearances: &[]c.KickoffDrawingClearance{
			{RowA: "A", RowB: "B", Box: box{Y: 12, Width: 120, Height: 12}},
			{RowA: "B", RowB: "C", Box: box{Y: 36, Width: 120, Height: 16}},
			{RowA: "C", RowB: "D", Box: box{Y: 64, Width: 120, Height: 12}},
		},
	}
	var g geometry
	for _, y := range []float64{12, 64} {
		for x := 0.; x <= 120; x += 6 {
			g.layoutEdges = append(g.layoutEdges,
				segment{point{X: x, Y: y}, point{X: x, Y: y + 6}},
				segment{point{X: x, Y: y + 6}, point{X: x, Y: y + 12}},
			)
		}
	}
	annotations := []Evidence{
		{ID: "note", Text: "DOOR FOR HOT AISLE CONTAINMENT", Box: box{X: -30, Y: 19, Width: 24, Height: 6}},
		{ID: "rating", Text: "CRAH 210kW", Box: box{X: 40, Y: 44, Width: 15, Height: 5}},
	}
	recognizeRoomSpace(g, &room, annotations)
	gaps := *room.RowClearances
	if room.SpatialFeatures == nil || len(*room.SpatialFeatures) != 2 ||
		gaps[0].Kind == nil || *gaps[0].Kind != "hot" ||
		gaps[1].Kind == nil || *gaps[1].Kind != "cold" ||
		room.Rows[0].Facing == nil || *room.Rows[0].Facing != "negative_y" ||
		room.Rows[1].Facing == nil || *room.Rows[1].Facing != "positive_y" {
		t.Fatalf("incomplete aisle and orientation model: %+v", room)
	}
	page := Page{
		Result:   c.KickoffDrawingPage{Discipline: sheetDiscipline([]word{{text: "MVAC LAYOUT PLAN FOR G/F"}})},
		Evidence: annotations,
	}
	collectReferences(g, &page)
	if DrawingDiscipline(page.Result) != "hvac" || page.Result.Power != nil {
		t.Fatalf("MVAC should produce layout facts only: %+v", page.Result)
	}
}

func TestDrawingPowerKeepsExplicitRackScopeAndCoolingSeparate(t *testing.T) {
	r := c.KickoffDrawingRoom{Key: "hall", Box: box{X: 100, Y: 100, Width: 200, Height: 120},
		Rows: []c.KickoffDrawingRow{{Key: "R01", Racks: []c.KickoffDrawingRack{{Key: "R01-1", Box: box{X: 100, Y: 100, Width: 20, Height: 20}}}}}}
	ev := []Evidence{
		{ID: "cool", Text: "CRAH", Box: box{X: 150, Y: 110, Width: 20, Height: 5}},
		{ID: "value", Text: "210 kW", Box: box{X: 150, Y: 118, Width: 20, Height: 5}},
		{ID: "supply", Text: "Available power limit per rack 12.5 kW", Box: box{X: 150, Y: 155, Width: 60, Height: 5}},
		{ID: "panel", Text: "UPS 800 kVA", Box: box{X: 150, Y: 175, Width: 30, Height: 5}},
		{ID: "design", Text: "Rack design load 18 kW / rack", Box: box{X: 150, Y: 190, Width: 40, Height: 5}},
	}
	results := drawingPower(1, ev, &referenceSet{byKey: map[string]int{}})
	for i := range results {
		assignPowerScope(&results[i], []c.KickoffDrawingRoom{r}, nil)
	}
	if len(results) != 4 || results[0].Kind != "cooling_capacity" || results[1].Kind != "rack_power_limit" || *results[1].Scope != "each_rack_in_room" || results[1].Value != 12.5 || results[2].Unit != "kVA" || results[3].Kind != "rack_design_load" {
		t.Fatalf("unexpected capacities: %+v", results)
	}
}

func TestDrawingJoinsRackPowerByEquipmentScheduleRow(t *testing.T) {
	at := func(id, text string, x, y, width float64) Evidence {
		return Evidence{ID: id, Text: text, Box: box{X: x, Y: y, Width: width, Height: 5}}
	}
	room := c.KickoffDrawingRoom{Key: "area", Box: box{X: 200, Y: 300, Width: 100, Height: 80},
		Rows: []c.KickoffDrawingRow{{Key: "R01", Racks: []c.KickoffDrawingRack{
			{Key: "a", Label: ref("A01"), Box: box{X: 200, Y: 300, Width: 20, Height: 35}},
			{Key: "b", Label: ref("A02"), Box: box{X: 220, Y: 300, Width: 20, Height: 35}},
		}}}}
	page := Page{Result: c.KickoffDrawingPage{Page: 1, Rooms: []c.KickoffDrawingRoom{room}}, Evidence: []Evidence{
		at("schedule", "Rack load schedule", 20, 10, 100),
		at("id", "Rack ID", 25, 28, 34), at("limit", "Available power (kW)", 95, 28, 80),
		at("a", "A01", 28, 43, 15), at("a-watts", "12.5", 111, 43, 18),
		at("b", "A02", 28, 58, 15), at("b-watts", "9", 113, 58, 8),
		at("unknown", "25 kW", 204, 310, 9),
	}}
	g := geometry{}
	for _, y := range []float64{24, 39, 54, 69} {
		g.axes = append(g.axes, segment{point{X: 20, Y: y}, point{X: 188, Y: y}})
	}
	collectReferences(g, &page)
	facts := *page.Result.Power
	if len(facts) != 3 {
		t.Fatalf("expected two table values and one unknown, got %+v", facts)
	}
	bound := map[string]float64{}
	for _, f := range facts {
		if f.Kind == "rack_power_limit" && *f.Scope == "specific_rack" && f.RackKey != nil {
			bound[*f.RackKey] = f.Value
		}
	}
	if bound["a"] != 12.5 || bound["b"] != 9 {
		t.Fatalf("exact placement did not retain its table value: %v", bound)
	}
	if facts[0].RackKey != nil || facts[0].Kind != "unspecified_capacity" {
		t.Fatalf("unlabelled kW next to A01 claimed a power limit: %+v", facts[0])
	}
}

func ref[T any](v T) *T { return &v }
