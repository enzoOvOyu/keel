package kickoff

import (
	"testing"

	c "keel/services/api/internal/kickoffclient"
)

func TestDrawingPlanningResultOnlyIncludesUsableRackPower(t *testing.T) {
	room := c.KickoffDrawingRoom{
		Key: "hall",
		Rows: []c.KickoffDrawingRow{{Racks: []c.KickoffDrawingRack{
			{Key: "rack-1"},
			{Key: "rack-2"},
			{Key: "mechanical", Kind: refValue(c.KickoffDrawingRackKind("mechanical_equipment"))},
		}}},
	}
	reading := func(key, roomKey, rackKey string, kind c.KickoffDrawingPowerKind, unit c.KickoffDrawingPowerUnit, value float64) c.KickoffDrawingPower {
		return c.KickoffDrawingPower{
			Key: key, Kind: kind, Unit: unit, Value: value,
			RoomKey: refValue(roomKey), RackKey: refValue(rackKey),
			Scope: refValue(c.KickoffDrawingPowerScope("specific_rack")),
		}
	}
	facts := []c.KickoffDrawingPower{
		reading("cooling", "hall", "rack-1", "cooling_capacity", "kW", 210),
		reading("design", "hall", "rack-2", "rack_design_load", "kW", 18),
		reading("apparent", "hall", "rack-2", "rack_power_limit", "kVA", 12),
		reading("other", "other-hall", "rack-2", "rack_power_limit", "kW", 20),
		reading("unbound", "hall", "unknown", "rack_power_limit", "kW", 12),
		reading("equipment", "hall", "mechanical", "rack_power_limit", "kW", 12),
	}
	annotations := []c.KickoffDrawingAnnotation{
		{Key: "caption", Kind: "title"},
		{Key: "cooling", Kind: "capacity"},
		{Key: "rack-label", Kind: "schedule_item"},
	}
	raw := c.KickoffDrawingPage{Rooms: []c.KickoffDrawingRoom{room}, Power: &facts, Annotations: &annotations}
	projected := drawingPlanningResult(raw)
	if projected.Power != nil || projected.Annotations != nil || len(projected.Rooms[0].Rows[0].Racks) != 3 {
		t.Fatalf("expected layout only, got %+v", projected)
	}

	confirmed := reading("confirmed", "hall", "rack-1", "rack_power_limit", "kW", 12.5)
	confirmed.EvidenceKeys = &[]string{"rack-label"}
	facts = append(facts, confirmed,
		reading("conflict-a", "hall", "rack-2", "rack_power_limit", "W", 8000),
		reading("conflict-b", "hall", "rack-2", "rack_power_limit", "kW", 9),
	)
	projected = drawingPlanningResult(raw)
	if len(deref(projected.Power)) != 1 || (*projected.Power)[0].Key != "confirmed" {
		t.Fatalf("expected only the confirmed rack supply, got %+v", projected.Power)
	}
	if len(deref(projected.Annotations)) != 2 || len(deref(raw.Annotations)) != 3 {
		t.Fatal("projection must retain the selected evidence and leave the raw job intact")
	}
	limits := drawingRackPowerLimits(facts, room)
	if deref(limits.wattsFor("rack-1")) != 12500 || limits.wattsFor("rack-2") != nil {
		t.Fatal("review and application use the same confirmed rack supply")
	}
}
