package fabric

import (
	"reflect"
	"slices"
	"testing"

	"github.com/google/uuid"
	"keel/services/api/internal/cmdb"
	f "keel/services/api/internal/fabricclient"
)

func scopeDevice(kind, role, source string) cmdb.FabricPlanningDevice {
	return cmdb.FabricPlanningDevice{AssetID: uuid.New(), AssetType: kind, Role: role, KickoffSourceRevision: source}
}

func scopeWire(a, b cmdb.FabricPlanningDevice, purposeA, purposeB, technology string) cmdb.FabricPlanningLink {
	end := func(device cmdb.FabricPlanningDevice, purpose string) cmdb.FabricPlanningEndpoint {
		port := uuid.New()
		return cmdb.FabricPlanningEndpoint{FabricPlanningDevice: device, EndpointID: port, PortID: port, Purpose: purpose}
	}
	return cmdb.FabricPlanningLink{ID: uuid.New(), A: end(a, purposeA), B: end(b, purposeB), Technology: technology}
}

func scopeFacts(devices ...cmdb.FabricPlanningDevice) cmdb.FabricPlanningFacts {
	facts := cmdb.FabricPlanningFacts{Devices: make(map[uuid.UUID]cmdb.FabricPlanningDevice, len(devices))}
	for _, device := range devices {
		facts.Devices[device.AssetID] = device
	}
	return facts
}

func TestPlanningNetworkCoverageIgnoresManagementAttachments(t *testing.T) {
	leaf := scopeDevice("switch", "leaf", "generation")
	dangling := scopeDevice("switch", "leaf", "generation")
	spine := scopeDevice("switch", "spine", "generation")
	unusedSpine := scopeDevice("switch", "spine", "generation")
	spare := scopeDevice("switch", "spare_leaf", "generation")
	management := scopeDevice("switch", "oob-switch", "generation")
	gpu := scopeDevice("server", "gpu_compute", "generation")
	untyped := scopeDevice("switch", "leaf", "different-generation")
	facts := scopeFacts(leaf, dangling, spine, unusedSpine, spare, management, gpu, untyped)
	facts.Links = []cmdb.FabricPlanningLink{
		scopeWire(leaf, spine, "roce", "roce", "ethernet"),
		scopeWire(leaf, gpu, "roce", "roce", "ethernet"),
		scopeWire(dangling, management, "oob", "oob", "ethernet"),
	}
	selected := []uuid.UUID{leaf.AssetID, dangling.AssetID, spine.AssetID, unusedSpine.AssetID, spare.AssetID, management.AssetID, untyped.AssetID}
	workspace := uuid.New()
	var topology planningTopology
	topology.populateNetworkScope(workspace, selected, nil, f.FabricPlan{}, facts)

	if !topology.roceApplicable(leaf.AssetID) || !topology.roceApplicable(spine.AssetID) {
		t.Fatal("confirmed Ethernet RoCE link did not establish scope")
	}
	if topology.roceApplicable(dangling.AssetID) || topology.roceApplicable(management.AssetID) || topology.routingApplicable(management.AssetID) {
		t.Fatal("management attachment made an unrelated domain applicable")
	}
	if !topology.hasNetworkPurpose(dangling.AssetID, planningCompute) || topology.hasNetworkPurpose(dangling.AssetID, planningOOB) {
		t.Fatal("registered Compute Leaf was regrouped as a management switch")
	}
	if !topology.hasNetworkPurpose(untyped.AssetID, planningUnknown) || topology.routingApplicable(untyped.AssetID) {
		t.Fatal("untyped legacy Clos was assumed to implement Compute routing")
	}
	expected := map[f.FabricPlanFindingCode]uuid.UUID{
		f.MissingComputeUplink: dangling.AssetID, f.MissingComputeHostLink: dangling.AssetID, f.MissingComputeDownlink: unusedSpine.AssetID,
	}
	if len(topology.NetworkFindings) != len(expected) {
		t.Fatalf("unexpected coverage: %#v", topology.NetworkFindings)
	}
	for _, finding := range topology.NetworkFindings {
		if !slices.Equal(finding.AssetIds, []uuid.UUID{expected[finding.Code]}) || finding.GroupKey == nil {
			t.Fatalf("unexpected scoped asset for %s: %v", finding.Code, finding.AssetIds)
		}
	}
	for _, group := range topology.NetworkGroups {
		if group.PlaneId != nil || group.PlaneName != nil {
			t.Fatal("unavailable plane was inferred from physical wiring")
		}
		if (group.Purpose == f.FabricReviewNetworkGroupPurposeOob) && group.ConnectionCount != 1 {
			t.Fatalf("management group has unexpected physical coverage: %d", group.ConnectionCount)
		}
	}
	slices.Reverse(facts.Links)
	slices.Reverse(selected)
	var reversed planningTopology
	reversed.populateNetworkScope(workspace, selected, nil, f.FabricPlan{}, facts)
	if !reflect.DeepEqual(topology.NetworkGroups, reversed.NetworkGroups) || !reflect.DeepEqual(topology.NetworkFindings, reversed.NetworkFindings) {
		t.Fatal("wire or asset order changed the review")
	}
}

