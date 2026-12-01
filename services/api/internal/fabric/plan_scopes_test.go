package fabric

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"keel/services/api/internal/cmdb"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
)

func TestPlanningScopeUsesOnlyItsRolesLinksAndPorts(t *testing.T) {
	leaf := scopeDevice("switch", "compute_leaf", "")
	spine := scopeDevice("switch", "compute_spine", "")
	management := scopeDevice("switch", "oob_switch", "")
	facts := scopeFacts(leaf, spine, management)
	dataWire := scopeWire(leaf, spine, "roce", "roce", "ethernet")
	managementWire := scopeWire(leaf, management, "oob", "oob", "ethernet")
	facts.Links = []cmdb.FabricPlanningLink{dataWire, managementWire}
	compute, oob := uuid.New(), uuid.New()
	plan := f.FabricPlan{
		WorkspaceRevision: 1,
		Planes: []f.FabricPlane{
			{PlaneId: compute, Name: "Compute", Purpose: "compute", Technology: "ethernet"},
			{PlaneId: oob, Name: "OOB", Purpose: "out_of_band_management", Technology: "ethernet"},
		},
		Devices: []f.FabricDeviceIntent{
			{AssetId: leaf.AssetID, PlaneId: compute, Role: "leaf"},
			{AssetId: spine.AssetID, PlaneId: compute, Role: "spine"},
			{AssetId: leaf.AssetID, PlaneId: oob, Role: "oob_switch"},
			{AssetId: management.AssetID, PlaneId: oob, Role: "oob_switch"},
		},
	}
	ids := []uuid.UUID{leaf.AssetID, spine.AssetID, management.AssetID}
	w := f.FabricWorkspace{WorkspaceId: uuid.New(), Revision: 1}
	topology := planningTopology{connectionFacts: facts.Links}
	topology.populateNetworkScope(w.WorkspaceId, ids, nil, plan, facts)
	scopes := topology.planScopes(w.WorkspaceId)
	if len(scopes) != 2 {
		t.Fatalf("expected separate explicit plane scopes, got %#v", scopes)
	}
	for _, scope := range scopes {
		if len(scope.AssetIds) != 2 || !slices.Contains(scope.AssetIds, leaf.AssetID) {
			t.Fatalf("shared CI must be present in both scopes: %#v", scope.AssetIds)
		}
		assets := []cm.CmdbAsset{}
		for _, id := range scope.AssetIds {
			assets = append(assets, cm.CmdbAsset{CiId: id, AssetType: "switch"})
		}
		selected, err := topology.forPlanScope(w, &scope.ScopeKey, scope.AssetIds, assets, plan)
		if err != nil {
			t.Fatal(err)
		}
		isCompute := *scope.PlaneId == compute
		port, role := managementWire.A.PortID, "oob_switch"
		if isCompute {
			port, role = dataWire.A.PortID, "leaf"
		}
		if len(selected.connectionFacts) != 1 {
			t.Fatalf("scoped plan lost members or retained sibling links: %#v", selected.connectionFacts)
		}
		if selected.Connections != 1 || !slices.Equal(selected.Ports[leaf.AssetID], []uuid.UUID{port}) {
			t.Fatalf("scope included sibling physical wires: %#v", selected.Ports[leaf.AssetID])
		}
		if got := (*selected.scopePorts(scope.AssetIds))[leaf.AssetID.String()]; !slices.Equal(got, []uuid.UUID{port}) {
			t.Fatalf("incorrect saved exact port IDs: %v", got)
		}
		if selected.roceApplicable(leaf.AssetID) != isCompute || selected.routingApplicable(leaf.AssetID) != isCompute {
			t.Fatal("one network's routing or RoCE applicability leaked into another")
		}
		if !slices.Equal(selected.decisionRoles(cm.CmdbAsset{CiId: leaf.AssetID}, plan), []string{role}) {
			t.Fatal("roles were read from outside the selected plane")
		}
		decisions, err := buildScopedPlanDecisions(assets, plan, []f.FabricGeneratePlanDomains{"port", "routing", "roce"}, nil, w, nil, selected)
		if err != nil {
			t.Fatal(err)
		}
		for _, decision := range decisions {
			if !strings.HasPrefix(decision.DecisionKey, scope.ScopeKey+":") || !isCompute && decision.Domain != "port" {
				t.Fatalf("unscoped decision: %#v", decision)
			}
		}
		wrong := []uuid.UUID{scope.AssetIds[0], uuid.New()}
		if _, err := topology.forPlanScope(w, &scope.ScopeKey, wrong, assets, plan); err == nil {
			t.Fatal("foreign asset list passed fixed scope validation")
		}
	}
}

