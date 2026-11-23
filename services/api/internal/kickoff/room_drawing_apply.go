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
			Drawing: &c.KickoffDrawingLayoutSource{SourceDocumentId: source, Page: p.Page, RoomKey: room.Key, Scale: scale, Placements: []c.KickoffDrawingPlacement{}},
		}
		rowNames := []string{}
		used := map[string]bool{}
		power := drawingRackPower(deref(p.Power), room.Key)
		for _, row := range room.Rows {
			count := 0
			for position, cabinet := range row.Racks {
				if excluded[cabinet.Key] || deref(cabinet.Kind) == "reserved_space" || deref(cabinet.Kind) == "mechanical_equipment" {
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
					Site: in.Site, ModelRevisionId: in.ModelRevisionId,
					AvailablePowerW: power(cabinet.Key),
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
				spec.Drawing.Placements = append(spec.Drawing.Placements, c.KickoffDrawingPlacement{ResourceKey: key, SourceBox: cabinet.Box, Box: box})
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

func drawingRackPower(facts []c.KickoffDrawingPower, room string) func(string) *float32 {
	type limit struct {
		watts    float32
		conflict bool
	}
	limits := map[string]limit{}
	for _, p := range facts {
		if p.Kind != "rack_power_limit" || deref(p.RoomKey) != room {
			continue
		}
		key := ""
		switch deref(p.Scope) {
		case "specific_rack":
			key = deref(p.RackKey)
			if key == "" {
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
		existing := limits[key]
		limits[key] = limit{watts, existing.conflict || (existing.watts > 0 && existing.watts != watts)}
	}
	return func(key string) *float32 {
		l, ok := limits[key]
		if !ok {
			l = limits[""]
		}
		if l.watts <= 0 || l.conflict {
			return nil
		}
		return &l.watts
	}
}