func TestPlanningNetworkKeepsMultiplePurposesAndConfiguredSpeedEvidence(t *testing.T) {
	leaf := scopeDevice("switch", "leaf", "")
	storage := scopeDevice("switch", "storage_switch", "")
	inband := scopeDevice("switch", "management_switch", "")
	cpu := scopeDevice("server", "cpu_server", "")
	border := scopeDevice("switch", "oob_border", "")
	facts := scopeFacts(leaf, storage, inband, cpu, border)
	storageWire := scopeWire(leaf, storage, "roce", "storage", "ethernet")
	storageWire.A.ConfiguredSpeedBPS, storageWire.B.ConfiguredSpeedBPS = 800_000_000_000, 400_000_000_000
	storageWire.A.PortFactState, storageWire.B.PortFactState = "planned", "planned"
	inbandWire := scopeWire(inband, cpu, "storage_inband", "storage_inband", "ethernet")
	inbandWire.A.ConfiguredSpeedBPS, inbandWire.B.ConfiguredSpeedBPS = 25_000_000_000, 100_000_000_000
	inbandWire.A.PortFactState, inbandWire.B.PortFactState = "planned", "observed"
	facts.Links = []cmdb.FabricPlanningLink{storageWire, inbandWire}
	computePlane, storagePlane := uuid.New(), uuid.New()
	plan := f.FabricPlan{
		Planes: []f.FabricPlane{
			{PlaneId: computePlane, Name: "登记计算网", Purpose: "compute", Technology: "ethernet"},
			{PlaneId: storagePlane, Name: "登记存储网", Purpose: "storage", Technology: "ethernet"},
		},
		Devices: []f.FabricDeviceIntent{
			{AssetId: leaf.AssetID, PlaneId: computePlane, Role: "leaf"},
			{AssetId: leaf.AssetID, PlaneId: storagePlane, Role: "storage_switch"},
		},
	}
	var topology planningTopology
	topology.populateNetworkScope(uuid.New(), []uuid.UUID{leaf.AssetID, storage.AssetID, inband.AssetID, border.AssetID}, nil, plan, facts)
	if len(topology.PurposeGroupKeys(leaf.AssetID)) != 2 || !topology.hasNetworkPurpose(leaf.AssetID, planningStorage) {
		t.Fatal("explicit Compute and Storage memberships collapsed")
	}
	if !topology.hasNetworkPurpose(inband.AssetID, planningInband) || topology.hasNetworkPurpose(inband.AssetID, planningCompute) {
		t.Fatal("host OS management attachment was mixed into Compute")
	}
	if topology.hasNetworkPurpose(inband.AssetID, planningStorage) || topology.roceApplicable(inband.AssetID) {
		t.Fatal("shared storage access must not create a dedicated storage fabric or enable RoCE by itself")
	}
	if !topology.routingApplicable(border.AssetID) || topology.roceApplicable(border.AssetID) {
		t.Fatal("explicit OOB border did not get routing-only applicability")
	}
	if !topology.roceApplicable(leaf.AssetID) || !topology.roceApplicable(storage.AssetID) || topology.roceApplicable(inband.AssetID) {
		t.Fatal("Storage Ethernet RDMA facts did not scope RoCE")
	}
	speedIssues := 0
	for _, finding := range topology.NetworkFindings {
		if finding.Code != f.LinkSpeedMismatch {
			continue
		}
		speedIssues++
		if finding.ConnectionIds == nil || !slices.Equal(*finding.ConnectionIds, []uuid.UUID{storageWire.ID}) {
			t.Fatalf("speed finding used incomparable or unknown evidence: %#v", finding)
		}
	}
	if speedIssues != 2 {
		t.Fatalf("expected mismatch under both Storage memberships, got %d", speedIssues)
	}
	for _, group := range topology.NetworkGroups {
		if group.PlaneId != nil && *group.PlaneId == storagePlane &&
			(group.PlaneName == nil || *group.PlaneName != "登记存储网" || group.ConnectionCount != 1) {
			t.Fatalf("registered Storage plane lost link attribution: %#v", group)
		}
	}
}
