package cmdb

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	c "keel/services/api/internal/cmdbclient"
	api "keel/services/api/internal/platform/httpapi"
)

func TestOpticalShuffleCatalogRejectsReusedOrUnknownChannels(t *testing.T) {
	const rate = 200_000_000_000
	connector := "MPO-12/APC"
	ports := map[string]c.CmdbPortTemplate{"in": {Connector: &connector}, "out": {Connector: &connector}}
	a := c.CmdbOpticalShuffleChannel{PortTemplatePath: "in", Channel: 1}
	b := c.CmdbOpticalShuffleChannel{PortTemplatePath: "out", Channel: 3}
	profile := c.CmdbOpticalShuffleProfile{LineRateBps: rate, Mappings: []c.CmdbOpticalShuffleMapping{{Ingress: a, Egress: b}}}
	if actual := validateOpticalShuffle(profile, ports); actual != "" {
		t.Fatal(actual)
	}
	profile.Mappings = append(profile.Mappings, c.CmdbOpticalShuffleMapping{Ingress: a, Egress: c.CmdbOpticalShuffleChannel{PortTemplatePath: "out", Channel: 4}})
	if actual := validateOpticalShuffle(profile, ports); actual == "" {
		t.Fatal("reused channel was accepted")
	}
	profile.Mappings = []c.CmdbOpticalShuffleMapping{{Ingress: a, Egress: c.CmdbOpticalShuffleChannel{PortTemplatePath: "missing", Channel: 1}}}
	if actual := validateOpticalShuffle(profile, ports); actual == "" {
		t.Fatal("absent connector template was accepted")
	}
}

func TestPassiveConnectionAnnotationRetainsAssemblyAndOrderedPath(t *testing.T) {
	model := uuid.New()
	fields := map[string]string{
		"network.planning_source": "interactive", "network.planning_plane": "P8", "network.planning_rail": "R4",
		"expected.cable_assembly.key": "one-physical-span", "expected.cable_assembly.model_revision_id": model.String(),
		"expected.cable_assembly.length_mm": "10000", "expected.cable_assembly.passive_path": `{"path_key":"rack-to-spine","ordinal":2,"segment_count":3}`,
	}
	value, err := parsePlanningConnection(uuid.New(), nil, fields, uuid.New(), uuid.New(), "panel", "spine")
	if err != nil {
		t.Fatal(err)
	}
	var assembly c.CmdbPlanningOpticalAssembly
	if err := json.Unmarshal(value.assembly, &assembly); err != nil || assembly.ModelRevisionId != model ||
		assembly.PassivePath == nil || assembly.PassivePath.Ordinal != 2 || assembly.PassivePath.SegmentCount != 3 ||
		assembly.StandardLengthMm != 10000 || value.plane != "P8" || value.rail != "R4" {
		t.Fatalf("unexpected fixed-revision planning payload: %+v, %v", assembly, err)
	}
}

func TestOrderedOpticalTraceUsesOnlyPinnedPassiveMapping(t *testing.T) {
	rate := int64(200_000_000_000)
	plane := "P8"
	patchModel := uuid.New()
	a, panel, z := api.CmdbAsset{CiId: uuid.New()}, api.CmdbAsset{CiId: uuid.New(), AssetType: "patch_panel", ModelRevisionId: &patchModel}, api.CmdbAsset{CiId: uuid.New()}
	port := func(asset uuid.UUID, template, suffix string) *api.CmdbPort {
		path := template + "/planning-mode/optical-passive/" + suffix
		return &api.CmdbPort{PortId: uuid.New(), OwnerAssetId: asset, PlanningTopology: &api.CmdbPlannedPortTopology{TemplatePath: template, ChannelPath: &path}}
	}
	from, ingress, egress, to := port(a.CiId, "gpu", "1"), port(panel.CiId, "in", "1"), port(panel.CiId, "out", "3"), port(z.CiId, "leaf", "3")
	member := func(ordinal int, a, b *api.CmdbAsset, p, q *api.CmdbPort) api.TopologyConnectionMember {
		return api.TopologyConnectionMember{AssetA: a, AssetB: b, EndpointA: p, EndpointB: q, Integrity: "complete",
			Connection: api.CmdbConnection{ConnectionId: uuid.New(), FactState: "planned", PlanningLineRateBps: &rate, PlanningPlane: &plane,
				PlanningOpticalAssembly: &api.CmdbPlanningOpticalAssembly{PassivePath: &api.CmdbPlannedOpticalPathSegment{PathKey: "path", Ordinal: ordinal, SegmentCount: 2}}}}
	}
	head := member(1, &a, &panel, from, ingress)
	tail := member(2, &panel, &z, egress, to)
	models := map[uuid.UUID]api.CmdbOpticalShuffleProfile{patchModel: {LineRateBps: rate, Mappings: []api.CmdbOpticalShuffleMapping{
		{Ingress: api.CmdbOpticalShuffleChannel{PortTemplatePath: "in", Channel: 1}, Egress: api.CmdbOpticalShuffleChannel{PortTemplatePath: "out", Channel: 3}},
	}}}
	items := []api.TopologyConnectionMember{tail, head}
	if got := orderedOpticalTrace(items, head.Connection.ConnectionId, from.PortId, "path", models); len(got) != 2 || got[0].Connection.ConnectionId != head.Connection.ConnectionId {
		t.Fatalf("forward trace lost the path order: %+v", got)
	}
	if got := orderedOpticalTrace(items, tail.Connection.ConnectionId, to.PortId, "path", models); len(got) != 2 || got[0].Connection.ConnectionId != tail.Connection.ConnectionId {
		t.Fatalf("reverse trace lost the path order: %+v", got)
	}
	other := "P7"
	items[0].Connection.PlanningPlane = &other
	if got := orderedOpticalTrace(items, head.Connection.ConnectionId, from.PortId, "path", models); len(got) != 0 {
		t.Fatalf("different planes became one path: %+v", got)
	}
	items[0].Connection.PlanningPlane = &plane
	items[0].EndpointA = port(panel.CiId, "out", "4")
	if got := orderedOpticalTrace(items, head.Connection.ConnectionId, from.PortId, "path", models); len(got) != 0 {
		t.Fatalf("wrong passive channel became one path: %+v", got)
	}
}
