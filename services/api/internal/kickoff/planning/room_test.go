package planning

import (
	"math"
	"testing"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

func roomModel(id uuid.UUID, width, depth float32) cm.CmdbModelRevision {
	return cm.CmdbModelRevision{ModelRevisionId: id, Specification: cm.CmdbModelSpecification{WidthMm: ptr(width * 1000), DepthMm: ptr(depth * 1000), Infrastructure: &cm.CmdbInfrastructureProfile{RackHeightU: ptr(52)}}}
}
func near(a *float32, b float32) bool { return a != nil && math.Abs(float64(*a-b)) < 0.0001 }
func TestRoomLayoutUsesCatalogFootprintAndAisleOrientation(t *testing.T) {
	id := uuid.New()
	models := map[uuid.UUID]cm.CmdbModelRevision{id: roomModel(id, 0.6, 1.2)}
	spec := c.KickoffRoomLayoutSpecification{LayoutId: uuid.New(), Room: "R1", ModelRevisionId: &id, RowCounts: []int{2, 2}, Alternating: true, FirstRowFacing: "positive_y", RackGapM: ptr(float32(.02)), ColdAisleM: ptr(float32(1.2)), HotAisleM: ptr(float32(.8)), RoomWidthM: ptr(float32(1.3)), RoomDepthM: ptr(float32(3.7))}
	out, e := BuildRoom(spec, nil, models)
	if e != nil {
		t.Fatal(e)
	}
	if !out.GeometryComplete || !near(out.ExtentWidthM, 1.22) || !near(out.ExtentDepthM, 3.6) || out.RoomFit != "fits" {
		t.Fatalf("invalid extent %+v", out)
	}
	if len(out.Resources) != 4 || out.Resources[0].AvailableU[0].Height != 52 || out.Aisles[0].Kind != "cold" || !near(out.Racks[2].YM, 2.4) {
		t.Fatalf("invalid row/aisle or catalog capacity %+v", out)
	}
	spec.FirstRowFacing = "negative_y"
	out, e = BuildRoom(spec, nil, models)
	if e != nil || out.Aisles[0].Kind != "hot" || !near(out.ExtentDepthM, 3.2) {
		t.Fatal("front/rear orientation ignored", e, out)
	}
	spec.RoomDepthM = ptr(float32(3))
	out, e = BuildRoom(spec, nil, models)
	if e != nil || out.RoomFit != "exceeds" {
		t.Fatal("room depth not checked", e, out.RoomFit)
	}
}
func TestRoomRelayoutPreservesIdentityAndSiteResourceFacts(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	ci := uuid.New()
	available := float32(7000)
	models := map[uuid.UUID]cm.CmdbModelRevision{a: roomModel(a, .6, 1.2), b: roomModel(b, .8, 1.4)}
	resources := []c.KickoffInteractiveRackResource{{ResourceKey: "existing-01", RackCiId: &ci, ModelRevisionId: &b, AvailablePowerW: &available, AvailableU: []struct {
		Height float32 `json:"height"`
		Start  float32 `json:"start"`
	}{{Height: 8, Start: 15}}}, {ResourceKey: "existing-02", ModelRevisionId: &a}}
	spec := c.KickoffRoomLayoutSpecification{LayoutId: uuid.New(), Room: "R1", ModelRevisionId: &a, RowCounts: []int{2}, Alternating: true, FirstRowFacing: "positive_y", RackGapM: ptr(float32(.1))}
	out, e := BuildRoom(spec, resources, models)
	if e != nil {
		t.Fatal(e)
	}
	r := out.Resources[0]
	if r.ResourceKey != "existing-01" || value(r.RackCiId) != ci || value(r.ModelRevisionId) != b || value(r.AvailablePowerW) != 7000 || len(r.AvailableU) != 1 || r.AvailableU[0].Start != 15 {
		t.Fatal("existing facts were replaced", r)
	}
	if !near(out.ExtentWidthM, 1.5) || !near(out.Racks[0].YM, 0) || !near(out.Racks[1].YM, .2) {
		t.Fatal("mixed-depth front alignment is wrong", out.Racks)
	}
	if len(out.Resources[1].AvailableU) != 0 {
		t.Fatal("existing unknown free U was invented from model capacity")
	}
}

func TestRoomPreviewExpandsWithoutMovingExistingRacks(t *testing.T) {
	id := uuid.New()
	models := map[uuid.UUID]cm.CmdbModelRevision{id: roomModel(id, .6, 1.2)}
	spec := c.KickoffRoomLayoutSpecification{LayoutId: uuid.New(), Room: "R1", ModelRevisionId: &id, RowCounts: []int{2, 1}, FirstRowFacing: "positive_y"}
	existing := []c.KickoffInteractiveRackResource{
		{ResourceKey: "R1-A01", Row: ptr("A"), RowOrder: ptr(1), AvailablePowerW: ptr(float32(7000))},
		{ResourceKey: "R1-B01", Row: ptr("B"), RowOrder: ptr(1)},
	}
	preview, err := PreviewRoom(spec, existing, models)
	if err != nil || len(preview.Resources) != 3 {
		t.Fatalf("expected three preview racks, got %d: %v", len(preview.Resources), err)
	}
	if rack := preview.Resources[1]; rack.ResourceKey != "R1-A02" || len(rack.AvailableU) != 1 || rack.AvailablePowerW != nil {
		t.Fatalf("expected the new rack to use its model geometry and unknown single-rack power: %+v", rack)
	}
	if preview.Resources[2].ResourceKey != "R1-B01" || value(preview.Resources[2].Row) != "B" || value(preview.Resources[0].AvailablePowerW) != 7000 {
		t.Fatal("the expansion changed existing rack positions or power")
	}
	saved, err := BuildRoom(spec, existing, models)
	if err != nil || len(saved.Resources) != len(existing) {
		t.Fatalf("saved layout reading inferred unsaved rack resources: %v", err)
	}
}
func TestRoomUnknownClearanceIsNotZero(t *testing.T) {
	id := uuid.New()
	models := map[uuid.UUID]cm.CmdbModelRevision{id: roomModel(id, .6, 1.2)}
	spec := c.KickoffRoomLayoutSpecification{LayoutId: uuid.New(), Room: "R1", ModelRevisionId: &id, RowCounts: []int{2, 2}, Alternating: true, FirstRowFacing: "positive_y"}
	out, e := BuildRoom(spec, nil, models)
	if e != nil {
		t.Fatal(e)
	}
	if out.GeometryComplete || out.ExtentWidthM != nil || out.ExtentDepthM != nil || out.Aisles[0].ClearanceM != nil || out.Racks[1].XM != nil {
		t.Fatal("unknown dimensions became zero", out)
	}
	spec.RackGapM = ptr(float32(0))
	spec.ColdAisleM = ptr(float32(1))
	out, e = BuildRoom(spec, nil, models)
	if e != nil || !out.GeometryComplete || !near(out.ExtentWidthM, 1.2) {
		t.Fatal("explicit touching gap was not retained", e, out)
	}
}
