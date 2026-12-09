package planning

import (
	"testing"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

func TestDocumentElevationHonorsRevisionAndProjectSlots(t *testing.T) {
	variant := uuid.MustParse("df7a979b-7e01-47df-929e-6d262c7c8ebe")
	example := skill.ReferenceAssemblyElevation(rubinNCPReference, variant)
	if example == nil || example.RackU != 48 || example.Page != 38 {
		t.Fatal("missing NCP rack elevation")
	}
	member := cm.CmdbAssemblyTemplate{TemplatePath: "compute-trays", AssetType: "compute_tray", Quantity: 18}
	model := cm.CmdbModelRevision{VariantId: variant, AssemblyTemplates: ptr([]cm.CmdbAssemblyTemplate{member})}
	if !compatibleAssemblyElevation(model, example) {
		t.Fatal("unpositioned catalog template should accept reference")
	}
	ds, _ := expandAssemblyDevices([]device{{key: "rack1", kind: "rack_scale_system", model: model, assemblyElevation: example}}, nil)
	if len(ds) != 19 || ds[1].start != 11 || ds[8].start != 18 || ds[9].start != 28 || ds[18].start != 37 || ds[1].height != 1 || ds[1].elevationBasis != "reference_sample_p38" {
		t.Fatal("reference tray coordinates lost")
	}
	(*model.AssemblyTemplates)[0].UStart = ptr(float32(8))
	if compatibleAssemblyElevation(model, example) || skill.ReferenceAssemblyElevation(rubinNCPReference, uuid.New()) != nil {
		t.Fatal("reference would replace OEM layout")
	}
	r := &rack{heightU: 48, front: make([]bool, 98), rear: make([]bool, 98)}
	for i := 2; i < len(r.front); i++ {
		r.front[i], r.rear[i] = true, true
	}
	d := device{height: 5, face: "both", elevation: skill.ReferenceRackElevation(rubinNCPReference, "SN6800-LD")}
	if u, _ := bestSlot(r, d); u != 7 {
		t.Fatalf("want U7, got %v", u)
	}
	r.front[14] = false
	if u, _ := bestSlot(r, d); u != 17 {
		t.Fatalf("reserved U7 overlaps example, got %v", u)
	}
	d.groupInput.FixedUStart = ptr(float32(28))
	if u, _ := bestSlot(r, d); u != 28 {
		t.Fatalf("fixed U overridden: %v", u)
	}
}

func TestPlacedTrayControlsLeafDistanceAndPower(t *testing.T) {
	in, models := fixture(1, 3)
	for i := range in.Resources {
		r := &in.Resources[i]
		r.PathNode = ptr(r.ResourceKey)
		r.CableExit = ptr(c.KickoffInteractiveRackResourceCableExit("bottom"))
		r.AvailablePowerW = ptr(float32(50000))
	}
	a, b, cab := in.Resources[0].ResourceKey, in.Resources[1].ResourceKey, in.Resources[2].ResourceKey
	in.PathSegments = ptr([]c.KickoffPlanningPath{{FromNode: a, ToNode: b, LengthM: 20}, {FromNode: a, ToNode: cab, LengthM: 5}})
	in.Policy.InternalLengthMinM = ptr(float32(0))
	in.Policy.InternalLengthMaxM = ptr(float32(1))
	choose := func() string {
		rs, _ := makeRacks(in, models, Policy(in))
		for _, r := range rs {
			r.assemblyReserved = r.input.ResourceKey == a
		}
		ds := []device{{key: "tray", kind: "compute_tray", parent: "assembly", rack: a, start: 11, height: 1}, {key: "leaf", kind: "switch", height: 2, face: "both", power: ptr(float32(1000))}}
		allocate(ds, rs, []pair{{a: "tray", b: "leaf"}}, Policy(in), in, nil)
		return ds[1].rack
	}
	if got := choose(); got != cab {
		t.Fatalf("leaf did not follow placed tray to shorter bridge: %s", got)
	}
	in.Resources[2].AvailablePowerW = ptr(float32(500))
	if got := choose(); got != b {
		t.Fatalf("short path overrode rack capacity: %s", got)
	}
}
