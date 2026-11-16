package cmdb

import "testing"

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
