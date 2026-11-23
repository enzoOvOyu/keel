package roomdrawing

import (
	"os"
	"strings"
	"testing"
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
	for _, room := range p.Result.Rooms {
		racks, labels := 0, 0
		for _, row := range room.Rows {
			racks += len(row.Racks)
			for _, rack := range row.Racks {
				if rack.Label != nil {
					labels++
				}
			}
		}
		t.Logf("%s box=%+v rows=%d positions=%d marks=%d", room.Name, room.Box, len(room.Rows), racks, labels)
	}
	if len(p.Result.Rooms) == 0 || len(p.Preview) == 0 {
		t.Fatal("no rack candidates or PDF preview")
	}
}
