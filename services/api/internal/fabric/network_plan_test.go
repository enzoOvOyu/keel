package fabric

import (
	"slices"
	"testing"

	"github.com/google/uuid"
	"keel/services/api/internal/cmdb"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
)

func TestNetworkPlanGroupsAndApplicability(t *testing.T) {
	model, profile, plane := uuid.New(), uuid.New(), uuid.New()
	role := "leaf"
	assets := []cm.CmdbAsset{}
	topology := planningTopology{networkByDevice: map[uuid.UUID]*planningDeviceNetwork{}}
	for range 64 {
		assets = append(assets, cm.CmdbAsset{CiId: uuid.New(), AssetType: "switch", ModelRevisionId: &model, DeviceRole: &role})
		topology.networkByDevice[assets[len(assets)-1].CiId] = &planningDeviceNetwork{routing: true}
	}
	policies := []f.FabricConfigProfile{{ProfileId: profile, Revision: 2, Status: "published", Domain: "baseline", ModelRevisionIds: []uuid.UUID{model}, Roles: []string{"leaf"}, Name: "Pinned baseline"}, {ProfileId: uuid.New(), Revision: 1, Status: "draft", Domain: "baseline"}}
	decisions, e := buildScopedPlanDecisions(assets, f.FabricPlan{}, []f.FabricGeneratePlanDomains{"baseline", "routing"}, policies, f.FabricWorkspace{WorkspaceId: plane}, nil, topology)
	if e != nil || len(decisions) != 2 {
		t.Fatal(e, decisions)
	}
	for _, d := range decisions {
		if len(d.AssetIds) != 64 {
			t.Fatal("scope truncated")
		}
		if d.Domain == "baseline" && (d.SelectedProfileId == nil || *d.SelectedProfileRevision != 2) {
			t.Fatal("unique published version not pinned")
		}
		if d.Domain == "routing" && d.SelectedProfileId != nil {
			t.Fatal("missing policy was invented")
		}
	}
	assignments := planAssignments(decisions)
	if len(assignments) != 1 || len(assignments[0].AssetIds) != 64 {
		t.Fatal("exact members were not retained")
	}
	invalid := f.FabricPlanChoice{DecisionKey: decisions[0].DecisionKey, ProfileId: uuid.New(), ProfileRevision: 1}
	if _, e = buildScopedPlanDecisions(assets, f.FabricPlan{}, []f.FabricGeneratePlanDomains{"baseline", "routing"}, policies, f.FabricWorkspace{WorkspaceId: plane}, []f.FabricPlanChoice{invalid}, topology); e == nil {
		t.Fatal("accepted out-of-scope policy")
	}
	noRole := assets[0]
	noRole.DeviceRole = nil
	plan := f.FabricPlan{Devices: []f.FabricDeviceIntent{{AssetId: noRole.CiId, Role: "leaf"}}}
	if !profileApplies(policies[0], noRole, plan) {
		t.Fatal("ignored existing confirmed role")
	}
	noRole.AssetType = "server"
	if profileApplies(policies[0], noRole, plan) {
		t.Fatal("Cumulus strategy applied to server")
	}
}

func TestNetworkPlanReferencesUseFixedInterfacePurposeAndPlaneID(t *testing.T) {
	terms := planningArchitectureTerms([]string{"NVIDIA DGX B300 System", "NVIDIA GB300 NVL72 Compute Tray", "NVIDIA SN5610"})
	if !slices.Equal(terms, []string{"dgx b300", "gb300 nvl72"}) {
		t.Fatal("separate the exact server and rack-scale official references", terms)
	}
	model, planeA, planeB := uuid.New(), uuid.New(), uuid.New()
	a, b, oob, server := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	assets := []cm.CmdbAsset{
		{CiId: a, AssetType: "switch", ModelRevisionId: &model, ModelName: textPointer("NVIDIA SN5610"), DeviceRole: textPointer("leaf")},
		{CiId: b, AssetType: "switch", ModelRevisionId: &model, ModelName: textPointer("NVIDIA SN5610"), DeviceRole: textPointer("leaf")},
		{CiId: oob, AssetType: "switch", ModelRevisionId: &model, ModelName: textPointer("NVIDIA SN5610")},
	}
	plan := f.FabricPlan{Planes: []f.FabricPlane{
		{PlaneId: planeA, Name: "Compute", Purpose: "compute", Technology: "ethernet"},
		{PlaneId: planeB, Name: "Compute", Purpose: "compute", Technology: "ethernet"},
	},
		Devices: []f.FabricDeviceIntent{{AssetId: a, PlaneId: planeA, Role: "leaf"}, {AssetId: b, PlaneId: planeB, Role: "leaf"}}}
	devices := map[uuid.UUID]cmdb.FabricPlanningDevice{
		a:      {AssetID: a, AssetType: "switch", Role: "leaf"},
		b:      {AssetID: b, AssetType: "switch", Role: "leaf"},
		oob:    {AssetID: oob, AssetType: "switch", Role: "oob_switch"},
		server: {AssetID: server, AssetType: "server", Role: "gpu_compute"},
	}
	end := func(id uuid.UUID, purpose string) cmdb.FabricPlanningEndpoint {
		return cmdb.FabricPlanningEndpoint{FabricPlanningDevice: devices[id], PortID: uuid.New(), Purpose: purpose}
	}
	facts := cmdb.FabricPlanningFacts{Devices: devices, Links: []cmdb.FabricPlanningLink{
		{ID: uuid.New(), Technology: "ethernet", A: end(a, "roce"), B: end(server, "roce")},
		{ID: uuid.New(), Technology: "ethernet", A: end(b, "roce"), B: end(server, "roce")},
		{ID: uuid.New(), Technology: "ethernet", A: end(a, "oob"), B: end(oob, "oob")},
	}}
	w := f.FabricWorkspace{WorkspaceId: uuid.New(), ProjectId: uuid.New()}
	topology := planningTopology{}
	topology.populateNetworkScope(w.WorkspaceId, []uuid.UUID{a, b, oob}, assets, plan, facts)
	decisions, err := buildScopedPlanDecisions(assets, plan, []f.FabricGeneratePlanDomains{"port", "routing", "roce"}, nil, w, nil, topology)
	if err != nil || len(decisions) != 7 {
		t.Fatalf("expected two distinct compute scopes and an OOB port scope, got %d (%v)", len(decisions), err)
	}
	for _, decision := range decisions {
		if len(decision.AssetIds) != 1 || decision.SelectedProfileId == nil {
			t.Fatal("separate planes must each receive a reference candidate", decision)
		}
		if slices.Contains(decision.AssetIds, oob) && decision.Domain != "port" {
			t.Fatal("confirmed OOB purpose escaped its port scope", decision)
		}
		if decision.Domain == "routing" && decision.Options[0].Target.Routing != nil {
			t.Fatal("reference should leave site ASN and neighbors pending", decision)
		}
	}
}

