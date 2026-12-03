package kickoff

import (
	"testing"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/ports"
)

func TestSameRelationPlanIntentIgnoresRevisionsAndDisplayText(t *testing.T) {
	asset, rack := uuid.New(), uuid.New()
	a := ports.ImportRelationPlan{
		Action:               "add",
		OwnerID:              &asset,
		Summary:              "node → rack",
		Revisions:            map[string]int64{asset.String(): 4, rack.String(): 8},
		Placement:            &cm.CmdbPlacementCreate{AssetCiId: openapi_types.UUID(asset), RackCiId: openapi_types.UUID(rack), UStart: 1, UHeight: 10, MountingFace: cm.CmdbPlacementCreateMountingFaceBoth},
		EndPlacementRevision: 2,
	}
	b := a
	b.Revisions = map[string]int64{asset.String(): 5, rack.String(): 9}
	b.EndPlacementRevision = 3
	b.Summary = "renamed display summary"
	b.Previous = "renamed previous display text"
	if !sameRelationPlanIntent(a, b) {
		t.Fatal("revision-only refresh changed the frozen relation intent")
	}
	b.Placement = &cm.CmdbPlacementCreate{AssetCiId: openapi_types.UUID(asset), RackCiId: openapi_types.UUID(rack), UStart: 2, UHeight: 10, MountingFace: cm.CmdbPlacementCreateMountingFaceBoth}
	if sameRelationPlanIntent(a, b) {
		t.Fatal("changed placement geometry must require review")
	}
}

func TestSameRelationPlanIntentRequiresStableConnectionEndpointsAndAction(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	plan := ports.ImportRelationPlan{Action: "add", Summary: "a ↔ b", Revisions: map[string]int64{a.String(): 3}, Connection: &cm.CmdbConnectionCreate{ATerminationPointCiId: openapi_types.UUID(a), ZTerminationPointCiId: openapi_types.UUID(b)}}
	changedEndpoint := plan
	changedEndpoint.Connection = &cm.CmdbConnectionCreate{ATerminationPointCiId: openapi_types.UUID(b), ZTerminationPointCiId: openapi_types.UUID(a)}
	if sameRelationPlanIntent(plan, changedEndpoint) {
		t.Fatal("changed connection endpoint order must not be refreshed silently")
	}
	changedAction := plan
	changedAction.Action = "replace"
	if sameRelationPlanIntent(plan, changedAction) {
		t.Fatal("changed relation action must require review")
	}
}

func TestChangedRelationRevisionIDsSkipsReceiptLookupWhenStable(t *testing.T) {
	idA, idB := uuid.NewString(), uuid.NewString()
	frozen := map[string]int64{idA: 3, idB: 8}
	if got := changedRelationRevisionIDs(frozen, map[string]int64{idA: 3, idB: 8}); len(got) != 0 {
		t.Fatalf("stable revisions should need no receipts, got %v", got)
	}
	got := changedRelationRevisionIDs(frozen, map[string]int64{idA: 4, idB: 8})
	if len(got) != 1 || got[0] != idA {
		t.Fatalf("receipt lookup should be limited to changed CI IDs, got %v", got)
	}
}