func TestPlanningScopeConfirmationKeepsSiblingAndLegacyTargets(t *testing.T) {
	work := f.FabricWorkspace{WorkspaceId: uuid.New(), Revision: 7, CmdbRevisionId: uuid.New()}
	shared, residual, secondary := uuid.New(), uuid.New(), uuid.New()
	branch := func(key string, ids ...uuid.UUID) f.FabricImplementationPlan {
		scopes := map[string][]uuid.UUID{"port": ids}
		return f.FabricImplementationPlan{CmdbRevisionId: work.CmdbRevisionId, TargetAssetIds: ids, Domains: []f.FabricImplementationPlanDomains{"port"},
			DomainScopes: &scopes, Assignments: []f.FabricPlanAssignment{{DecisionKey: key, Domain: "port", AssetIds: ids}},
			Advice: []f.FabricPlanAdvice{{DecisionKey: key}}, AiStatus: "not_requested"}
	}
	old := branch("port:old", shared, residual)
	previous := f.FabricPlan{WorkspaceRevision: work.Revision, Revision: 10, Implementation: &old}
	computeScope := f.FabricPlanScope{ScopeKey: "compute-key", AssetIds: []uuid.UUID{shared}}
	compute := branch("compute-key:port:compute", shared)
	entries := nextScopedImplementations(previous, work, &computeScope, &compute, 11)
	if len(entries) != 2 {
		t.Fatalf("first scoped confirmation lost the residual: %#v", entries)
	}
	legacy := entries[slices.IndexFunc(entries, func(v f.FabricScopedImplementation) bool { return v.ScopeKey == legacyPlanScope })]
	if legacy.PlanRevision != 10 || !slices.Equal(legacy.Implementation.TargetAssetIds, []uuid.UUID{residual}) ||
		!slices.Equal(legacy.Implementation.Assignments[0].AssetIds, []uuid.UUID{residual}) {
		t.Fatal("prior out-of-scope asset or its assignment disappeared")
	}
	oobScope := f.FabricPlanScope{ScopeKey: "oob-key", AssetIds: []uuid.UUID{shared, secondary}}
	oob := branch("oob-key:port:oob", shared, secondary)
	previous.Revision = 11
	previous.ScopePlans = &entries
	previous.Implementation = aggregateScopedImplementations(entries, work.CmdbRevisionId)
	entries = nextScopedImplementations(previous, work, &oobScope, &oob, 12)
	if len(entries) != 3 {
		t.Fatal("second confirmation replaced outside scope plans")
	}
	current := f.FabricPlan{WorkspaceRevision: work.Revision, Revision: 12, ScopePlans: &entries}
	if found := implementationInScope(current, work, &computeScope.ScopeKey); found == nil || found.Assignments[0].DecisionKey != compute.Assignments[0].DecisionKey {
		t.Fatal("earlier Compute confirmation could not be restored")
	}
	flat := aggregateScopedImplementations(entries, work.CmdbRevisionId)
	if len(flat.TargetAssetIds) != 3 || len(flat.Assignments) != 3 || len(planningDomainScope(flat, "port")) != 3 || len(flat.Advice) != 3 {
		t.Fatalf("flat projection lost or duplicated scope members: %#v", flat)
	}
	again := nextScopedImplementations(current, work, &oobScope, &oob, 13)
	for _, entry := range again {
		want := int64(13)
		switch entry.ScopeKey {
		case legacyPlanScope:
			want = 10
		case computeScope.ScopeKey:
			want = 11
		}
		if entry.PlanRevision != want {
			t.Errorf("%s confirmation revision = %d, want %d", entry.ScopeKey, entry.PlanRevision, want)
		}
	}
}

func TestPlanningScopeRejectsEffectivePortOutsideFixedCoverage(t *testing.T) {
	asset, connected, other := uuid.New(), uuid.New(), uuid.New()
	foreign := []f.FabricPortConfig{{PortId: other}}
	local := []f.FabricPortConfig{{PortId: connected}}
	profile := f.FabricConfigProfile{Target: f.FabricNetworkConfiguration{Ports: &foreign}}
	a := f.FabricPlanAssignment{Domain: "port"}
	if scopeContainsEffectivePorts(a, profile, asset, []uuid.UUID{connected}) {
		t.Fatal("scope accepted a foreign profile port")
	}
	a.DeviceTargets = &[]f.FabricPlanDeviceTarget{{AssetId: asset, Configuration: &f.FabricNetworkConfiguration{Ports: &local}}}
	if !scopeContainsEffectivePorts(a, profile, asset, []uuid.UUID{connected}) {
		t.Fatal("connected scoped port was not usable as a per-device target")
	}
}

