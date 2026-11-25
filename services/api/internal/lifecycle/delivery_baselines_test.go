package lifecycle

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/lifecycle/evidence"
	h "keel/services/api/internal/platform/httpapi"
)

type newerPlanningFixture struct {
	lifecycleOwnerFixture
	current uuid.UUID
}

func (o newerPlanningFixture) ReadLifecyclePlanningSource(ctx context.Context, p iam.Principal, release *uuid.UUID) (evidence.Source, error) {
	if release != nil {
		return o.lifecycleOwnerFixture.ReadLifecyclePlanningSource(ctx, p, release)
	}
	return evidence.Source{ID: o.current, Kind: "cmdb_revision", RevisionID: &o.current}, nil
}

func TestDeliveryScopeKeepsItsPublishedPlanningRevision(t *testing.T) {
	project := uuid.New()
	previous, current, installed := uuid.New(), uuid.New(), uuid.New()
	delivery, release := uuid.New(), uuid.New()
	planning := lifecycleOwnerFixture{project: project, release: evidence.Source{
		ID: release, Kind: "cmdb_revision", RevisionID: &previous,
	}}
	actual := evidence.Source{ID: delivery, Kind: "provision_delivery", RevisionID: &installed, ReleaseID: &release}
	provision := lifecycleOwnerFixture{project: project, release: actual,
		snapshots: map[uuid.UUID]evidence.Snapshot{delivery: {Source: actual}},
	}
	svc := Service{Kickoff: newerPlanningFixture{lifecycleOwnerFixture: planning, current: current}, Provision: provision}
	p := iam.Principal{ProjectID: &project}
	projectBaseline, err := svc.chooseDeliveryBaselines(t.Context(), &p, h.LifecycleDeliveryScope{Type: "project"})
	if err != nil || projectBaseline.Planning == nil || *projectBaseline.Planning.RevisionId != current || projectBaseline.Provision != nil {
		t.Fatalf("current project selected the historical delivery: %+v, %v", projectBaseline, err)
	}
	scope := h.LifecycleDeliveryScope{Type: "provision_delivery", Id: &delivery}
	exact, err := svc.chooseDeliveryBaselines(t.Context(), &p, scope)
	if err != nil || exact.Planning == nil || *exact.Planning.RevisionId != previous || exact.Provision == nil ||
		*exact.Provision.RevisionId != installed || exact.ProvisionHistory == nil || len(*exact.ProvisionHistory) != 1 {
		t.Fatalf("explicit delivery did not resolve its own baseline: %+v, %v", exact, err)
	}
	p.ProjectID = pointer(uuid.New())
	if _, err = svc.chooseDeliveryBaselines(t.Context(), &p, scope); !errors.Is(err, iam.Denied) {
		t.Fatalf("delivery crossed the project scope: %v", err)
	}
}
