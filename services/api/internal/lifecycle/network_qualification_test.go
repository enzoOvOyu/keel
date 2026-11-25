package lifecycle

import (
	"testing"

	"github.com/google/uuid"

	"keel/services/api/internal/lifecycle/evidence"
	h "keel/services/api/internal/platform/httpapi"
)

func TestProfessionalNetworkStageUsesFabric(t *testing.T) {
	network, installed := &h.LifecycleSource{Kind: "fabric_delivery"}, &h.LifecycleSource{Kind: "provision_delivery"}
	b := h.LifecycleDeliveryBaselines{Fabric: network}
	if source := professionalActualSource(b, "network_implementation", "network"); source != network {
		t.Fatalf("network test must use Fabric without Provision: %+v", source)
	}
	if source := professionalActualSource(b, "network_implementation", "baseline"); source != nil {
		t.Fatalf("compute diagnostics cannot be delivered by Fabric: %+v", source)
	}
	b.Provision = installed
	if source := professionalActualSource(b, "installed", "network"); source != network {
		t.Fatalf("installed view should retain network source lineage: %+v", source)
	}
}

func TestNetworkQualificationUsesExactObservedPorts(t *testing.T) {
	plane, oobPlane, sw, host := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	actual, lldp, ignored, unknown := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	actualPeer, lldpPeer, ignoredPeer, unknownPeer := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	assigned := map[uuid.UUID]uuid.UUID{actualPeer: plane, lldpPeer: plane, ignoredPeer: oobPlane, unknownPeer: plane}
	planes := []evidence.DeliveryNetworkPlane{
		{ID: plane, Label: "GPU Ethernet", Transport: "roce", Switches: []uuid.UUID{sw}, PortToPlane: assigned},
		{ID: oobPlane, Label: "OOB", Switches: []uuid.UUID{sw}, PortToPlane: assigned},
	}
	connection := func(hostPort, switchPort uuid.UUID) evidence.Record {
		return evidence.Record{Rule: "connectivity.endpoints", State: "present",
			AssetMembers: []uuid.UUID{sw, host}, PortMembers: []uuid.UUID{switchPort, hostPort},
			Value: evidence.Value{Text: pointer("ethernet")}}
	}
	snapshot := evidence.Snapshot{AssetIDs: []uuid.UUID{sw}, Records: []evidence.Record{
		connection(actual, actualPeer),
		connection(ignored, ignoredPeer),
		{Rule: "connectivity.lldp", State: "present", Subject: evidence.Subject{AssetID: sw, InterfaceID: &lldpPeer},
			Value: evidence.Value{IDs: []uuid.UUID{lldp}}},
		{Rule: "connectivity.lldp", State: "present", Subject: evidence.Subject{AssetID: sw, InterfaceID: &unknownPeer},
			Value: evidence.Value{IDs: []uuid.UUID{uuid.New()}}},
	}}
	planning := evidence.Snapshot{Records: []evidence.Record{connection(lldp, lldpPeer), connection(unknown, unknownPeer)}}
	paths := networkProfessionalPaths(planes, h.LifecycleDeliveryScope{Type: "network_group", Id: &plane}, snapshot, planning,
		map[uuid.UUID]evidence.DeliveryTarget{host: {ID: host}})
	if len(paths[host]) != 2 {
		t.Fatalf("wanted only exact actual/corroborated host ports: %+v", paths)
	}
	for _, path := range paths[host] {
		if (path.LocalPortID != actual && path.LocalPortID != lldp) || !path.Observed || path.RemoteAssetID != sw {
			t.Errorf("unexpected path: %+v", path)
		}
	}
}

func TestNetworkQualificationRequiresSamePlaneAndExplicitRail(t *testing.T) {
	plane, otherPlane := uuid.New(), uuid.New()
	first, firstRail, otherRail, second, secondRail := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	targets := []evidence.DeliveryTarget{
		{ID: first, NetworkPaths: []evidence.DeliveryNetworkPath{
			{PlaneID: plane, LocalPortID: firstRail, Transport: "roce"},
			{PlaneID: plane, LocalPortID: otherRail, Transport: "roce"},
			{PlaneID: otherPlane, LocalPortID: uuid.New(), Transport: "ib"},
		}},
		{ID: second, NetworkPaths: []evidence.DeliveryNetworkPath{{PlaneID: plane, LocalPortID: secondRail, Transport: "roce"}}},
	}
	if _, err := selectNetworkTestPaths(targets, professionalConfiguration{}, nil, nil); err == nil {
		t.Fatal("ambiguous rail was accepted")
	}
	chosen := map[string]uuid.UUID{first.String(): firstRail}
	out, err := selectNetworkTestPaths(targets, professionalConfiguration{Transport: "roce"}, &plane, &chosen)
	if err != nil || out[first.String()].LocalPortID != firstRail || out[second.String()].LocalPortID != secondRail {
		t.Fatalf("visible and requested rail should resolve: %+v %v", out, err)
	}
	if _, err := selectNetworkTestPaths(targets, professionalConfiguration{Transport: "ib"}, nil, &chosen); err == nil {
		t.Fatal("targets on different transport planes were accepted")
	}
}