func TestPlanningScopeSeedsAuthorizedLegacyOverrides(t *testing.T) {
	asset, localPort, siblingPort := uuid.New(), uuid.New(), uuid.New()
	profile := uuid.New()
	w := f.FabricWorkspace{Revision: 3, CmdbRevisionId: uuid.New()}
	routing := f.FabricRoutingConfig{}
	lossless := f.FabricRoCEConfig{Mode: "lossless"}
	ports := []uuid.UUID{localPort, siblingPort}
	overrides := []f.FabricPortConfig{{PortId: localPort}, {PortId: siblingPort}}
	old := f.FabricPlan{WorkspaceRevision: w.Revision, Implementation: &f.FabricImplementationPlan{
		CmdbRevisionId: w.CmdbRevisionId,
		TargetAssetIds: []uuid.UUID{asset},
		Assignments: []f.FabricPlanAssignment{
			{DecisionKey: "baseline:old", Domain: "baseline", ProfileId: profile, ProfileRevision: 1, AssetIds: []uuid.UUID{asset},
				DeviceTargets: &[]f.FabricPlanDeviceTarget{{AssetId: asset, Configuration: &f.FabricNetworkConfiguration{Baseline: &f.FabricBaselineConfig{Hostname: textPointer("original-leaf")}}}}},
			{DecisionKey: "routing:old", Domain: "routing", ProfileId: profile, ProfileRevision: 1, AssetIds: []uuid.UUID{asset},
				Configuration: &f.FabricNetworkConfiguration{Routing: &routing}},
			{DecisionKey: "roce:old", Domain: "roce", ProfileId: profile, ProfileRevision: 1, AssetIds: []uuid.UUID{asset},
				Configuration: &f.FabricNetworkConfiguration{Roce: &lossless}},
			{DecisionKey: "port:old", Domain: "port", ProfileId: profile, ProfileRevision: 1, AssetIds: []uuid.UUID{asset},
				DeviceTargets: &[]f.FabricPlanDeviceTarget{{AssetId: asset, PortIds: &ports, Configuration: &f.FabricNetworkConfiguration{Ports: &overrides}}}},
		},
	}}
	key := "new-scope"
	topology := planningTopology{
		scope: &f.FabricPlanScope{ScopeKey: key, AssetIds: []uuid.UUID{asset}},
	}
	topology.Ports = map[uuid.UUID][]uuid.UUID{asset: {localPort}}
	topology.networkByDevice = map[uuid.UUID]*planningDeviceNetwork{asset: {routing: true, roce: true}}
	topology.legacyRouting = map[uuid.UUID]bool{asset: true}
	inherited := priorPlanForSelection(old, w, &key, topology)
	if len(inherited.Implementation.Assignments) != 4 || inherited.Implementation.Assignments[0].DeviceTargets == nil ||
		inherited.Implementation.Assignments[1].Configuration.Routing == nil || inherited.Implementation.Assignments[2].Configuration.Roce == nil {
		t.Fatal("compatible fixed device parameters were lost during the first scoped split")
	}
	portTarget := (*inherited.Implementation.Assignments[3].DeviceTargets)[0]
	if !slices.Equal(*portTarget.PortIds, []uuid.UUID{localPort}) || len(*portTarget.Configuration.Ports) != 1 || (*portTarget.Configuration.Ports)[0].PortId != localPort {
		t.Fatal("legacy port overrides were carried into a different scope")
	}
	if len(*(*old.Implementation.Assignments[3].DeviceTargets)[0].PortIds) != 2 {
		t.Fatal("scoping mutated the historical flat implementation")
	}
	delete(topology.legacyRouting, asset)
	inherited = priorPlanForSelection(old, w, &key, topology)
	if slices.ContainsFunc(inherited.Implementation.Assignments, func(a f.FabricPlanAssignment) bool { return a.Domain == "routing" }) {
		t.Fatal("old site routing was copied despite ambiguous membership")
	}
}

func TestConfirmFabricRetainsUnwiredRoleTargets(t *testing.T) {
	wired, unwired, fabricID := uuid.New(), uuid.New(), uuid.New()
	ids := []uuid.UUID{wired, unwired}
	fallback := f.FabricPlanScope{ScopeKey: "role", Purpose: "storage", AssetIds: ids,
		NetworkGroups: []f.FabricReviewNetworkGroup{{AssetIds: ids}}}
	previous := f.FabricPlan{WorkspaceRevision: 1, ScopePlans: &[]f.FabricScopedImplementation{
		{ScopeKey: "role", Scope: &fallback, Implementation: f.FabricImplementationPlan{TargetAssetIds: ids}},
	}}
	explicit := f.FabricPlanScope{ScopeKey: "fabric", Purpose: "storage", FabricId: &fabricID, AssetIds: []uuid.UUID{wired}}
	branches := nextScopedImplementations(previous, f.FabricWorkspace{Revision: 1}, &explicit,
		&f.FabricImplementationPlan{TargetAssetIds: explicit.AssetIds}, 2)
	if len(branches) != 2 || !slices.Equal(branches[1].Scope.AssetIds, []uuid.UUID{unwired}) ||
		!slices.Equal(branches[1].Scope.NetworkGroups[0].AssetIds, []uuid.UUID{unwired}) ||
		!slices.Equal(branches[1].Implementation.TargetAssetIds, []uuid.UUID{unwired}) ||
		len(fallback.AssetIds) != 2 {
		t.Fatalf("overlap or lost role-only target: %#v", branches)
	}
}
