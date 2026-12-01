package planning

import (
	"fmt"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

// BuildRoom plans local floor coordinates from explicit row parameters and exact
// catalog geometry. It does not write installation coordinates or infer a cable route.
func BuildRoom(spec c.KickoffRoomLayoutSpecification, existing []c.KickoffInteractiveRackResource, models map[uuid.UUID]cm.CmdbModelRevision) (c.KickoffRoomLayoutPreview, error) {
	return buildRoom(spec, existing, models, false)
}

// PreviewRoom may add proposed racks when an operator expands a manual layout.
// Reading a saved layout for planning continues to use only its saved resources.
func PreviewRoom(spec c.KickoffRoomLayoutSpecification, existing []c.KickoffInteractiveRackResource, models map[uuid.UUID]cm.CmdbModelRevision) (c.KickoffRoomLayoutPreview, error) {
	return buildRoom(spec, existing, models, true)
}

func buildRoom(spec c.KickoffRoomLayoutSpecification, existing []c.KickoffInteractiveRackResource, models map[uuid.UUID]cm.CmdbModelRevision, allowExpansion bool) (c.KickoffRoomLayoutPreview, error) {
	if spec.Drawing != nil {
		return buildDrawingRoom(spec, existing, models)
	}
	out := c.KickoffRoomLayoutPreview{Specification: spec, Resources: []c.KickoffInteractiveRackResource{}, Racks: []c.KickoffRoomLayoutRack{}, Aisles: []c.KickoffRoomLayoutAisle{}, Issues: []c.KickoffPlanningIssue{}, RoomFit: "unknown", GeometryComplete: true}
	if spec.LayoutId == uuid.Nil || strings.TrimSpace(spec.Room) == "" || len(spec.RowCounts) == 0 {
		return out, fmt.Errorf("机房名称和排布数量不能为空 / Room and row counts are required")
	}
	total := 0
	for _, n := range spec.RowCounts {
		if n < 1 {
			return out, fmt.Errorf("每排机柜数必须大于零 / Cabinet count must be positive")
		}
		total += n
	}
	if total > 2000 {
		return out, fmt.Errorf("当前规划最多支持2000个机柜资源 / Planning supports up to 2000 rack resources")
	}
	if len(existing) > total {
		return out, fmt.Errorf("当前有%d个机柜，排布只有%d个位置，请增加每排数量或排数 / Not enough layout positions", len(existing), total)
	}
	for _, n := range []*float32{spec.RackGapM, spec.ColdAisleM, spec.HotAisleM, spec.ServiceAisleM, spec.OffsetXM, spec.OffsetYM} {
		if n != nil && *n < 0 {
			return out, fmt.Errorf("空间间距不能为负数 / Spacing cannot be negative")
		}
	}
	if (spec.RoomWidthM != nil && *spec.RoomWidthM <= 0) || (spec.RoomDepthM != nil && *spec.RoomDepthM <= 0) {
		return out, fmt.Errorf("房间尺寸必须大于零 / Room dimensions must be positive")
	}
	if spec.FirstRowFacing != "positive_y" && spec.FirstRowFacing != "negative_y" {
		return out, fmt.Errorf("机柜朝向无效 / Invalid row facing")
	}
	if len(existing) > 0 && !allowExpansion {
		total = len(existing)
		counts := []int{}
		remaining := total
		for _, n := range spec.RowCounts {
			n = min(n, remaining)
			if n == 0 {
				break
			}
			counts = append(counts, n)
			remaining -= n
		}
		spec.RowCounts = counts
		out.Specification = spec
	}
	items := existing
	var keys map[string]bool
	if total > len(existing) {
		if len(existing) > 0 && spec.ModelRevisionId == nil {
			return out, fmt.Errorf("请选择新增柜位使用的机柜型号 / Select a rack model for the new positions")
		}
		items = roomExpansionSlots(spec, existing, total)
		keys = make(map[string]bool, total)
		for _, rack := range existing {
			keys[rack.ResourceKey] = true
		}
	}
	front := func(row int) string {
		if fs := value(spec.RowFacings); row < len(fs) {
			return string(fs[row])
		}
		positive := spec.FirstRowFacing == "positive_y"
		if spec.Alternating && row%2 == 1 {
			positive = !positive
		}
		if positive {
			return "positive_y"
		}
		return "negative_y"
	}
	next := 0
	y := value(spec.OffsetYM)
	yKnown := true
	maxWidth := float32(0)
	widthKnown := true
	missingGeometry := 0
	for row, count := range spec.RowCounts {
		label := roomRowName(spec, row)
		facing := front(row)
		depth := float32(0)
		depthKnown := true
		first := len(out.Racks)
		x := value(spec.OffsetXM)
		xKnown := true
		for slot := 0; slot < count; slot++ {
			resource := items[next]
			isNew := keys != nil && resource.ResourceKey == ""
			if isNew {
				resource.ResourceKey = newRoomRackKey(spec, label, slot, keys)
				resource.AvailableU = []struct {
					Height float32 `json:"height"`
					Start  float32 `json:"start"`
				}{}
			}
			if resource.ModelRevisionId == nil {
				resource.ModelRevisionId = spec.ModelRevisionId
			}
			model := models[value(resource.ModelRevisionId)]
			resource.Site = spec.Site
			resource.Room = ptr(spec.Room)
			resource.Row = ptr(label)
			resource.RowOrder = ptr(slot + 1)
			rack := c.KickoffRoomLayoutRack{ResourceKey: resource.ResourceKey, RowIndex: row, SlotIndex: slot, Facing: c.KickoffRoomLayoutRackFacing(facing), ModelRevisionId: resource.ModelRevisionId}
			if w := model.Specification.WidthMm; w != nil && *w > 0 {
				rack.WidthM = ptr(*w / 1000)
			}
			if d := model.Specification.DepthMm; d != nil && *d > 0 {
				rack.DepthM = ptr(*d / 1000)
				depth = max(depth, *rack.DepthM)
			} else {
				depthKnown = false
			}
			if infra := model.Specification.Infrastructure; infra != nil {
				rack.HeightU = infra.RackHeightU
			}
			if isNew && value(rack.HeightU) > 0 {
				resource.AvailableU = append(resource.AvailableU, struct {
					Height float32 `json:"height"`
					Start  float32 `json:"start"`
				}{float32(*rack.HeightU), 1})
			}
			if xKnown {
				rack.XM = ptr(x)
			}
			if rack.WidthM == nil || rack.DepthM == nil {
				missingGeometry++
			}
			if rack.WidthM != nil {
				x += *rack.WidthM
			} else {
				xKnown = false
			}
			if slot < count-1 {
				if spec.RackGapM == nil {
					xKnown = false
				} else {
					x += *spec.RackGapM
				}
			}
			out.Resources = append(out.Resources, resource)
			out.Racks = append(out.Racks, rack)
			next++
		}
		if xKnown {
			maxWidth = max(maxWidth, x)
		} else {
			widthKnown = false
		}
		for n := first; n < len(out.Racks); n++ {
			r := &out.Racks[n]
			if yKnown && depthKnown {
				pos := y
				if facing == "positive_y" {
					pos += depth - value(r.DepthM)
				}
				r.YM = ptr(pos)
			}
		}
		if !depthKnown {
			yKnown = false
		}
		y += depth
		if row < len(spec.RowCounts)-1 {
			kind := "service"
			clearance := spec.ServiceAisleM
			if facing == "positive_y" && front(row+1) == "negative_y" {
				kind = "cold"
				clearance = spec.ColdAisleM
			}
			if facing == "negative_y" && front(row+1) == "positive_y" {
				kind = "hot"
				clearance = spec.HotAisleM
			}
			aisle := c.KickoffRoomLayoutAisle{RowA: row, RowB: row + 1, Kind: c.KickoffRoomLayoutAisleKind(kind), ClearanceM: clearance}
			if yKnown {
				aisle.YM = ptr(y)
			}
			out.Aisles = append(out.Aisles, aisle)
			if clearance == nil {
				yKnown = false
			} else {
				y += *clearance
			}
		}
	}
	if widthKnown {
		out.ExtentWidthM = ptr(maxWidth)
	}
	if yKnown {
		out.ExtentDepthM = ptr(y)
	}
	out.GeometryComplete = widthKnown && yKnown && missingGeometry == 0
	if missingGeometry > 0 {
		out.Issues = append(out.Issues, issue("input", "ROOM_MODEL_GEOMETRY_UNKNOWN", spec.Room, "部分型号未登记外宽/外深；可预览排列，未计算精确占地 / Catalog footprint incomplete", missingGeometry))
	}
	if !widthKnown || !yKnown {
		out.Issues = append(out.Issues, issue("input", "ROOM_SPACING_UNKNOWN", spec.Room, "部分柜间或通道净距未填写；空白不是零 / Some clearances are unknown", 1))
	}
	exceeds := (out.ExtentWidthM != nil && spec.RoomWidthM != nil && *out.ExtentWidthM > *spec.RoomWidthM) || (out.ExtentDepthM != nil && spec.RoomDepthM != nil && *out.ExtentDepthM > *spec.RoomDepthM)
	if exceeds {
		out.RoomFit = "exceeds"
		out.Issues = append(out.Issues, issue("input", "ROOM_BOUNDS_EXCEEDED", spec.Room, "当前排布超出已填房间边界，请调整 / Layout exceeds the entered room boundary", 1))
	} else if out.GeometryComplete && spec.RoomWidthM != nil && spec.RoomDepthM != nil {
		out.RoomFit = "fits"
	}
	return out, nil
}

func roomRowName(spec c.KickoffRoomLayoutSpecification, row int) string {
	if names := value(spec.RowNames); row < len(names) && strings.TrimSpace(names[row]) != "" {
		return names[row]
	}
	return rowLabel(row)
}

// 扩柜优先保留已登记的排和柜位。同排插入空柜时，后续排的身份和位置不随列表前移。
func roomExpansionSlots(spec c.KickoffRoomLayoutSpecification, existing []c.KickoffInteractiveRackResource, total int) []c.KickoffInteractiveRackResource {
	items := make([]c.KickoffInteractiveRackResource, total)
	rows := make(map[string][2]int, len(spec.RowCounts))
	offset := 0
	for row, count := range spec.RowCounts {
		rows[roomRowName(spec, row)] = [2]int{offset, count}
		offset += count
	}
	pending := make([]c.KickoffInteractiveRackResource, 0)
	for _, rack := range existing {
		row, ok := rows[value(rack.Row)]
		slot := value(rack.RowOrder)
		if ok && slot > 0 && slot <= row[1] && items[row[0]+slot-1].ResourceKey == "" {
			items[row[0]+slot-1] = rack
		} else {
			pending = append(pending, rack)
		}
	}
	for i := range items {
		if len(pending) == 0 {
			break
		}
		if items[i].ResourceKey == "" {
			items[i], pending = pending[0], pending[1:]
		}
	}
	return items
}

func newRoomRackKey(spec c.KickoffRoomLayoutSpecification, row string, slot int, keys map[string]bool) string {
	prefix := value(spec.RackPrefix)
	if prefix == "" {
		prefix = spec.Room
	}
	base := fmt.Sprintf("%s-%s%02d", prefix, row, slot+1)
	key := base
	for suffix := 2; keys[key]; suffix++ {
		key = fmt.Sprintf("%s (%d)", base, suffix)
	}
	keys[key] = true
	return key
}
func rowLabel(n int) string {
	label := ""
	for n >= 0 {
		label = string(rune('A'+n%26)) + label
		n = n/26 - 1
	}
	return label
}
