package lifecycle

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/lifecycle/evidence"
	h "keel/services/api/internal/platform/httpapi"
)

type fixedQualificationIPAM interface {
	ReadLifecyclePlanningIPAM(context.Context, iam.Principal, evidence.Source, []uuid.UUID) (evidence.Snapshot, error)
}

type rackAssemblyOwner interface {
	ReadLifecycleRackAssembly(context.Context, iam.Principal, uuid.UUID, []uuid.UUID) ([]evidence.DeliveryRackComponent, error)
}

func engineeringEligibility(phase h.LifecycleDeliveryPhase, definition deliveryDefinition, workspace *h.LifecycleEngineeringWorkspace) bool {
	if workspace == nil {
		return eligibility(phase, definition)
	}
	switch definition.key {
	case "rack_assembly":
		return true
	case "facility_power", "facility_cooling":
		return phase != "planning"
	case "physical_links", "ipam":
		return true
	default:
		return eligibility(phase, definition)
	}
}

func (s *Service) readEngineeringIPAM(ctx context.Context, p iam.Principal, b h.LifecycleDeliveryBaselines, targets []evidence.DeliveryTarget) ([]evidence.Record, error) {
	reader, ok := s.Fabric.(fixedQualificationIPAM)
	if !ok || len(targets) == 0 {
		return nil, nil
	}
	source := b.Fabric
	if source == nil {
		source = b.Planning
	}
	snapshot, err := reader.ReadLifecyclePlanningIPAM(ctx, p, nativeSource(source), deliveryTargetIDs(targets))
	if errors.Is(err, iam.Denied) || errors.Is(err, iam.Missing) {
		return nil, nil
	}
	return snapshot.Records, err
}

func (s *Service) readAssemblyForCheck(ctx context.Context, p iam.Principal, run h.LifecycleRun, targets []evidence.DeliveryTarget) ([]evidence.DeliveryRackComponent, []evidence.DeliveryRackComponent, error) {
	owner, ok := s.CMDB.(rackAssemblyOwner)
	racks := facilityRackIDs(targets)
	if !ok || len(racks) == 0 {
		return nil, nil, nil
	}
	b := *run.DeliveryBaselines
	expected, err := owner.ReadLifecycleRackAssembly(ctx, p, *b.Planning.RevisionId, racks)
	if err != nil {
		return nil, nil, err
	}
	source := facilitySource(b, *run.DeliveryPhase)
	if source == nil || source.RevisionId == nil {
		return expected, nil, nil
	}
	actual, err := owner.ReadLifecycleRackAssembly(ctx, p, *source.RevisionId, racks)
	return expected, actual, err
}

func assemblyPairs(in deliveryInputs, phase h.LifecycleDeliveryPhase) deliveryPair {
	out := deliveryPair{reason: "rack_assembly_evidence_missing"}
	type key struct {
		rack, system uuid.UUID
		kind         string
	}
	actual := map[key]evidence.DeliveryRackComponent{}
	for _, row := range in.rackActual {
		actual[key{row.RackID, row.SystemID, row.Kind}] = row
	}
	for _, row := range in.rackExpected {
		if row.Expected == nil {
			continue
		}
		out.inScope = true
		label := row.Label
		target := evidence.DeliveryTarget{ID: row.RackID, Label: label}
		expected := targetRecord(target, "delivery.rack_assembly", "placement", row.References)
		expected.Key += ":" + row.SystemID.String() + ":" + row.Kind
		expected.Value = evidence.Value{Number: pointer(float64(*row.Expected)), Unit: "count", Text: &row.Kind}
		right := missingSide(expected)
		if phase == "planning" {
			count := float64(row.Planned)
			right.Value, right.Evidence, right.State = evidence.Value{Number: &count, Unit: "count", Text: &row.Kind}, row.PlannedReferences, "present"
		} else if result, exists := actual[key{row.RackID, row.SystemID, row.Kind}]; exists {
			count := float64(result.Recorded)
			right.Value, right.Evidence = evidence.Value{Number: &count, Unit: "count", Text: &row.Kind}, result.References
			if result.Complete {
				right.State = "present"
			}
		}
		out.add(expected, right)
	}
	return out
}

func networksPlannedOnly(rule string, targets []evidence.DeliveryTarget, records []evidence.Record, plan h.LifecycleSource) deliveryPair {
	out := deliveryPair{inScope: len(targets) > 0, reason: "planning_data_missing"}
	withEvidence := map[uuid.UUID]bool{}
	for _, recorded := range records {
		withEvidence[recorded.Subject.AssetID] = true
		for _, id := range recorded.AssetMembers {
			withEvidence[id] = true
		}
		expected := recorded
		expected.Value = evidence.Value{Boolean: pointer(true)}
		right := recorded
		if recorded.State == "present" {
			right.Outcome = "matched"
		}
		if recorded.State == "conflict" {
			right.Outcome = "identity_conflict"
		}
		out.add(expected, right)
	}
	for _, device := range targets {
		if device.Group != "network" || withEvidence[device.ID] {
			continue
		}
		expected := targetRecord(device, rule, ruleDomain(rule), deliverySourceRef(plan, "kickoff"))
		out.add(expected, missingSide(expected))
	}
	return out
}

func ruleDomain(rule string) string {
	domain, _, _ := strings.Cut(rule, ".")
	return domain
}

func addMissingLinkEvidence(pair *deliveryPair, rule string, targets []evidence.DeliveryTarget, plan h.LifecycleSource) {
	hasPlan := map[uuid.UUID]bool{}
	for _, item := range pair.left {
		hasPlan[item.Subject.AssetID] = true
		for _, id := range item.AssetMembers {
			hasPlan[id] = true
		}
	}
	for _, target := range targets {
		if !hasPlan[target.ID] {
			subject := targetRecord(target, rule, ruleDomain(rule), deliverySourceRef(plan, "kickoff"))
			subject.State = "unknown"
			pair.add(subject, missingSide(subject))
			pair.inScope = true
		}
	}
}

func rowScopeForTarget(target evidence.DeliveryTarget) h.LifecycleDeliveryScope {
	if target.RackID == nil {
		return h.LifecycleDeliveryScope{Type: "unplaced"}
	}
	return h.LifecycleDeliveryScope{Type: "rack", Id: target.RackID, Label: textRef(target.RackLabel)}
}

func currentFacilityCheck(plan *h.LifecycleQualificationPlan, run h.LifecycleRun, observationIDs []uuid.UUID, check string) bool {
	if !slices.Contains([]string{"facility_power", "facility_cooling"}, check) {
		return true
	}
	return (plan == nil && run.QualificationPlanId == nil || plan != nil && run.QualificationPlanId != nil && *run.QualificationPlanId == plan.Id) &&
		slices.Equal(observationIDs, ids(run.FacilityObservationIds))
}
