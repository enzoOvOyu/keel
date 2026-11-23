package kickoff

import (
	"fmt"
	"math"
	"net/http"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/roomdrawing"
	c "keel/services/api/internal/kickoffclient"
)

func (s *Service) applyRoomDrawing(w http.ResponseWriter, r *http.Request) error {
	drawing, err := s.roomDrawingAccess(r)
	if err != nil {
		return err
	}
	var in c.KickoffRoomDrawingApply
	if err = iam.Decode(r, &in); err != nil {
		return err
	}
	if drawing.response.Status != "succeeded" {
		return failure("ROOM_DRAWING_PENDING")
	}
	if in.Page < 1 || in.Page > drawing.state.Finished {
		return iam.Missing
	}
	store, err := s.Store(r.Context())
	if err != nil {
		return err
	}
	p, err := readDrawingPage(r.Context(), store, drawing.key, in.Page)
	if err != nil {
		return err
	}
	var model cm.CmdbModelRevision
	if in.ModelRevisionId != nil {
		reader, ok := s.CMDB.(importModelTemplates)
		if !ok {
			return iam.Unavailable
		}
		models, err := reader.ImportModelTemplates(r.Context(), *iam.Current(r), []uuid.UUID{*in.ModelRevisionId})
		if err != nil {
			return err
		}
		var found bool
		model, found = models[*in.ModelRevisionId]
		if !found || model.Specification.Infrastructure == nil || model.Specification.Infrastructure.RackHeightU == nil {
			return planningError("ROOM_MODEL_UNAVAILABLE", "请选择有 U 容量的已发布机柜型号 / Select a published cabinet with a rack height")
		}
	}
	out, err := drawingRoomInput(drawing.response.SourceDocumentId, p, in, model)
	if err != nil {
		return err
	}
	iam.JSON(w, http.StatusOK, out)
	return nil
}

func drawingRoomInput(source uuid.UUID, p c.KickoffDrawingPage, in c.KickoffRoomDrawingApply, model cm.CmdbModelRevision) (c.KickoffPlanningMapped, error) {
	out := c.KickoffPlanningMapped{
		SourceDocumentId: source, Resources: []c.KickoffInteractiveRackResource{},
		DeviceGroups: []c.KickoffInteractiveDeviceGroup{}, PathSegments: []c.KickoffPlanningPath{}, Issues: []c.KickoffPlanningIssue{},
	}
	name := strings.TrimSpace(in.RoomName)
	if name == "" || len([]rune(name)) > 120 {
		return out, planningError("ROOM_DRAWING_NAME_REQUIRED", "请输入机房名称 / Enter a room name")
	}
	scale := p.Scale
	if m := in.Calibration; m != nil {
		inside := func(a c.KickoffDrawingPoint) bool { return a.X >= 0 && a.X <= p.Width && a.Y >= 0 && a.Y <= p.Height }
		distance := math.Hypot(m.B.X-m.A.X, m.B.Y-m.A.Y)
		if !inside(m.A) || !inside(m.B) || distance < 1 || m.DistanceM <= 0 {
			return out, planningError("ROOM_DRAWING_CALIBRATION_INVALID", "请在图上选两个不同的点并填写距离 / Pick two distinct points and enter their distance")
		}
		scale = &c.KickoffDrawingScale{Basis: "manual", MetersPerPoint: m.DistanceM / distance, Calibration: m}
	}
	excluded := map[string]bool{}
	for _, k := range deref(in.ExcludedRackKeys) {
		excluded[k] = true
	}
	labels := deref(in.RackLabels)
	for _, room := range p.Rooms {
		if room.Key != in.RoomKey {
			continue
		}
		spec := c.KickoffRoomLayoutSpecification{
			LayoutId: uuid.NewSHA1(source, []byte(room.Key)), Room: name, Site: in.Site, ModelRevisionId: in.ModelRevisionId,
			RowCounts: []int{}, FirstRowFacing: "positive_y",
			Drawing: &c.KickoffDrawingLayoutSource{
				SourceDocumentId: source, Page: p.Page, RoomKey: room.Key, Scale: scale,
				Placements: []c.KickoffDrawingPlacement{}, RowClearances: room.RowClearances, SpatialFeatures: room.SpatialFeatures,
			},
		}
		rowNames := []string{}
		used := map[string]bool{}
		var power drawingPowerLimits
		if roomdrawing.DrawingDiscipline(p) != "hvac" {
			power = drawingRackPowerLimits(deref(p.Power), room)
		}
		for _, row := range room.Rows {
			count := 0
			for position, cabinet := range row.Racks {
				if excluded[cabinet.Key] || !usableDrawingRack(cabinet) {
					continue
				}
				label, adjusted := labels[cabinet.Key]
				if !adjusted {
					label = deref(cabinet.Label)
				}
				label = strings.TrimSpace(label)
				if label == "" {
					label = fmt.Sprintf("%02d", position+1)
				}
				if len([]rune(label)) > 60 {
					return out, planningError("ROOM_DRAWING_LABEL_INVALID", "柜号最长 60 个字符 / Rack marks may contain up to 60 characters")
				}
				key := name + "-" + row.Key + "-" + label
				if used[strings.ToUpper(key)] {
					key = fmt.Sprintf("%s (%d)", key, position+1)
				}
				used[strings.ToUpper(key)] = true
				resource := c.KickoffInteractiveRackResource{
					ResourceKey: key, Room: &name, Row: &row.Key, RowOrder: refValue(position + 1),
					DisplayName: &key,
					Site:        in.Site, ModelRevisionId: in.ModelRevisionId,
					AvailablePowerW: power.wattsFor(cabinet.Key),
				}
				resource.AvailableU = []struct {
					Height float32 `json:"height"`
					Start  float32 `json:"start"`
				}{}
				if infra := model.Specification.Infrastructure; infra != nil && infra.RackHeightU != nil {
					resource.AvailableU = append(resource.AvailableU, struct {
						Height float32 `json:"height"`
						Start  float32 `json:"start"`
					}{float32(*infra.RackHeightU), 1})
				}
				out.Resources = append(out.Resources, resource)
				box := roomdrawing.PlanBox(room, cabinet.Box)
				if cabinet.PlanBox != nil {
					box = *cabinet.PlanBox
				}
				spec.Drawing.Placements = append(spec.Drawing.Placements, c.KickoffDrawingPlacement{ResourceKey: key, SourceRackKey: &cabinet.Key, SourceBox: cabinet.Box, Box: box})
				count++
			}
			if count > 0 {
				spec.RowCounts = append(spec.RowCounts, count)
				rowNames = append(rowNames, row.Key)
			}
		}
		if len(out.Resources) == 0 {
			return out, planningError("ROOM_DRAWING_EMPTY_SELECTION", "至少保留一个柜位 / Keep at least one rack position")
		}
		spec.RowNames = &rowNames
		out.RoomLayouts = &[]c.KickoffRoomLayoutSpecification{spec}
		return out, nil
	}
	return out, iam.Missing
}

