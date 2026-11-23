package planning

import (
	"fmt"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/roomdrawing"
	c "keel/services/api/internal/kickoffclient"
)

func buildDrawingRoom(spec c.KickoffRoomLayoutSpecification, resources []c.KickoffInteractiveRackResource, models map[uuid.UUID]cm.CmdbModelRevision) (c.KickoffRoomLayoutPreview, error) {
	out := c.KickoffRoomLayoutPreview{Specification: spec, Resources: []c.KickoffInteractiveRackResource{}, Racks: []c.KickoffRoomLayoutRack{}, Aisles: []c.KickoffRoomLayoutAisle{}, Issues: []c.KickoffPlanningIssue{}, RoomFit: "unknown"}
	if spec.LayoutId == uuid.Nil || strings.TrimSpace(spec.Room) == "" || spec.Drawing.SourceDocumentId == uuid.Nil || spec.Drawing.Page < 1 {
		return out, fmt.Errorf("施工图机房布局缺少来源 / Drawing layout source is incomplete")
	}
	positions := make(map[string]c.KickoffDrawingBox, len(spec.Drawing.Placements))
	for _, p := range spec.Drawing.Placements {
		if _, exists := positions[p.ResourceKey]; exists || p.ResourceKey == "" || p.Box.Width <= 0 || p.Box.Height <= 0 {
			return out, fmt.Errorf("施工图柜位重复或尺寸无效 / Duplicate or invalid drawing position")
		}
		positions[p.ResourceKey] = p.Box
	}
	rows := map[string]int{}
	for i, row := range value(spec.RowNames) {
		rows[row] = i
	}
	facings := roomdrawing.RowFacings(value(spec.Drawing.RowClearances))
	var scale float64
	if spec.Drawing.Scale != nil {
		scale = spec.Drawing.Scale.MetersPerPoint
	}
	var w, h float32
	missing := 0
	for _, r := range resources {
		r.Site, r.Room = spec.Site, &spec.Room
		b, ok := positions[r.ResourceKey]
		if !ok {
			missing++
			out.Resources = append(out.Resources, r)
			continue
		}
		newBinding := r.ModelRevisionId == nil && spec.ModelRevisionId != nil
		if newBinding {
			r.ModelRevisionId = spec.ModelRevisionId
		}
		slot := max(0, value(r.RowOrder)-1)
		facing := c.KickoffRoomLayoutRackFacing(facings[value(r.Row)])
		if facing == "" {
			facing = "unknown"
		}
		d := c.KickoffRoomLayoutRack{ResourceKey: r.ResourceKey, RowIndex: rows[value(r.Row)], SlotIndex: slot, Facing: facing, DrawingBox: ptr(b), ModelRevisionId: r.ModelRevisionId}
		if m := models[value(r.ModelRevisionId)]; m.Specification.Infrastructure != nil {
			d.HeightU = m.Specification.Infrastructure.RackHeightU
			if newBinding && r.RackCiId == nil && r.AvailabilityBasis == nil && value(d.HeightU) > 0 && len(r.AvailableU) == 0 && len(value(r.OccupiedU)) == 0 {
				r.AvailableU = append(r.AvailableU, struct {
					Height float32 `json:"height"`
					Start  float32 `json:"start"`
				}{float32(*d.HeightU), 1})
			}
		}
		if scale > 0 {
			d.XM, d.YM = ptr(float32(max(0, b.X)*scale)), ptr(float32(max(0, b.Y)*scale))
			d.WidthM, d.DepthM = ptr(float32(b.Width*scale)), ptr(float32(b.Height*scale))
			w, h = max(w, *d.XM+*d.WidthM), max(h, *d.YM+*d.DepthM)
		}
		out.Racks = append(out.Racks, d)
		out.Resources = append(out.Resources, r)
	}
	out.GeometryComplete = scale > 0 && len(out.Racks) > 0 && missing == 0
	for _, gap := range value(spec.Drawing.RowClearances) {
		a, haveA := rows[gap.RowA]
		b, haveB := rows[gap.RowB]
		if !haveA || !haveB || gap.Kind == nil {
			continue
		}
		aisle := c.KickoffRoomLayoutAisle{RowA: a, RowB: b, Kind: c.KickoffRoomLayoutAisleKind(*gap.Kind)}
		if scale > 0 {
			aisle.YM, aisle.ClearanceM = ptr(float32(gap.Box.Y*scale)), ptr(float32(gap.Box.Height*scale))
		}
		out.Aisles = append(out.Aisles, aisle)
	}
	if scale > 0 && len(out.Racks) > 0 {
		out.ExtentWidthM, out.ExtentDepthM = ptr(w), ptr(h)
	}
	if scale <= 0 {
		out.Issues = append(out.Issues, issue("input", "ROOM_DRAWING_SCALE_UNKNOWN", spec.Room, "图纸比例未校准，柜位仅供预览 / Uncalibrated drawing positions are schematic", 1))
	}
	if missing > 0 {
		out.Issues = append(out.Issues, issue("input", "ROOM_DRAWING_POSITION_UNKNOWN", spec.Room, "部分机柜没有图纸柜位 / Some racks have no drawing position", missing))
	}
	return out, nil
}
