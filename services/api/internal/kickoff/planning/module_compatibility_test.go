package planning

import (
	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"strings"
	"testing"
)

func TestOpticalModulesFollowEachEndpointRevisionAndParentPath(t *testing.T) {
	g, model := channelFixture()
	host, _ := planningModel(g, model)
	ports := Slots(host, "compute")
	if len(ports) == 0 {
		t.Fatal("fixture has no planned channels")
	}
	p := ports[0]
	parent := strings.SplitN(p.TemplatePath, planningModePath, 2)[0]
	hostExt := map[string]interface{}{"port_module_requirements": []map[string]interface{}{{"template_paths": []string{parent}, "cooling_shell": "flat_top"}}}
	host.Specification.Extensions = &hostExt
	leaf := host
	leaf.ModelRevisionId = uuid.New()
	leafExt := map[string]interface{}{"port_module_requirements": []map[string]interface{}{{"template_paths": []string{parent}, "cooling_shell": "finned_top"}}}
	leaf.Specification.Extensions = &leafExt
	makeOptic := func(id string, shell string) cm.CmdbModelRevision {
		ext := map[string]interface{}{"electrical_connector": "OSFP", "optical_connector": "2x MPO-12/APC", "optical_port_count": 2, "per_optical_port_speed_bps": int64(400000000000), "aggregate_speed_bps": int64(800000000000), "fiber_mode": "single_mode", "wavelength_nm": 1310, "reach_m": 500, "protocols": []string{"Ethernet"}, "cooling_shell": shell, "active_fiber_count": 8, "standard": "400GBASE-DR4", "polarity": "Type-B crossover"}
		return cm.CmdbModelRevision{ModelRevisionId: uuid.MustParse(id), Specification: cm.CmdbModelSpecification{Extensions: &ext}}
	}
	flat := makeOptic("00000000-0000-0000-0000-000000000001", "flat_top")
	finned := makeOptic("00000000-0000-0000-0000-000000000002", "finned_top")
	fx := map[string]interface{}{"connector_a": "MPO-12/APC", "connector_b": "MPO-12/APC", "fiber_mode": "single_mode", "cable_construction": "passive_fiber", "length_m": 10, "active_fiber_count": 8, "polarity": "Type-B crossover"}
	fiber := cm.CmdbModelRevision{ModelRevisionId: uuid.New(), Specification: cm.CmdbModelSpecification{Extensions: &fx}}
	index := makeCableIndex([]cm.CmdbModelRevision{flat, finned, fiber}, ModelKinds{flat.ModelRevisionId: "optic", finned.ModelRevisionId: "optic", fiber.ModelRevisionId: "cable"})
	e := pair{ap: p, bp: p, technology: "ethernet"}
	mixed := index.optical(e, device{model: host}, device{model: leaf})
	if len(mixed) != 1 || mixed[0].a.ModelRevisionId != flat.ModelRevisionId || mixed[0].b.ModelRevisionId != finned.ModelRevisionId || !mixed[0].knownA || !mixed[0].knownB || !mixed[0].fiberKnown {
		t.Fatalf("endpoint specification lost: %+v", mixed)
	}
	both := index.optical(e, device{model: leaf}, device{model: leaf})
	if len(both) != 1 || both[0].a.ModelRevisionId != finned.ModelRevisionId || both[0].b.ModelRevisionId != finned.ModelRevisionId {
		t.Fatal("cache reused host selection for switch pair")
	}
	// Changing only a parent's requirement must not be resolved through its display name.
	unknown := leaf
	unknown.ModelRevisionId = uuid.New()
	unknown.Specification.Extensions = nil
	suggestions := index.optical(e, device{model: unknown}, device{model: leaf})
	if len(suggestions) == 0 || suggestions[0].knownA {
		t.Fatal("unknown endpoint falsely qualified or blocked")
	}
	rack := cm.CmdbModelRevision{ModelRevisionId: uuid.New()}
	rackExt := map[string]interface{}{"port_module_requirements": []portModuleRequirement{{TemplatePaths: []string{"tray/" + parent}, CoolingShell: "flat_top"}}}
	rack.Specification.Extensions = &rackExt
	tray := device{moduleParent: &rack, modulePortPrefix: "tray/"}
	options := index.optical(e, tray, device{model: leaf})
	if len(options) != 1 || options[0].a.ModelRevisionId != flat.ModelRevisionId || !options[0].knownA {
		t.Fatalf("physical tray port lost its parent rack's module requirement: %+v", options)
	}

	wrong := fiber
	wx := map[string]interface{}{}
	for k, v := range fx {
		wx[k] = v
	}
	wx["polarity"] = "Type-A"
	wrong.Specification.Extensions = &wx
	if fits, _ := fiberFits(flat, finned, wrong); fits {
		t.Fatal("wrong polarity accepted")
	}
	wx["polarity"] = "Type-B crossover"
	wx["active_fiber_count"] = 4
	if fits, _ := fiberFits(flat, finned, wrong); fits {
		t.Fatal("insufficient active fibers accepted")
	}
}
func TestOpticalReachAndConnectorUseRecordedMeaning(t *testing.T) {
	ext := map[string]interface{}{"reach_m": 100, "fiber_reach_profiles": []map[string]interface{}{{"fiber_grade": "OM3", "reach_m": 70}, {"fiber_grade": "OM4", "reach_m": 100}}}
	optic := cm.CmdbModelRevision{Specification: cm.CmdbModelSpecification{Extensions: &ext}}
	fiber := cm.CmdbModelRevision{}
	if opticReach(optic, fiber) != 70 {
		t.Fatal("unknown MM grade received OM4 reach")
	}
	fx := map[string]interface{}{"fiber_grade": "OM4"}
	fiber.Specification.Extensions = &fx
	if opticReach(optic, fiber) != 100 {
		t.Fatal("known OM4 reach lost")
	}
	ext = map[string]interface{}{"planning_reach_limit_m": 100}
	optic.Specification.Extensions = &ext
	if opticReach(optic, fiber) != 100 {
		t.Fatal("documented conservative cap ignored")
	}
	if connectorKey("LC-LC", "LC-LC") != connectorKey("LC", "LC") {
		t.Fatal("duplex LC notation treated as incompatible")
	}
	if connectorKey("MPO-12/APC", "MPO-12/APC") == connectorKey("MPO-12/UPC", "MPO-12/UPC") {
		t.Fatal("APC and UPC merged")
	}
}
