package cmdb

import (
	"testing"

	"github.com/google/uuid"
)

func TestRackSpatial(t *testing.T) {
	mm := float32(600)
	in := rackSpatialInput{FactState: "planned", WidthMM: &mm, Engineering: map[string]string{
		"location.planning_coordinate_basis": "kickoff_room_layout",
		"location.planning_layout_id":        "2b4fbaba-a46c-4337-af26-ff207b4fb220",
		"location.planning_x_m":              "0", "location.planning_y_m": "1.25",
		"location.planning_facing": "negative_y", "location.room_width_m": "10",
	}}
	got := rackSpatial(in)
	if got.XM == nil || *got.XM != 0 || got.YM == nil || *got.YM != 1.25 || got.WidthM == nil || *got.WidthM != .6 || got.FactState != "planned" || got.Facing == nil || *got.Facing != "negative_y" {
		t.Fatalf("incorrect spatial projection: %+v", got)
	}
	in.Engineering["location.planning_y_m"] = "NaN"
	if rackSpatial(in).YM != nil {
		t.Fatal("non-finite coordinate exposed")
	}
	in.Engineering["location.planning_coordinate_basis"] = "unknown"
	if got := rackSpatial(in); got.LayoutId != nil || got.XM != nil || got.WidthM == nil {
		t.Fatal("unknown frame inferred, or known geometry discarded")
	}
	delete(in.Engineering, "location.planning_coordinate_basis")
	if rackSpatial(in).XM != nil {
		t.Fatal("missing coordinate invented")
	}
}

func TestRackSpatialWorkbookGrid(t *testing.T) {
	grid := &rackWorkbookGrid{SourceRevision: uuid.New(), Engineering: map[string]string{
		"location.grid_column": "14", "location.grid_row": "10", "location.grid_metres_per_cell": "0.6",
	}}
	in := rackSpatialInput{FactState: "planned", NVL72Grid: grid}
	got := rackSpatial(in)
	if got.LayoutId == nil || got.XM == nil || got.YM == nil ||
		*got.XM != 7.8 || *got.YM != 5.4 || got.Facing != nil || got.WidthM != nil {
		t.Fatalf("wrong workbook projection: %+v", got)
	}
	in.FactState = "observed"
	if rackSpatial(in).LayoutId != nil {
		t.Fatal("exposed a workbook grid as observed")
	}
}
