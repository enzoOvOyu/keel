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
