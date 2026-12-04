package fabric

import (
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/google/uuid"
	"keel/services/api/internal/cmdb"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
	k "keel/services/api/internal/kickoffclient"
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
	if topology.roceApplicable(dangling.AssetID) || topology.routingApplicable(dangling.AssetID) ||
		topology.routingApplicable(unusedSpine.AssetID) || topology.roceApplicable(management.AssetID) || topology.routingApplicable(management.AssetID) {
		t.Fatal("management attachment made an unrelated domain applicable")
	}
	if !topology.networkByDevice[dangling.AssetID].preparationOnly ||
		topology.domainApplicable("port", dangling.AssetID) || topology.domainApplicable("baseline", dangling.AssetID) {
		t.Fatal("management-only legacy Leaf was admitted to implementation")
	}
	if !topology.hasNetworkPurpose(untyped.AssetID, planningUnknown) || topology.routingApplicable(untyped.AssetID) {
		t.Fatal("untyped legacy Clos was assumed to implement Compute routing")
	}
	expected := map[f.FabricPlanFindingCode]uuid.UUID{
		f.MissingComputeDownlink: unusedSpine.AssetID,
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

func TestFixedFabricIdentityKeepsSameNamedScopesAndSharedPhysicalMembers(t *testing.T) {
	switchA := scopeDevice("switch", "management_switch", "")
	switchB := scopeDevice("switch", "management_switch", "")
	host := scopeDevice("server", "cpu_server", "")
	left := scopeWire(switchA, host, "storage_inband", "storage_inband", "ethernet")
	right := scopeWire(switchB, host, "management", "management", "ethernet")
	for _, link := range []*cmdb.FabricPlanningLink{&left, &right} {
		link.PlanningFabricID = uuid.New()
		link.PlanningFabricType, link.PlanningPlane, link.PlanningNetworkGroup = "management", "management", "same-name"
	}
	left.PlanningPurpose = "storage_inband"
	facts := scopeFacts(switchA, switchB, host)
	facts.Links = []cmdb.FabricPlanningLink{left, right}
	var topology planningTopology
	workspace := f.FabricWorkspace{WorkspaceId: uuid.New()}
	topology.connectionFacts = facts.Links
	topology.populateNetworkScope(workspace.WorkspaceId, []uuid.UUID{switchA.AssetID, switchB.AssetID}, nil, f.FabricPlan{}, facts)
	scopes := topology.planScopes(workspace.WorkspaceId)
	if len(scopes) != 3 {
		t.Fatalf("expected two management fabrics and one shared storage range, got %#v", scopes)
	}
	confirmed := f.FabricPlan{ScopePlans: &[]f.FabricScopedImplementation{{
		Scope: &f.FabricPlanScope{Purpose: "inband"},
	}}}
	var afterConfirmation planningTopology
	afterConfirmation.populateNetworkScope(workspace.WorkspaceId, []uuid.UUID{switchA.AssetID, switchB.AssetID}, nil, confirmed, facts)
	if got := afterConfirmation.planScopes(workspace.WorkspaceId); !reflect.DeepEqual(scopes, got) {
		t.Fatalf("confirming an ungrouped range changed fixed Fabric identities: got %#v, want %#v", got, scopes)
	}
	for _, scope := range scopes {
		if scope.FabricId == nil || len(scope.AssetIds) != 1 {
			t.Fatalf("ambiguous fixed scope: %#v", scope)
		}
		expected := left
		if scope.AssetIds[0] == switchB.AssetID {
			expected = right
		}
		key := scope.ScopeKey
		selected, err := topology.forPlanScope(workspace, &key, scope.AssetIds, nil, f.FabricPlan{})
		if err != nil || *scope.FabricId != expected.PlanningFabricID ||
			!slices.Equal(selected.Ports[scope.AssetIds[0]], []uuid.UUID{expected.A.PortID}) || selected.roceApplicable(scope.AssetIds[0]) {
			t.Fatalf("scope did not preserve the fixed physical member: %#v, %v", scope, err)
		}
	}
}

func TestFixedFabricWithoutPlaneConsumesOnlyItsWiredRoleMembers(t *testing.T) {
	wired := scopeDevice("switch", "management_switch", "")
	unwired := scopeDevice("switch", "management_switch", "")
	host := scopeDevice("server", "cpu_server", "")
	link := scopeWire(wired, host, "management", "management", "ethernet")
	link.PlanningFabricID, link.PlanningFabricType = uuid.New(), "management"
	facts := scopeFacts(wired, unwired, host)
	facts.Links = []cmdb.FabricPlanningLink{link}
	var topology planningTopology
	workspace := uuid.New()
	topology.populateNetworkScope(workspace, []uuid.UUID{wired.AssetID, unwired.AssetID}, nil, f.FabricPlan{}, facts)
	scopes := topology.planScopes(workspace)
	if len(scopes) != 2 {
		t.Fatalf("expected one fixed and one role-only scope, got %#v", scopes)
	}
	for _, scope := range scopes {
		want := wired.AssetID
		if scope.FabricId == nil {
			want = unwired.AssetID
		}
		if !slices.Equal(scope.AssetIds, []uuid.UUID{want}) {
			t.Fatalf("unexpected members for scope %s: %v", scope.ScopeKey, scope.AssetIds)
		}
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

func TestCapturedPlanningWireUsesExactPlaneWithoutAnIndependentInterface(t *testing.T) {
	leaf := scopeDevice("switch", "leaf", "")
	spine := scopeDevice("switch", "spine", "")
	host := scopeDevice("server", "", "")
	management := scopeDevice("switch", "oob_switch", "")
	facts := scopeFacts(leaf, spine, host, management)
	uplink := scopeWire(leaf, spine, "", "", "ethernet")
	downlink := scopeWire(leaf, host, "", "", "ethernet")
	oob := scopeWire(leaf, management, "oob", "oob", "ethernet")
	for _, link := range []*cmdb.FabricPlanningLink{&uplink, &downlink, &oob} {
		link.PlanningNetworkGroup, link.PlanningPlane = "rack-scale", "A"
	}
	downlink.PlanningRail = "2"
	facts.Links = []cmdb.FabricPlanningLink{uplink, downlink, oob}
	ids := []uuid.UUID{leaf.AssetID, spine.AssetID, management.AssetID}
	assets := []cm.CmdbAsset{{CiId: leaf.AssetID}, {CiId: spine.AssetID}, {CiId: management.AssetID}}
	w := f.FabricWorkspace{WorkspaceId: uuid.New(), Revision: 1}
	topology := planningTopology{connectionFacts: facts.Links}
	topology.populateNetworkScope(w.WorkspaceId, ids, assets, f.FabricPlan{}, facts)
	scopes := topology.planScopes(w.WorkspaceId)
	if len(scopes) != 2 {
		t.Fatalf("expected one captured Compute plane and one OOB scope: %#v", scopes)
	}
	for _, scope := range scopes {
		selected, err := topology.forPlanScope(w, &scope.ScopeKey, scope.AssetIds, assets, f.FabricPlan{})
		if err != nil {
			t.Fatal(err)
		}
		if scope.Purpose == planningOOB {
			if scope.PlaneName != nil || !slices.Equal(selected.Ports[management.AssetID], []uuid.UUID{oob.B.PortID}) ||
				len(selected.Ports[leaf.AssetID]) != 0 {
				t.Fatal("a typed compute plane overrode a real management attachment")
			}
			continue
		}
		if scope.PlaneName == nil || *scope.PlaneName != "rack-scale · Plane A" || selected.Connections != 2 ||
			!slices.Contains(selected.Ports[leaf.AssetID], uplink.A.PortID) ||
			!slices.Contains(selected.Ports[leaf.AssetID], downlink.A.PortID) {
			t.Fatalf("typed plane or exact port targets were lost: %#v %#v", scope, selected.Ports)
		}
		if len(selected.NetworkFindings) != 0 || selected.roceApplicable(leaf.AssetID) {
			t.Fatal("typed Ethernet captured coverage was lost or wrongly promoted to RoCE")
		}
	}
}

func TestCapturedInbandGroupScopeSurvivesSelectionAndKeepsConfirmedGenericScope(t *testing.T) {
	a := scopeDevice("switch", "management_switch", "")
	b := scopeDevice("switch", "management_switch", "")
	hostA := scopeDevice("server", "cpu_server", "")
	hostB := scopeDevice("server", "cpu_server", "")
	facts := scopeFacts(a, b, hostA, hostB)
	aLink := scopeWire(a, hostA, "storage_inband", "storage_inband", "ethernet")
	bLink := scopeWire(b, hostB, "storage_inband", "storage_inband", "ethernet")
	aLink.PlanningNetworkGroup, bLink.PlanningNetworkGroup = "cluster-a", "cluster-b"
	facts.Links = []cmdb.FabricPlanningLink{aLink, bLink}
	w := f.FabricWorkspace{WorkspaceId: uuid.New(), Revision: 1}
	full := planningTopology{connectionFacts: facts.Links}
	full.populateNetworkScope(w.WorkspaceId, []uuid.UUID{a.AssetID, b.AssetID}, nil, f.FabricPlan{}, facts)
	scopes := full.planScopes(w.WorkspaceId)
	if len(scopes) != 2 {
		t.Fatalf("different confirmed groups were merged: %#v", scopes)
	}
	index := slices.IndexFunc(scopes, func(scope f.FabricPlanScope) bool { return slices.Equal(scope.AssetIds, []uuid.UUID{a.AssetID}) })
	if index < 0 {
		t.Fatal("missing first captured group")
	}
	key := scopes[index].ScopeKey
	localFacts := facts
	localFacts.Links = []cmdb.FabricPlanningLink{aLink}
	local := planningTopology{connectionFacts: localFacts.Links}
	local.populateNetworkScope(w.WorkspaceId, []uuid.UUID{a.AssetID}, nil, f.FabricPlan{}, localFacts)
	active, err := local.forPlanScope(w, &key, []uuid.UUID{a.AssetID}, nil, f.FabricPlan{})
	if err != nil || !slices.Equal(active.Ports[a.AssetID], []uuid.UUID{aLink.A.PortID}) {
		t.Fatalf("selecting one disjoint group changed its scope ID or lost its ports: %v", err)
	}
	previous := f.FabricPlan{WorkspaceRevision: w.Revision, ScopePlans: &[]f.FabricScopedImplementation{
		{Scope: &f.FabricPlanScope{Purpose: planningInband, AssetIds: []uuid.UUID{a.AssetID, b.AssetID}}},
	}}
	full.populateNetworkScope(w.WorkspaceId, []uuid.UUID{a.AssetID, b.AssetID}, nil, previous, facts)
	retained := full.planScopes(w.WorkspaceId)
	if len(retained) != 1 || retained[0].PlaneName != nil {
		t.Fatalf("a previously confirmed generic scope was silently renamed: %#v", retained)
	}
}

func TestConfirmedTransportAndTierControlFabric(t *testing.T) {
	leaf, host := scopeDevice("switch", "compute_leaf", ""), scopeDevice("server", "gpu_server", "")
	facts := scopeFacts(leaf, host)
	wire := scopeWire(leaf, host, "roce", "roce", "ethernet")
	wire.PlanningFabricType, wire.PlanningPlane, wire.PlanningNetworkGroup = "compute", "A", "training"
	wire.PlanningPlaneID, wire.PlanningFabricID = uuid.New(), uuid.New()
	facts.Links = []cmdb.FabricPlanningLink{wire}
	for _, tc := range []struct {
		tech        string
		spine, roce bool
	}{{"ethernet", false, false}, {"roce", false, true}, {"roce", true, true}} {
		networks := []k.KickoffEffectiveComputeNetwork{{NetworkGroup: "training", Technology: k.KickoffEffectiveComputeNetworkTechnology(tc.tech), SpineRequired: &tc.spine}}
		topology := planningTopology{confirmedPlan: &k.KickoffPlanningSolution{ComputeNetworks: &networks}}
		topology.connectionFacts = facts.Links
		if mode := scopedComputeRoCEMode(topology); mode != "" {
			t.Fatalf("legacy plan unexpectedly supplied mode %q", mode)
		}
		if tc.roce {
			mode := k.KickoffEffectiveComputeNetworkRoceMode("lossless")
			networks[0].RoceMode = &mode
			if got := scopedComputeRoCEMode(topology); got != "lossless" {
				t.Fatalf("confirmed mode lost: %q", got)
			}
		}
		topology.populateNetworkScope(uuid.New(), []uuid.UUID{leaf.AssetID}, nil, f.FabricPlan{}, facts)
		missing := slices.ContainsFunc(topology.NetworkFindings, func(v f.FabricPlanFinding) bool { return v.Code == "missing_compute_uplink" })
		if missing != tc.spine || topology.roceApplicable(leaf.AssetID) != tc.roce || topology.routingApplicable(leaf.AssetID) || topology.rocePorts[planningCoveredPort{wire.ID, wire.A.PortID}] != tc.roce {
			t.Fatalf("unexpected scope for %+v: %+v", tc, topology.NetworkFindings)
		}
	}
}

func TestCommandSuggestionCannotBroadenRoCE(t *testing.T) {
	command := []string{"nv", "set", "qos", "roce", "mode", "lossless"}
	target := [][]string{command}
	if !suggestionMatchesTarget(cumulusAdapter, [][]string{command, {"nv", "config", "apply"}}, target) || suggestionMatchesTarget(cumulusAdapter, [][]string{{"nv", "set", "qos", "roce", "mode", "lossy"}}, target) || suggestionMatchesTarget(cumulusAdapter, target, nil) {
		t.Fatal("suggestion escaped or lost the confirmed RoCE target")
	}
}

func TestComputeRoutingUsesConfirmedRoCEUplinks(t *testing.T) {
	device := &planningDeviceNetwork{fact: scopeDevice("switch", "compute_leaf", "")}
	member := planningNetworkMembership{purpose: planningCompute, role: "compute_leaf", technology: "roce"}
	coverage := &planningCoverage{ethernet: true, roce: true, spineRequired: true, uplink: true}
	if !networkRoutingApplies(device, member, coverage, false) {
		t.Fatal("routed compute scope must accept explicit routing configuration")
	}
	coverage.uplink = false
	if networkRoutingApplies(device, member, coverage, false) {
		t.Fatal("direct attachment must not create a routing scope")
	}
	coverage.downlink = true
	member.role = "compute_spine"
	if !networkRoutingApplies(device, member, coverage, false) {
		t.Fatal("Spine must be configurable for its confirmed Leaf links")
	}
	member.technology = "infiniband"
	if networkRoutingApplies(device, member, coverage, false) {
		t.Fatal("InfiniBand must not use Ethernet routing")
	}
}

func TestReleasedHostMarkingMatchesSwitchAndIsolatesConflict(t *testing.T) {
	a, b, host := scopeDevice("switch", "leaf", ""), scopeDevice("switch", "leaf", ""), scopeDevice("server", "gpu_server", "")
	first, second := scopeWire(a, host, "roce", "roce", "ethernet"), scopeWire(b, host, "roce", "roce", "ethernet")
	first.PlanningFabricType, second.PlanningFabricType = "compute", "compute"
	second.PlanningNetworkGroup = "separate"
	n := k.KickoffRoceSetting{Purpose: "gpu_compute", Mode: "lossless", TrafficMark: &k.KickoffTrafficMark{Field: "dscp", Value: 24, Priority: 3}}
	m := n
	m.NetworkGroup = "separate"
	m.TrafficMark = &k.KickoffTrafficMark{Field: "pcp", Value: 2, Priority: 2}
	top := planningTopology{scope: &f.FabricPlanScope{Purpose: "gpu_compute"}, connectionFacts: []cmdb.FabricPlanningLink{first, second}, confirmedPlan: &k.KickoffPlanningSolution{ImplementationParameters: &k.KickoffImplementationParameters{Networks: []k.KickoffRoceSetting{n, m}}}}
	top.rocePorts = map[planningCoveredPort]bool{{first.ID, first.A.PortID}: true, {second.ID, second.A.PortID}: true}
	as := f.FabricPlanAssignment{Domain: "roce", AssetIds: []uuid.UUID{a.AssetID, b.AssetID}}
	applyReleasedRoce(&as, top, "")
	for i, field := range []string{"dscp", "pcp"} {
		target := (*as.DeviceTargets)[i]
		cmds, e := configurationCommands(*target.Configuration, nil)
		mark := target.Configuration.Roce.TrafficMark
		mapping := []string{"nv", "set", "qos", "mapping", "default-global", field, strconv.Itoa(mark.Value), "switch-priority", strconv.Itoa(mark.Priority)}
		if e != nil || !slices.ContainsFunc(cmds, func(command []string) bool { return slices.Equal(command, mapping) }) || target.PolicyConflict != nil {
			t.Fatalf("target %s: %v %v", field, cmds, e)
		}
		if mark.Priority != 3 && !slices.ContainsFunc(cmds, func(command []string) bool {
			return slices.Equal(command, []string{"nv", "set", "qos", "pfc", "default-global", "switch-priority", strconv.Itoa(mark.Priority)})
		}) {
			t.Fatalf("target %s maps to an unconfigured PFC priority: %v", field, cmds)
		}
	}
	second.A = first.A
	top.rocePorts[planningCoveredPort{second.ID, second.A.PortID}] = true
	top.connectionFacts = append(top.connectionFacts, second)
	applyReleasedRoce(&as, top, "")
	if (*as.DeviceTargets)[0].PolicyConflict == nil || (*as.DeviceTargets)[1].PolicyConflict != nil {
		t.Fatal("conflict must be scoped to shared switch")
	}
}
