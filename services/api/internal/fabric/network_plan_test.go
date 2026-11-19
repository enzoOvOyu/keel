package fabric

import (
	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
	"testing"
)

func TestNetworkPlanGroupsAndApplicability(t *testing.T) {
	model, profile, plane := uuid.New(), uuid.New(), uuid.New()
	role := "leaf"
	assets := []cm.CmdbAsset{}
	for range 64 {
		assets = append(assets, cm.CmdbAsset{CiId: uuid.New(), AssetType: "switch", ModelRevisionId: &model, DeviceRole: &role})
	}
	policies := []f.FabricConfigProfile{{ProfileId: profile, Revision: 2, Status: "published", Domain: "baseline", ModelRevisionIds: []uuid.UUID{model}, Roles: []string{"leaf"}, Name: "Pinned baseline"}, {ProfileId: uuid.New(), Revision: 1, Status: "draft", Domain: "baseline"}}
	decisions, e := buildPlanDecisions(assets, f.FabricPlan{}, []f.FabricGeneratePlanDomains{"baseline", "routing"}, policies, f.FabricWorkspace{WorkspaceId: plane}, nil)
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
	if _, e = buildPlanDecisions(assets, f.FabricPlan{}, []f.FabricGeneratePlanDomains{"baseline", "routing"}, policies, f.FabricWorkspace{WorkspaceId: plane}, []f.FabricPlanChoice{invalid}); e == nil {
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
	decisions, err := buildPlanDecisions(assets, f.FabricPlan{}, []f.FabricGeneratePlanDomains{"port", "routing", "roce"}, []f.FabricConfigProfile{portProfile}, f.FabricWorkspace{WorkspaceId: uuid.New()}, nil)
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
