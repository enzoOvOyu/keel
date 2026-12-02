package fabric

import (
	"reflect"
	"slices"
	"testing"

	"github.com/google/uuid"
	"keel/services/api/internal/cmdb"
	f "keel/services/api/internal/fabricclient"
	k "keel/services/api/internal/kickoffclient"
)

func TestKickoffProfilesUseScopedPortsAndConfirmedDeviceConfiguration(t *testing.T) {
	leaf := scopeDevice("switch", "compute_leaf", "")
	peer := scopeDevice("switch", "compute_spine", "")
	fabricID, plane, workspace, ip := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	ecn := false
	wire := func(group string) cmdb.FabricPlanningLink {
		link := scopeWire(leaf, peer, "roce", "roce", "ethernet")
		link.PlanningFabricType, link.PlanningFabricID, link.PlanningPlaneID = "compute", fabricID, plane
		link.PlanningNetworkGroup = group
		return link
	}
	main, other := wire("main"), wire("other")
	ib, backend, ethernet := wire("ib"), wire("private"), wire("ethernet")
	sibling, foreignFabric := wire("sibling"), wire("foreign")
	ib.Technology = "infiniband"
	backend.PlanningPlane = "storage_backend"
	sibling.PlanningPlaneID, foreignFabric.PlanningFabricID = uuid.New(), uuid.New()
	fixedPort := []uuid.UUID{main.A.PortID, ib.A.PortID, backend.A.PortID, ethernet.A.PortID, sibling.A.PortID, foreignFabric.A.PortID}
	review := &f.FabricImplementationReview{
		RocePortIds:     &map[string][]uuid.UUID{leaf.AssetID.String(): append(slices.Clone(fixedPort), other.A.PortID), peer.AssetID.String(): {main.B.PortID}},
		ComputeNetworks: &[]f.KickoffEffectiveComputeNetwork{{NetworkGroup: "main", Technology: "roce"}, {NetworkGroup: "ethernet", Technology: "ethernet"}},
	}
	branch := f.FabricScopedImplementation{ScopeKey: "compute-a", PlanRevision: 7,
		Scope:          &f.FabricPlanScope{Purpose: planningCompute, FabricId: &fabricID, PlaneId: &plane},
		Implementation: f.FabricImplementationPlan{ImplementationReview: review, ScopedPortIds: &map[string][]uuid.UUID{leaf.AssetID.String(): fixedPort, peer.AssetID.String(): {main.B.PortID}}}}
	profile := f.FabricConfigProfile{Target: f.FabricNetworkConfiguration{Roce: &f.FabricRoCEConfig{Mode: "lossless-single-ipool", PfcPriorities: &[]int{5, 3}, EcnEnabled: &ecn,
		TrafficMark: &f.KickoffTrafficMark{Field: "dscp", Value: 40, Priority: 5}}}}
	assignment := f.FabricPlanAssignment{AssetIds: []uuid.UUID{leaf.AssetID, peer.AssetID}, Domain: "roce", ProfileId: uuid.New(), ProfileRevision: 2,
		DeviceTargets: &[]f.FabricPlanDeviceTarget{{AssetId: peer.AssetID, Configuration: &f.FabricNetworkConfiguration{Roce: &f.FabricRoCEConfig{Mode: "lossless", PfcPriorities: &[]int{5}}}}}}
	links := []cmdb.FabricPlanningLink{main, other, ib, backend, ethernet, sibling, foreignFabric}
	options := kickoffProfileOptions(branch, *branch.Scope, assignment, profile, links, workspace, &ip)
	if len(options) != 2 {
		t.Fatalf("expected one pinned group on each switch: %+v", options)
	}
	for i, opt := range options {
		if opt.NetworkGroup != "main" || opt.Mode != "lossless" || opt.RoceVersion == nil || *opt.RoceVersion != 2 || opt.EcnEnabled == nil || *opt.EcnEnabled || opt.TrafficMark == nil || opt.TrafficMark.Priority != 5 {
			t.Fatalf("incomplete device profile: %+v", opt)
		}
		want := k.KickoffFabricProfileSource{WorkspaceId: workspace, PlanRevision: 7, ScopeKey: "compute-a", ProfileId: assignment.ProfileId, ProfileRevision: 2, AssetId: assignment.AssetIds[i], IpPlanRevisionId: &ip}
		if !reflect.DeepEqual(opt.SourceProfile, &want) {
			t.Fatalf("profile has the wrong source: %+v", opt.SourceProfile)
		}
	}
	if options[0].PfcPriority != nil || options[0].PfcPriorities == nil || !slices.Equal(*options[0].PfcPriorities, []int{3, 5}) ||
		options[1].PfcPriority == nil || *options[1].PfcPriority != 5 || options[1].PfcPriorities != nil {
		t.Fatalf("switch-specific priorities were lost: %+v", options)
	}

	// 整体方案没有子范围，按实际端接将同名计算组和存储组分开。
	legacy := f.FabricScopedImplementation{ScopeKey: legacyPlanScope, PlanRevision: 4, Implementation: branch.Implementation}
	storage := main
	storage.PlanningFabricType, storage.PlanningNetworkGroup = "storage", "main"
	for _, tc := range []struct {
		purpose f.FabricPlanScopePurpose
		link    cmdb.FabricPlanningLink
	}{{planningCompute, main}, {planningStorage, storage}} {
		opts := kickoffProfileOptions(legacy, f.FabricPlanScope{Purpose: tc.purpose}, assignment, profile, []cmdb.FabricPlanningLink{tc.link}, workspace, &ip)
		if len(opts) != 2 || string(opts[0].Purpose) != string(tc.purpose) || opts[0].SourceProfile.ScopeKey != legacyPlanScope || opts[0].SourceProfile.PlanRevision != 4 {
			t.Fatalf("whole-plan source lost the fixed network: %+v", opts)
		}
	}

	// 旧方案只留范围端口时，仍须有同组的明确传输或固定版本。
	review.RocePortIds, review.ComputeNetworks = nil, nil
	if opts := kickoffProfileOptions(branch, *branch.Scope, assignment, profile, links, workspace, &ip); len(opts) != 0 {
		t.Fatalf("unclassified Ethernet was projected as RoCEv2: %+v", opts)
	}
	version := 2
	links[0].PlanningRoceVersion = &version
	if opts := kickoffProfileOptions(branch, *branch.Scope, assignment, profile, links, workspace, &ip); len(opts) != 2 {
		t.Fatalf("explicit fixed v2 links were lost: %+v", opts)
	}
}

