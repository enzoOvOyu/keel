package planning

import (
	"math"
	"sort"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

type roomRack struct {
	rowStartX float32
	layout    c.KickoffRoomLayoutSpecification
	drawing   c.KickoffRoomLayoutRack
	preview   c.KickoffRoomLayoutPreview
	barriers  []c.KickoffDrawingBox
}

// Uses the same dimension service as the input canvas, once per room. No name
// parsing, CMDB coordinate writes, or per-cable reconstruction of the floor plan.
func roomGeometry(in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision) (map[string]roomRack, []c.KickoffPlanningIssue) {
	out := map[string]roomRack{}
	issues := []c.KickoffPlanningIssue{}
	for _, layout := range value(in.RoomLayouts) {
		members := []c.KickoffInteractiveRackResource{}
		for _, r := range in.Resources {
			if value(r.Site) == value(layout.Site) && value(r.Room) == layout.Room {
				members = append(members, r)
			}
		}
		if len(members) == 0 {
			continue
		}
		rowRank := map[string]int{}
		for n, name := range value(layout.RowNames) {
			rowRank[name] = n
		}
		if len(rowRank) == 0 {
			for _, r := range members {
				if _, ok := rowRank[value(r.Row)]; !ok {
					rowRank[value(r.Row)] = len(rowRank)
				}
			}
		}
		sort.SliceStable(members, func(i, j int) bool {
			if value(members[i].Row) != value(members[j].Row) {
				return rowRank[value(members[i].Row)] < rowRank[value(members[j].Row)]
			}
			if value(members[i].RowOrder) != value(members[j].RowOrder) {
				return value(members[i].RowOrder) < value(members[j].RowOrder)
			}
			return members[i].ResourceKey < members[j].ResourceKey
		})
		p, err := BuildRoom(layout, members, models)
		if err != nil {
			issues = append(issues, issue("input", "ROOM_LAYOUT_INVALID", layout.Room, err.Error(), len(members)))
			continue
		}
		issues = append(issues, p.Issues...)
		barriers := roomRouteBarriers(layout)
		var rowStart *float32
		for _, r := range p.Racks {
			if r.XM != nil && (rowStart == nil || *r.XM < *rowStart) {
				rowStart = r.XM
			}
		}
		for _, r := range p.Racks {
			out[r.ResourceKey] = roomRack{rowStartX: value(rowStart), layout: layout, drawing: r, preview: p, barriers: barriers}
		}
	}
	return out, issues
}

// Orthogonal planning routes follow the row and an explicitly selected cross-row
// corridor. Coordinates define a routing envelope, not a measured field cable path.
// Unknown panel position contributes a cabinet envelope instead of an invented anchor.
func roomCableRange(a, b device, ar, br *rack) (float32, float32, string) {
	if ar == nil || br == nil || ar.room == nil || br.room == nil || ar.room.layout.LayoutId != br.room.layout.LayoutId {
		return 0, 0, "unknown"
	}
	ra, rb := ar.room.drawing, br.room.drawing
	l := ar.room.layout
	if value(ra.WidthM) <= 0 || value(rb.WidthM) <= 0 || value(ra.DepthM) <= 0 || value(rb.DepthM) <= 0 || ra.XM == nil || rb.XM == nil || ra.YM == nil || rb.YM == nil || a.start < 1 || b.start < 1 || a.height <= 0 || b.height <= 0 {
		return 0, 0, "unknown"
	}
	ax, bx := *ra.XM+value(ra.WidthM)/2, *rb.XM+value(rb.WidthM)/2
	rowY := func(r c.KickoffRoomLayoutRack, d device) float32 {
		y := value(r.YM)
		depth := value(r.DepthM)
		if r.Facing == "unknown" {
			return y + depth/2
		}
		if d.face == "front" {
			if r.Facing == "positive_y" {
				return y + depth
			}
			return y
		}
		if d.face == "rear" {
			if r.Facing == "negative_y" {
				return y + depth
			}
			return y
		}
		return y + depth/2
	}
	ay, by := rowY(ra, a), rowY(rb, b)
	horizontal := float32(math.Abs(float64(ax - bx)))
	route := []roomRoutePoint{{ax, ay}, {bx, ay}, {bx, by}}
	if ra.RowIndex != rb.RowIndex {
		if (value(l.CrossRowAt) != "row_start" && value(l.CrossRowAt) != "row_end") || value(l.RoutingKind) == "" || value(l.RoutingKind) == "unknown" {
			return 0, 0, "unknown"
		}
		if !ar.room.preview.GeometryComplete {
			return 0, 0, "unknown"
		}
		cross := ar.room.rowStartX
		if value(l.CrossRowAt) == "row_end" {
			cross = value(ar.room.preview.ExtentWidthM)
		}
		horizontal = float32(math.Abs(float64(ax-cross)) + math.Abs(float64(bx-cross)) + math.Abs(float64(ay-by)))
		route = []roomRoutePoint{{ax, ay}, {cross, ay}, {cross, by}, {bx, by}}
	} else {
		horizontal += float32(math.Abs(float64(ay - by)))
	}
	if routeCrossesBarrier(route, ar.room.barriers) {
		return 0, 0, "unknown"
	}
	const unit = float32(.04445)
	vertical := func(d device, r *rack) (float32, float32, bool) {
		lo, hi := (d.start-1)*unit, (d.start-1+d.height)*unit
		switch value(l.RoutingKind) {
		case "overhead":
			if l.RoutingOffsetM == nil {
				return 0, 0, false
			}
			h := *l.RoutingOffsetM
			return max(0, max(lo-h, h-hi)), max(float32(math.Abs(float64(lo-h))), float32(math.Abs(float64(hi-h)))), true
		case "underfloor":
			if l.RoutingOffsetM == nil {
				return 0, 0, false
			}
			return lo + *l.RoutingOffsetM, hi + *l.RoutingOffsetM, true
		default:
			// A same-row estimate without a tray height retains the cabinet exit alternatives.
			if r.heightU <= 0 {
				return 0, 0, false
			}
			top := r.heightU * unit
			if value(r.input.CableExit) == "bottom" {
				return lo, hi, true
			}
			if value(r.input.CableExit) == "top" {
				return max(0, top-hi), max(0, top-lo), true
			}
			return min(lo, max(0, top-hi)), max(hi, max(0, top-lo)), true
		}
	}
	amin, amax, ok := vertical(a, ar)
	bmin, bmax, bok := vertical(b, br)
	if !ok || !bok {
		return 0, 0, "unknown"
	}
	// Unknown lateral port anchors may lie anywhere within each cabinet footprint.
	envelope := value(ra.DepthM) + value(rb.DepthM) + (value(ra.WidthM)+value(rb.WidthM))/2
	return max(0, horizontal-envelope) + amin + bmin, horizontal + envelope + amax + bmax, "planning_room_orthogonal_envelope"
}

func roomRouteBarriers(layout c.KickoffRoomLayoutSpecification) []c.KickoffDrawingBox {
	if layout.Drawing == nil || layout.Drawing.Scale == nil {
		return nil
	}
	scale := layout.Drawing.Scale.MetersPerPoint
	var out []c.KickoffDrawingBox
	for _, f := range value(layout.Drawing.SpatialFeatures) {
		if f.Kind == "partition" || f.Kind == "aisle_containment" {
			b := f.Box
			out = append(out, c.KickoffDrawingBox{X: b.X * scale, Y: b.Y * scale, Width: b.Width * scale, Height: b.Height * scale})
		}
	}
	return out
}

type roomRoutePoint struct{ x, y float32 }

func routeCrossesBarrier(route []roomRoutePoint, barriers []c.KickoffDrawingBox) bool {
	const tolerance = .015
	for i := 1; i < len(route); i++ {
		a, b := route[i-1], route[i]
		if a == b {
			continue
		}
		for _, barrier := range barriers {
			if float64(max(a.x, b.x)) >= barrier.X-tolerance && float64(min(a.x, b.x)) <= barrier.X+barrier.Width+tolerance &&
				float64(max(a.y, b.y)) >= barrier.Y-tolerance && float64(min(a.y, b.y)) <= barrier.Y+barrier.Height+tolerance {
				return true
			}
		}
	}
	return false
}