func TestNetworkContextExplicitMemberships(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	plane := uuid.New()
	w := f.FabricWorkspace{WorkspaceId: uuid.New()}
	assets := []cm.CmdbAsset{{CiId: a, AssetType: "switch", DisplayName: "leaf-maybe-oob"}, {CiId: b, AssetType: "switch", DisplayName: "spine-by-name"}}
	plan := f.FabricPlan{Planes: []f.FabricPlane{{PlaneId: plane, Name: "Explicit plane", Purpose: "out_of_band_management", Technology: "ethernet"}}, Devices: []f.FabricDeviceIntent{{AssetId: a, PlaneId: plane, Role: "leaf"}}}
	context := buildNetworkContext(assets, plan, []f.FabricDevicePreparation{{AssetId: a, PortCount: 4, ConnectionCount: 2}, {AssetId: b, PortCount: 1, ConnectionCount: 2}}, w)
	if context.UnclassifiedPlaneCount != 1 || context.UnclassifiedRoleCount != 1 || len(context.Groups) != 2 {
		t.Fatal("names were used to invent grouping", context)
	}
	for _, g := range context.Groups {
		if g.AssetIds[0] == a && (g.PlaneName == nil || *g.PlaneName != "Explicit plane" || g.RegisteredPorts != 4 || g.ConnectionEndpointCount != 2) {
			t.Fatal("explicit membership/count changed", g)
		}
	}
}

func TestNetworkContextKeepsMultiplePlanes(t *testing.T) {
	id, compute, management := uuid.New(), uuid.New(), uuid.New()
	plan := f.FabricPlan{Planes: []f.FabricPlane{{PlaneId: compute, Name: "Compute", Purpose: "compute", Technology: "ethernet"}, {PlaneId: management, Name: "Management", Purpose: "out_of_band_management", Technology: "ethernet"}}, Devices: []f.FabricDeviceIntent{{AssetId: id, PlaneId: compute, Role: "leaf"}, {AssetId: id, PlaneId: management, Role: "management"}}}
	context := buildNetworkContext([]cm.CmdbAsset{{CiId: id}}, plan, []f.FabricDevicePreparation{{AssetId: id, PortCount: 8}}, f.FabricWorkspace{WorkspaceId: uuid.New()})
	if len(context.Groups) != 2 || context.UnclassifiedPlaneCount != 0 {
		t.Fatal("multi-plane membership was collapsed", context)
	}
	for _, g := range context.Groups {
		if len(g.AssetIds) != 1 || g.AssetIds[0] != id || len(g.Roles) != 1 {
			t.Fatal("plane role/membership lost", g)
		}
	}
}

func TestNetworkPlanReusesPortsWithoutAddingComputeDomainsToOOB(t *testing.T) {
	oob, leaf := uuid.New(), uuid.New()
	portProfile := f.FabricConfigProfile{ProfileId: uuid.New(), Revision: 1, Domain: "port", Status: "published", PortDefaults: &f.FabricPortSettings{}}
	assets := []cm.CmdbAsset{
		{CiId: oob, AssetType: "switch", DeviceRole: textPointer("oob-spine")},
		{CiId: leaf, AssetType: "switch", DeviceRole: textPointer("leaf"), DisplayName: "oob-in-name-only"},
	}
	topology := planningTopology{networkByDevice: map[uuid.UUID]*planningDeviceNetwork{leaf: {routing: true, roce: true}}}
	decisions, err := buildScopedPlanDecisions(assets, f.FabricPlan{}, []f.FabricGeneratePlanDomains{"port", "routing", "roce"}, []f.FabricConfigProfile{portProfile}, f.FabricWorkspace{WorkspaceId: uuid.New()}, nil, topology)
	if err != nil || len(decisions) != 4 {
		t.Fatalf("unexpected decisions: %v %v", decisions, err)
	}
	for _, decision := range decisions {
		if decision.Domain != "port" && (len(decision.AssetIds) != 1 || decision.AssetIds[0] != leaf) {
			t.Fatal("OOB entered a compute domain", decision)
		}
	}
	assignments := planAssignments(decisions)
	if len(assignments) != 2 {
		t.Fatal(assignments)
	}
	for _, assignment := range assignments {
		if assignment.PortSelectionSource == nil || *assignment.PortSelectionSource != "confirmed_connections" {
			t.Fatal("selected port profile did not bind confirmed connections", assignment)
		}
	}
}