func TestReleasedRocePreservesPFCSetsAndSwitchMode(t *testing.T) {
	leaf, host := scopeDevice("switch", "compute_leaf", ""), scopeDevice("server", "gpu_server", "")
	first, second := scopeWire(leaf, host, "roce", "roce", "ethernet"), scopeWire(leaf, host, "roce", "roce", "ethernet")
	first.PlanningFabricType, second.PlanningFabricType = "compute", "compute"
	first.PlanningNetworkGroup, second.PlanningNetworkGroup = "first", "second"
	ecn, one := false, 3
	n := k.KickoffRoceSetting{Purpose: planningCompute, NetworkGroup: "first", Mode: "lossless", PfcPriorities: &[]int{5, 3}, EcnEnabled: &ecn}
	m := k.KickoffRoceSetting{Purpose: planningCompute, NetworkGroup: "second", Mode: "lossless", PfcPriorities: &[]int{3, 5}}
	plan := &k.KickoffImplementationParameters{Networks: []k.KickoffRoceSetting{n, m}}
	top := planningTopology{scope: &f.FabricPlanScope{Purpose: planningCompute}, confirmedPlan: &k.KickoffPlanningSolution{ImplementationParameters: plan},
		connectionFacts: []cmdb.FabricPlanningLink{first, second}, rocePorts: map[planningCoveredPort]bool{{first.ID, first.A.PortID}: true, {second.ID, second.A.PortID}: true}}
	build := func() f.FabricPlanDeviceTarget {
		a := f.FabricPlanAssignment{Domain: "roce", AssetIds: []uuid.UUID{leaf.AssetID}}
		applyReleasedRoce(&a, top, "lossless-single-ipool")
		return (*a.DeviceTargets)[0]
	}
	device := build()
	q := device.Configuration.Roce
	if device.PolicyConflict != nil || q.Mode != "lossless-single-ipool" || q.PfcPriorities == nil || !slices.Equal(*q.PfcPriorities, []int{3, 5}) || q.EcnEnabled == nil || *q.EcnEnabled {
		t.Fatalf("same priority set or switch mode changed: %+v", device)
	}
	plan.Networks[1].PfcPriority, plan.Networks[1].PfcPriorities = &one, nil
	if build().PolicyConflict == nil {
		t.Fatal("different explicitly required priority sets on the same switch must be reconciled")
	}
	plan.Networks[0].PfcPriorities = &[]int{one}
	if build().PolicyConflict != nil {
		t.Fatal("equivalent scalar and singleton policy caused a conflict")
	}
	plan.Networks[1].Mode = "lossy"
	delete(top.rocePorts, planningCoveredPort{second.ID, second.A.PortID})
	if got := build(); got.PolicyConflict != nil || got.Configuration.Roce.Mode != "lossless-single-ipool" {
		t.Fatal("another port's policy affected the switch target")
	}
}
