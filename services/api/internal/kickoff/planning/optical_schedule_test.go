package planning

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

func TestOpticalScheduleDefinesActualComputeCircuit(t *testing.T) {
	const rate = 200_000_000_000
	fiber := cm.CmdbModelRevision{ModelRevisionId: uuid.New(), Specification: cm.CmdbModelSpecification{Extensions: ptr(map[string]any{
		"cable_topology": "point_to_point", "cable_construction": "passive_fiber",
		"connector_a": "LC/UPC", "connector_b": "LC/UPC", "length_m": 10,
		"fiber_mode": "single_mode", "active_fiber_count": 2, "polarity": "Type-B",
	})}}
	port := func(path, name string) cm.CmdbModelRevision {
		return cm.CmdbModelRevision{PortTemplates: ptr([]cm.CmdbPortTemplate{{
			TemplatePath: path, Name: name, PortKind: "ethernet",
			Connector: ptr("LC/UPC"), SupportedSpeedBps: []int{rate},
		}})}
	}
	var route c.KickoffOpticalShuffleRoute
	if err := json.Unmarshal([]byte(`{"planned_compute":{"plane":"P8","rail":"R4","line_rate_bps":200000000000}}`), &route); err != nil {
		t.Fatal(err)
	}
	route.SourceDevice, route.SourcePort = "gpu-00001", "cluster/NIC1"
	route.DestinationDevice, route.DestinationPort = "leaf-00001", "swp7"
	route.CableModelRevisionIds = []uuid.UUID{fiber.ModelRevisionId}
	routes := []c.KickoffOpticalShuffleRoute{route}
	gpu := c.KickoffInteractiveDeviceGroup{GroupKey: "gpu", AssetType: "server", Quantity: 1, Purpose: "compute", NetworkGroup: ptr("fabric")}
	leaf := c.KickoffInteractiveDeviceGroup{GroupKey: "leaf", AssetType: "switch", Quantity: 1, NetworkGroup: ptr("fabric"), Role: ptr("leaf")}
	ds := []device{
		{key: "gpu-00001", kind: "server", groupInput: gpu, model: port("cluster/NIC1", "nic1")},
		{key: "leaf-00001", kind: "switch", role: "leaf", groupInput: leaf, model: port("data/7", "swp7")},
	}
	in := c.KickoffInteractiveInput{DeviceGroups: []c.KickoffInteractiveDeviceGroup{gpu, leaf},
		SiteConstraints: &c.KickoffSitePlanningConstraints{OpticalShuffleRoutes: &routes}}
	proposal := c.KickoffEngineeringProposal{PatternIds: []string{"ethernet-dual-plane"}}
	sized, _ := SizeSwitches(in, proposal, nil)
	if len(sized.DeviceGroups) != 2 || sized.DeviceGroups[1].Quantity != 1 {
		t.Fatalf("confirmed schedule was overwritten by inventory sizing: %+v", sized.DeviceGroups)
	}
	logical, issues := networkWithSite(ds, proposal, in.SiteConstraints)
	if len(logical) != 1 || len(issues) != 0 || logical[0].pa != "nic1" || logical[0].pb != "swp7" ||
		logical[0].planningPlane != "P8" || logical[0].rail != "R4" || pairRate(logical[0]) != rate {
		t.Fatalf("schedule must define all endpoint and channel semantics: %+v / %+v", logical, issues)
	}
	index := makeCableIndex([]cm.CmdbModelRevision{fiber}, ModelKinds{fiber.ModelRevisionId: "cable"})
	physical, err := routeOpticalShuffle(in, ds, logical, index)
	if err != nil || len(physical) != 1 || physical[0].passive.model.ModelRevisionId != fiber.ModelRevisionId ||
		physical[0].passive.path.SegmentCount != 1 {
		t.Fatalf("expected one explicit direct physical segment: %+v / %v", physical, err)
	}
	missing := ds[0]
	missing.key = "gpu-00002"
	if _, err := scheduleOpticalCompute(append(ds, missing), in.SiteConstraints); err == nil {
		t.Fatal("missing compute host must not silently fall back to an inferred link")
	}
	routes[0].PlannedCompute.LineRateBps = 400_000_000_000
	if _, err := scheduleOpticalCompute(ds, in.SiteConstraints); err == nil {
		t.Fatal("a reported line rate outside the exact port profile must be rejected")
	}
}
