package planning

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

func TestOpticalShuffleKeepsPhysicalSpansAndCountsMultiFiberCablesOnce(t *testing.T) {
	const rate = 200_000_000_000
	connector := ptr("MPO-12/APC")
	panelPort := func(name string) cm.CmdbPortTemplate {
		return cm.CmdbPortTemplate{TemplatePath: name, Name: name, PortKind: "physical", Connector: connector, SupportedSpeedBps: []int{}}
	}
	channel := func(name string, lane int) cm.CmdbPortTemplate {
		return cm.CmdbPortTemplate{TemplatePath: fmt.Sprintf("%s/planning-mode/4x200G/%d", name, lane),
			Name: fmt.Sprintf("%s[4x200G:%d]", name, lane), Connector: connector, SupportedSpeedBps: []int{rate}}
	}
	profile := cm.CmdbOpticalShuffleProfile{LineRateBps: rate, Mappings: []cm.CmdbOpticalShuffleMapping{
		{Ingress: cm.CmdbOpticalShuffleChannel{PortTemplatePath: "in", Channel: 1}, Egress: cm.CmdbOpticalShuffleChannel{PortTemplatePath: "out", Channel: 3}},
		{Ingress: cm.CmdbOpticalShuffleChannel{PortTemplatePath: "in", Channel: 2}, Egress: cm.CmdbOpticalShuffleChannel{PortTemplatePath: "out", Channel: 4}},
	}}
	panel := cm.CmdbModelRevision{ModelRevisionId: uuid.New(), Specification: cm.CmdbModelSpecification{OpticalShuffle: &profile},
		PortTemplates: ptr([]cm.CmdbPortTemplate{panelPort("in"), panelPort("out")})}
	fiber := cm.CmdbModelRevision{ModelRevisionId: uuid.New(), Specification: cm.CmdbModelSpecification{Extensions: ptr(map[string]any{
		"cable_topology": "point_to_point", "cable_construction": "passive_fiber", "connector_a": *connector, "connector_b": *connector,
		"length_m": 10, "fiber_mode": "single_mode", "active_fiber_count": 8, "polarity": "Type-B",
	})}}
	var links []pair
	var routes []c.KickoffOpticalShuffleRoute
	for i := 1; i <= 2; i++ {
		a, b := channel("host", i), channel("leaf", i+2)
		links = append(links, pair{a: "host", b: "leaf", ap: a, bp: b, pa: a.Name, pb: b.Name, technology: "ethernet",
			plane: "compute", planningPlane: fmt.Sprintf("P%d", i), rail: "R1", linkRateBPS: rate})
		route := c.KickoffOpticalShuffleRoute{SourceDevice: "host", SourcePort: a.Name, DestinationDevice: "leaf", DestinationPort: b.Name,
			CableModelRevisionIds: []uuid.UUID{fiber.ModelRevisionId, fiber.ModelRevisionId}}
		route.Panels = append(route.Panels, c.KickoffOpticalShuffleHop{DeviceKey: "panel", Ingress: c.CmdbOpticalShuffleChannel{PortTemplatePath: "in", Channel: i}})
		routes = append(routes, route)
	}
	ds := []device{{key: "host", rack: "rack", start: 1, height: 1}, {key: "leaf", rack: "rack", start: 2, height: 1},
		{key: "panel", kind: "patch_panel", rack: "rack", model: panel, start: 3, height: 1}}
	in := c.KickoffInteractiveInput{SiteConstraints: &c.KickoffSitePlanningConstraints{OpticalShuffleRoutes: &routes}}
	models := []cm.CmdbModelRevision{fiber}
	kinds := ModelKinds{fiber.ModelRevisionId: "cable"}
	physical, err := routeOpticalShuffle(in, ds, links, makeCableIndex(models, kinds))
	if err != nil || len(physical) != 4 {
		t.Fatalf("wanted four physical segments: %d, %v", len(physical), err)
	}
	for i := 0; i < len(physical); i += 2 {
		a, b := physical[i], physical[i+1]
		if a.b != "panel" || b.a != "panel" || a.planningPlane != b.planningPlane ||
			a.passive.path.PathKey != b.passive.path.PathKey || a.passive.assemblyKey == b.passive.assemblyKey {
			t.Fatalf("wrong channel and path membership: %+v %+v", a, b)
		}
	}
	rs := []*rack{{input: c.KickoffInteractiveRackResource{ResourceKey: "rack"}, widthM: .6, depthM: 1}}
	records, bom, _, purchased, _, issues := planCables(ds, rs, physical, models, in, Policy(in), kinds)
	if len(bom) != 1 || value(bom[0].Quantity) != 2 || value(purchased) != 20 || len(issues) != 0 {
		t.Fatalf("two shared ten-meter cables expected, got %+v, %.1f m, %+v", bom, value(purchased), issues)
	}
	for _, record := range records {
		if record.Kind != "connection" {
			continue
		}
		fields := value(record.Item.Attributes.Engineering)
		var segment cm.CmdbPlannedOpticalPathSegment
		if err := json.Unmarshal([]byte(fields["expected.cable_assembly.passive_path"]), &segment); err != nil ||
			segment.SegmentCount != 2 || fields["network.planning_plane"] == "" || fields["network.planning_rail"] != "R1" ||
			fields["expected.cable_assembly.length_mm"] != "10000" {
			t.Fatalf("unexpected persisted engineering attributes: %+v, %v", record, err)
		}
	}

	panel.Specification.Extensions = ptr(map[string]any{"fiber_mode": "multimode"})
	ds[2].model = panel
	if _, err := routeOpticalShuffle(in, ds, links, makeCableIndex(models, kinds)); err == nil ||
		!strings.Contains(err.Error(), "fiber mode") {
		t.Fatalf("an OS2 span must not cross a multimode panel: %v", err)
	}
	fiberSpec := *models[0].Specification.Extensions
	fiberSpec["fiber_mode"] = "multimode"
	fiberSpec["fiber_grade"] = "OM4"
	if spans, err := routeOpticalShuffle(in, ds, links, makeCableIndex(models, kinds)); err != nil || len(spans) != 4 {
		t.Fatalf("an OM4 path must produce four physical segments: %d, %v", len(spans), err)
	}

	routes[0].SourceRef = ptr("Links!12")
	routes[0].Panels[0].Egress = &c.CmdbOpticalShuffleChannel{PortTemplatePath: "out", Channel: 4}
	if _, err := routeOpticalShuffle(in, ds, links, makeCableIndex(models, kinds)); err == nil ||
		!strings.Contains(err.Error(), "Links!12") {
		t.Fatalf("published mapping should reject the workbook's mismatched egress: %v", err)
	}
	routes[0].Panels[0].Egress = nil
	routes[1].Panels[0].Ingress.Channel = 1
	if _, err := routeOpticalShuffle(in, ds, links, makeCableIndex(models, kinds)); err == nil {
		t.Fatal("a path with mismatched or reused channels must be rejected")
	}
}
