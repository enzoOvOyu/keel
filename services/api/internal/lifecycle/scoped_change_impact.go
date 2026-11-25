package lifecycle

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"keel/services/api/internal/iam"
	"keel/services/api/internal/lifecycle/evidence"
	h "keel/services/api/internal/platform/httpapi"
)

type deliveryImpactEvaluation struct {
	current  h.LifecycleDeliveryBaselines
	affected map[impactKey]bool
}

type impactKey struct {
	receipt  uuid.UUID
	revision uuid.UUID
	members  string
}

func newDeliveryImpact(current h.LifecycleDeliveryBaselines) *deliveryImpactEvaluation {
	return &deliveryImpactEvaluation{current: current, affected: map[impactKey]bool{}}
}

// Published receipts declare their authoritative member sets. Unrelated deliveries
// preserve the original check and its frozen source. Planning replacements still
// invalidate the baseline because a new approval can change its coverage.
func (a *deliveryImpactEvaluation) currentFor(ctx context.Context, s *Service, p *iam.Principal, run h.LifecycleRun, phase h.LifecycleDeliveryPhase, targets []evidence.DeliveryTarget) (bool, error) {
	ids := deliveryTargetIDs(targets)
	hash := jsonHash(ids)
	if runHasCurrentSources(run, phase, a.current, hash) {
		return true, nil
	}
	if run.DeliveryBaselines == nil || run.DeliveryMembersHash == nil || *run.DeliveryMembersHash != hash || run.DeliveryWorkspace == nil {
		return false, nil
	}
	prior, current := filterDeliverySources(phase, *run.DeliveryBaselines), filterDeliverySources(phase, a.current)
	if !sameDeliveryBaselines(&h.LifecycleDeliveryBaselines{Planning: prior.Planning}, &h.LifecycleDeliveryBaselines{Planning: current.Planning}) {
		return false, nil
	}
	if *run.DeliveryWorkspace == "network" {
		prior.ProvisionHistory, current.ProvisionHistory = nil, nil
	}
	if *run.DeliveryWorkspace == "baseline" {
		prior.FabricHistory, current.FabricHistory = nil, nil
	}
	for _, history := range []struct {
		previous, next *[]h.LifecycleSource
		owner          EvidenceOwner
	}{
		{prior.FabricHistory, current.FabricHistory, s.Fabric}, {prior.ProvisionHistory, current.ProvisionHistory, s.Provision},
	} {
		for _, source := range changedReceipts(history.previous, history.next) {
			if source.Id == nil || source.RevisionId == nil || history.owner == nil {
				return false, nil
			}
			key := impactKey{receipt: *source.Id, revision: *source.RevisionId, members: hash}
			affected, found := a.affected[key]
			if !found {
				result, err := history.owner.ReadLifecycleEvidence(ctx, *p, evidence.Request{
					Baseline: evidence.Baseline{Kind: string(source.Kind), ID: *source.Id, Layer: "recorded"},
					Scope:    evidence.Scope{AssetIDs: ids}, Domains: []string{"scope"},
				})
				if err != nil {
					if errors.Is(err, iam.Denied) || errors.Is(err, iam.Missing) {
						return false, nil
					}
					return false, err
				}
				affected = len(result.AssetIDs) > 0
				a.affected[key] = affected
			}
			if affected {
				return false, nil
			}
		}
	}
	return true, nil
}

func changedReceipts(previous, next *[]h.LifecycleSource) []h.LifecycleSource {
	type revision struct{ id, version uuid.UUID }
	key := func(source h.LifecycleSource) revision {
		if source.Id == nil || source.RevisionId == nil {
			return revision{}
		}
		return revision{*source.Id, *source.RevisionId}
	}
	var result []h.LifecycleSource
	seen := map[revision]bool{}
	if previous != nil {
		for _, source := range *previous {
			seen[key(source)] = true
		}
	}
	same := map[revision]bool{}
	if next != nil {
		for _, source := range *next {
			ref := key(source)
			if seen[ref] && ref.id != uuid.Nil {
				same[ref] = true
			} else {
				result = append(result, source)
			}
		}
	}
	if previous != nil {
		for _, source := range *previous {
			if !same[key(source)] {
				result = append(result, source)
			}
		}
	}
	return result
}