func TestGeneratedRelationCanReuseOnlyTheConfirmedEndpoints(t *testing.T) {
	generation, ownerA, ownerB, portA, portB, connection := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	candidate := reviewCandidate{Generation: &generation, Content: map[string]any{
		"entity_type": "physical_connection",
		"attributes":  map[string]any{"endpoint_a": "server/eth1", "endpoint_b": "leaf/port7"},
	}}
	frozen := ports.ImportRelationPlan{SourceEndpoints: []ports.SourceEndpoint{
		{AssetID: ownerA, Name: "server/eth1", PortID: &portA},
		{AssetID: ownerB, Name: "port7"},
	}}
	fresh := ports.ImportRelationPlan{
		EndpointOwners: [2]uuid.UUID{ownerA, ownerB},
		Connection: &cm.CmdbConnectionCreate{
			ATerminationPointCiId: portA, ZTerminationPointCiId: portB, FactState: "planned", ConnectionType: "physical",
		},
		NoChangeCIID: &connection,
		Revisions:    map[string]int64{ownerA.String(): 1, ownerB.String(): 1, portA.String(): 1, portB.String(): 1, connection.String(): 1},
	}
	if !equivalentPlanningRelationReuse(candidate, frozen, fresh) {
		t.Fatal("the confirmed connection must be reusable when the missing endpoint resolves")
	}
	fresh.NoChangeCIID = nil
	if !equivalentPlanningRelationReuse(candidate, frozen, fresh) {
		t.Fatal("the confirmed connection must be creatable after the missing endpoint resolves")
	}
	fresh.EndpointOwners = [2]uuid.UUID{ownerB, ownerA}
	if equivalentPlanningRelationReuse(candidate, frozen, fresh) {
		t.Fatal("a same-named port on the opposite owner is a different connection")
	}
	fresh.EndpointOwners = [2]uuid.UUID{ownerA, ownerB}
	fresh.Connection.ATerminationPointCiId = uuid.New()
	if equivalentPlanningRelationReuse(candidate, frozen, fresh) {
		t.Fatal("the previously resolved stable endpoint must be retained")
	}
}

func TestPlacementReplacementPlansCloseAllOldRowsBeforeCreatingNewRows(t *testing.T) {
	asset, rack, placement := uuid.New(), uuid.New(), uuid.New()
	plan := ports.ImportRelationPlan{
		Action:               "replace",
		OwnerID:              &asset,
		EndPlacementID:       &placement,
		EndPlacementRevision: 3,
		Revisions:            map[string]int64{asset.String(): 8, rack.String(): 5},
		Placement:            &cm.CmdbPlacementCreate{AssetCiId: openapi_types.UUID(asset), RackCiId: openapi_types.UUID(rack), UStart: 11, UHeight: 10, MountingFace: cm.CmdbPlacementCreateMountingFaceBoth},
	}
	closePlan, createPlan, ok := placementReplacementPhases(plan)
	if !ok {
		t.Fatal("explicit planned placement replacement was not split")
	}
	if closePlan.Action != "remove" || closePlan.EndPlacementID == nil || *closePlan.EndPlacementID != placement || closePlan.Placement != nil {
		t.Fatalf("close phase changed old placement identity: %#v", closePlan)
	}
	if createPlan.Action != "add" || createPlan.EndPlacementID != nil || createPlan.Placement == nil || createPlan.Placement.UStart != 11 {
		t.Fatalf("create phase did not preserve reviewed destination: %#v", createPlan)
	}
	if createPlan.Revisions[asset.String()] != 8 || createPlan.Revisions[rack.String()] != 5 {
		t.Fatal("split phase did not retain the frozen baseline for intra-chunk revision advancement")
	}
}

func TestReceiptTrailCoversOnlyContiguousSameImportAdvances(t *testing.T) {
	tests := []struct {
		name    string
		frozen  int64
		current int64
		trail   []int64
		want    bool
	}{
		{name: "two prior chunks", frozen: 4, current: 6, trail: []int64{5, 6}, want: true},
		{name: "older same-import history is before frozen", frozen: 4, current: 6, trail: []int64{2, 3, 4, 5, 6}, want: true},
		{name: "older history does not fill a gap after frozen", frozen: 4, current: 7, trail: []int64{2, 3, 5, 7}, want: false},
		{name: "no change receipt between writes", frozen: 4, current: 6, trail: []int64{4, 5, 5, 6}, want: true},
		{name: "external update before first chunk", frozen: 4, current: 6, trail: []int64{6}, want: false},
		{name: "external update between chunks", frozen: 4, current: 7, trail: []int64{5, 7}, want: false},
		{name: "external update after last chunk", frozen: 4, current: 6, trail: []int64{5}, want: false},
		{name: "no receipt", frozen: 4, current: 5, trail: nil, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := receiptTrailCovers(tt.frozen, tt.current, tt.trail); got != tt.want {
				t.Fatalf("receiptTrailCovers(%d, %d, %v) = %t, want %t", tt.frozen, tt.current, tt.trail, got, tt.want)
			}
		})
	}
}
