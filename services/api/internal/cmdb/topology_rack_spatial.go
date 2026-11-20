package cmdb

import (
	"github.com/google/uuid"
	api "keel/services/api/internal/platform/httpapi"
	"math"
	"strconv"
)

type rackSpatialInput struct {
	Engineering map[string]string `json:"engineering"`
	FactState   string            `json:"fact_state"`
	WidthMM     *float32          `json:"width_mm"`
	DepthMM     *float32          `json:"depth_mm"`
	HeightMM    *float32          `json:"height_mm"`
	NVL72Grid   *rackWorkbookGrid `json:"nvl72_grid"`
}

type rackWorkbookGrid struct {
	Engineering    map[string]string `json:"engineering"`
	SourceRevision uuid.UUID         `json:"source_revision"`
}

// 空值保留未知；零坐标是有效原点。只解释已定义单位和原点的生产者坐标。
func rackSpatial(in rackSpatialInput) *api.TopologyRackSpatial {
	out := &api.TopologyRackSpatial{FactState: api.CmdbFactState(in.FactState)}
	text := func(key string) *string {
		v := in.Engineering["location."+key]
		if v == "" {
			return nil
		}
		return &v
	}
	number := func(key string, positive bool) *float32 {
		v, e := strconv.ParseFloat(in.Engineering["location."+key], 32)
		if e != nil || math.IsNaN(v) || math.IsInf(v, 0) || (positive && v <= 0) {
			return nil
		}
		n := float32(v)
		return &n
	}
	metres := func(mm *float32) *float32 {
		if mm == nil || *mm <= 0 {
			return nil
		}
		v := *mm / 1000
		return &v
	}
	out.Site = text("site")
	out.Room = text("room")
	out.Row = text("row")
	out.WidthM = metres(in.WidthMM)
	out.DepthM = metres(in.DepthMM)
	out.HeightM = metres(in.HeightMM)
	if in.Engineering["location.planning_coordinate_basis"] == "kickoff_room_layout" {
		if id, e := uuid.Parse(in.Engineering["location.planning_layout_id"]); e == nil && id != uuid.Nil {
			out.LayoutId = &id
			basis := api.TopologyRackSpatialCoordinateBasis("kickoff_room_layout")
			out.CoordinateBasis = &basis
			out.XM = number("planning_x_m", false)
			out.YM = number("planning_y_m", false)
			out.RoomWidthM = number("room_width_m", true)
			out.RoomDepthM = number("room_depth_m", true)
			if f := in.Engineering["location.planning_facing"]; f == "positive_y" || f == "negative_y" {
				v := api.TopologyRackSpatialFacing(f)
				out.Facing = &v
			}
		}
	} else if in.FactState == "planned" && in.NVL72Grid != nil {
		in.NVL72Grid.apply(out)
	}
	return out
}

func (g rackWorkbookGrid) apply(out *api.TopologyRackSpatial) {
	col, colErr := strconv.Atoi(g.Engineering["location.grid_column"])
	row, rowErr := strconv.Atoi(g.Engineering["location.grid_row"])
	metres, scaleErr := strconv.ParseFloat(g.Engineering["location.grid_metres_per_cell"], 32)
	if g.SourceRevision == uuid.Nil || colErr != nil || rowErr != nil || scaleErr != nil ||
		col < 1 || row < 1 || metres <= 0 || math.IsNaN(metres) || math.IsInf(metres, 0) {
		return
	}
	// 工作簿坐标以 A1 为原点；格距只定位机柜所在格，不提供实体外形或朝向。
	x, y := float32(float64(col-1)*metres), float32(float64(row-1)*metres)
	basis := api.TopologyRackSpatialCoordinateBasis("kickoff_room_layout")
	id := uuid.NewSHA1(g.SourceRevision, []byte("kickoff-workbook-rack-grid"))
	out.CoordinateBasis, out.LayoutId, out.XM, out.YM = &basis, &id, &x, &y
}