func refValue[T any](v T) *T { return &v }

func usableDrawingRack(rack c.KickoffDrawingRack) bool {
	kind := deref(rack.Kind)
	return kind != "reserved_space" && kind != "mechanical_equipment"
}

type drawingPowerLimit struct {
	fact     c.KickoffDrawingPower
	watts    float32
	conflict bool
}

type drawingPowerLimits map[string]drawingPowerLimit

func drawingRackPowerLimits(facts []c.KickoffDrawingPower, room c.KickoffDrawingRoom) drawingPowerLimits {
	if len(facts) == 0 {
		return nil
	}
	racks := map[string]bool{}
	for _, row := range room.Rows {
		for _, rack := range row.Racks {
			if usableDrawingRack(rack) {
				racks[rack.Key] = true
			}
		}
	}
	if len(racks) == 0 {
		return nil
	}
	limits := drawingPowerLimits{}
	for _, p := range facts {
		if p.Kind != "rack_power_limit" || deref(p.RoomKey) != room.Key {
			continue
		}
		key := ""
		switch deref(p.Scope) {
		case "specific_rack":
			key = deref(p.RackKey)
			if !racks[key] {
				continue
			}
		case "each_rack_in_room":
		default:
			continue
		}
		multiplier := map[c.KickoffDrawingPowerUnit]float64{"W": 1, "kW": 1e3, "MW": 1e6}[p.Unit]
		if multiplier == 0 || p.Value <= 0 {
			continue
		}
		watts := float32(p.Value * multiplier)
		if prior, ok := limits[key]; ok {
			prior.conflict = prior.conflict || prior.watts != watts
			limits[key] = prior
		} else {
			limits[key] = drawingPowerLimit{fact: p, watts: watts}
		}
	}
	return limits
}

func (limits drawingPowerLimits) forRack(key string) drawingPowerLimit {
	l, ok := limits[key]
	if !ok {
		l = limits[""]
	}
	return l
}

func (limits drawingPowerLimits) wattsFor(key string) *float32 {
	l := limits.forRack(key)
	if l.watts <= 0 || l.conflict {
		return nil
	}
	return &l.watts
}

func drawingPlanningResult(page c.KickoffDrawingPage) c.KickoffDrawingPage {
	if roomdrawing.DrawingDiscipline(page) == "hvac" {
		kind := c.KickoffDrawingPageDiscipline("hvac")
		page.Discipline = &kind
		page.Power, page.Annotations, page.Associations = nil, nil, nil
		return page
	}
	var power []c.KickoffDrawingPower
	used := map[string]bool{}
	for _, room := range page.Rooms {
		limits := drawingRackPowerLimits(deref(page.Power), room)
		for _, row := range room.Rows {
			for _, rack := range row.Racks {
				limit := limits.forRack(rack.Key)
				if usableDrawingRack(rack) && limit.watts > 0 && !limit.conflict && !used[limit.fact.Key] {
					power = append(power, limit.fact)
					used[limit.fact.Key] = true
				}
			}
		}
	}
	annotations, associations := deref(page.Annotations), deref(page.Associations)
	page.Power, page.Annotations, page.Associations = nil, nil, nil
	if len(power) == 0 {
		return page
	}

	// 原始识别证据留在任务产物。规划结果只带可用机柜供电及对应证据。
	page.Power = &power
	evidence := map[string]bool{}
	for _, limit := range power {
		evidence[limit.Key] = true
		for _, key := range deref(limit.EvidenceKeys) {
			evidence[key] = true
		}
	}
	var links []c.KickoffDrawingAssociation
	for _, link := range associations {
		if evidence[link.FromKey] {
			links = append(links, link)
		}
	}
	for _, link := range links {
		evidence[link.ToKey] = true
	}
	var known []c.KickoffDrawingAnnotation
	for _, annotation := range annotations {
		switch annotation.Kind {
		case "title", "drawing_number", "revision", "drawing_reference":
			known = append(known, annotation)
		default:
			if evidence[annotation.Key] {
				known = append(known, annotation)
			}
		}
	}
	if len(known) > 0 {
		page.Annotations = &known
	}
	if len(links) > 0 {
		page.Associations = &links
	}
	return page
}
