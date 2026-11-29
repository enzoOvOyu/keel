package lifecycle

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/lifecycle/evidence"
	h "keel/services/api/internal/platform/httpapi"
)

type deliveryStageEvidence struct {
	left, right, actual evidence.Snapshot
	receipts            map[uuid.UUID]h.LifecycleSource
}

func deliverySourceRef(source h.LifecycleSource, system string) []evidence.Reference {
	if source.Id == nil {
		return nil
	}
	ref := evidence.Reference{System: system, Kind: string(source.Kind), ID: *source.Id, ObservedAt: source.CapturedAt}
	if source.RevisionId != nil {
		ref.SourceRevision = source.RevisionId.String()
	}
	if source.Hash != nil {
		ref.Hash = *source.Hash
	}
	return []evidence.Reference{ref}
}

func (s *Service) readDeliveryStage(ctx context.Context, p iam.Principal, owner EvidenceOwner, history *[]h.LifecycleSource, targets []evidence.DeliveryTarget, domain string, cmdbDomains []string) (deliveryStageEvidence, error) {
	out := deliveryStageEvidence{receipts: map[uuid.UUID]h.LifecycleSource{}}
	if history == nil || len(targets) == 0 {
		return out, nil
	}
	uncovered := deliveryIDSet(deliveryTargetIDs(targets))
	for _, receipt := range *history {
		selected := make([]uuid.UUID, 0, len(uncovered))
		for _, t := range targets {
			if uncovered[t.ID] {
				selected = append(selected, t.ID)
			}
		}
		if len(selected) == 0 {
			break
		}
		req := evidence.Request{
			Baseline: evidence.Baseline{Kind: string(receipt.Kind), ID: *receipt.Id, Layer: "observed"},
			Side:     "right", Scope: evidence.Scope{AssetIDs: selected}, Domains: []string{domain},
		}
		right, err := owner.ReadLifecycleEvidence(ctx, p, req)
		if errors.Is(err, iam.Missing) || errors.Is(err, iam.Denied) {
			continue
		}
		if err != nil {
			return out, err
		}
		delivered := make([]uuid.UUID, 0, len(right.AssetIDs))
		for _, id := range right.AssetIDs {
			if uncovered[id] {
				delivered = append(delivered, id)
				out.receipts[id] = receipt
				delete(uncovered, id)
			}
		}
		if len(delivered) == 0 {
			continue
		}
		req.Scope.AssetIDs = delivered
		req.Side = "left"
		left, err := owner.ReadLifecycleEvidence(ctx, p, req)
		if err != nil {
			return out, err
		}
		// 实际事实只能来自本对象的合格交付版本。后发的其他批次不能覆盖原对象。
		actual, err := s.CMDB.ReadLifecycleEvidence(ctx, p, evidence.Request{
			Baseline: evidence.Baseline{Kind: "cmdb_revision", ID: *receipt.RevisionId, Layer: "observed"},
			Scope:    req.Scope, Domains: cmdbDomains, Side: "right",
		})
		if err != nil && !errors.Is(err, iam.Missing) && !errors.Is(err, iam.Denied) {
			return out, err
		}
		out.left.Records = append(out.left.Records, left.Records...)
		out.right.Records = append(out.right.Records, right.Records...)
		out.actual.Records = append(out.actual.Records, actual.Records...)
	}
	return out, nil
}

type deliveryInputs struct {
	targets, networkTargets, computeTargets []evidence.DeliveryTarget
	planning, expected                      evidence.Snapshot
	fabric, provision                       deliveryStageEvidence
	tests                                   []h.LifecycleTestEvidence
	facilityCriteria                        []h.LifecycleFacilityCriterion
	facilityPlanID                          *uuid.UUID
	facilityObservations                    []h.LifecycleFacilityObservation
	facilitySubjects                        []evidence.DeliveryTarget
	rackExpected, rackActual                []evidence.DeliveryRackComponent
	ipPlan                                  []evidence.Record
	workspace                               *h.LifecycleEngineeringWorkspace
	phase                                   h.LifecycleDeliveryPhase
}

func (s *Service) loadDeliveryInputs(ctx context.Context, p iam.Principal, run h.LifecycleRun) (deliveryInputs, error) {
	var in deliveryInputs
	b := *run.DeliveryBaselines
	targets, _, err := s.targetsForWorkspace(ctx, &p, b, *run.DeliveryScope, run.DeliveryWorkspace)
	if err != nil {
		return in, err
	}
	if hash := jsonHash(deliveryTargetIDs(targets)); run.DeliveryMembersHash == nil || *run.DeliveryMembersHash != hash {
		return in, failure(409, "DELIVERY_SCOPE_CHANGED", "The frozen delivery target set could not be reproduced.")
	}
	in.targets, in.workspace, in.phase = targets, run.DeliveryWorkspace, *run.DeliveryPhase
	if len(targets) == 0 {
		return in, nil
	}
	for _, item := range targets {
		switch item.Group {
		case "network":
			in.networkTargets = append(in.networkTargets, item)
		case "compute":
			in.computeTargets = append(in.computeTargets, item)
		}
	}
	group, groupCtx := errgroup.WithContext(ctx)
	group.Go(func() error {
		var err error
		in.planning, err = s.CMDB.ReadLifecycleEvidence(groupCtx, p, evidence.Request{
			Baseline: evidence.Baseline{Kind: "cmdb_revision", ID: *b.Planning.RevisionId, Layer: "planned"},
			Scope:    evidence.Scope{AssetIDs: deliveryTargetIDs(targets)}, Domains: []string{"inventory", "placement", "connectivity", "ipam"}, Side: "left",
		})
		return err
	})
	if *run.DeliveryPhase != "planning" {
		group.Go(func() error {
			var err error
			in.fabric, err = s.readDeliveryStage(groupCtx, p, s.Fabric, b.FabricHistory, in.networkTargets,
				"network", []string{"connectivity", "placement", "ipam", "inventory"})
			return err
		})
	}
	if *run.DeliveryPhase == "installed" && len(in.computeTargets) > 0 {
		group.Go(func() error {
			var err error
			in.expected, err = s.CMDB.ReadLifecycleEvidence(groupCtx, p, evidence.Request{
				Baseline: evidence.Baseline{Kind: "cmdb_revision", ID: *b.Planning.RevisionId, Layer: "expected"},
				Scope:    evidence.Scope{AssetIDs: deliveryTargetIDs(in.computeTargets)}, Domains: []string{"hardware"},
				Side: "left", ComparisonType: "expected_observed",
			})
			return err
		})
		group.Go(func() error {
			var err error
			in.provision, err = s.readDeliveryStage(groupCtx, p, s.Provision, b.ProvisionHistory, in.computeTargets,
				"software", []string{"hardware", "gpu", "placement", "inventory", "connectivity"})
			return err
		})
	}
	if run.DeliveryWorkspace != nil {
		switch *run.DeliveryWorkspace {
		case "facilities":
			in.facilityPlanID = run.QualificationPlanId
			group.Go(func() error {
				var err error
				in.facilityCriteria, in.facilityObservations, err = s.facilityInputs(groupCtx, &p, run)
				if err != nil || !slices.ContainsFunc(in.facilityCriteria, func(item h.LifecycleFacilityCriterion) bool {
					return facilityMetrics[item.Criterion.Metric].device != ""
				}) {
					return err
				}
				racks := facilityRackIDs(targets)
				planned, err := s.facilitySubjects(groupCtx, &p, *b.Planning.RevisionId, racks)
				if err != nil {
					return err
				}
				actual := facilitySource(b, *run.DeliveryPhase)
				if actual == nil || actual.RevisionId == nil {
					in.facilitySubjects = planned
					return nil
				}
				installed, err := s.facilitySubjects(groupCtx, &p, *actual.RevisionId, racks)
				if err != nil {
					return err
				}
				members := deliveryIDSet(deliveryTargetIDs(installed))
				in.facilitySubjects = append(installed, slices.DeleteFunc(planned, func(t evidence.DeliveryTarget) bool { return members[t.ID] })...)
				return nil
			})
			group.Go(func() error {
				var err error
				in.rackExpected, in.rackActual, err = s.readAssemblyForCheck(groupCtx, p, run, targets)
				return err
			})
		case "network":
			group.Go(func() error {
				var err error
				in.ipPlan, err = s.readEngineeringIPAM(groupCtx, p, b, in.networkTargets)
				return err
			})
		}
	}
	if run.DeliveryTestEvidenceIds != nil && len(*run.DeliveryTestEvidenceIds) > 0 {
		group.Go(func() error {
			var err error
			in.tests, err = s.readFieldTestEvidenceByIDs(groupCtx, &p, *b.Planning.RevisionId, *run.DeliveryTestEvidenceIds)
			return err
		})
	}
	return in, group.Wait()
}

var deliveryRules = append(slices.Clone(rules),
	newRule("delivery.model", "inventory", "scalar_equality", "high", true, "Verify the project target has an approved model configuration."),
	newRule("delivery.role", "inventory", "scalar_equality", "high", true, "Verify the network asset has a project-approved role."),
	newRule("delivery.rack_assembly", "placement", "count_comparison", "high", true, "Compare the exact rack model assembly with registered physical evidence."),
	newRule("delivery.facility", "placement", "published_measurement", "high", true, "Evaluate the site measurement against the independently approved criterion."),
	newRule("delivery.mounting", "placement", "evidence_completeness", "medium", false, "A fixed rack association can locate the target. An installation position needs its own U evidence."),
	newRule("delivery.receipt", "inventory", "set_membership", "high", true, "The original implementation module must record delivery for this exact device."),
	newRule("network.delivery", "network", "configuration_semantic", "high", true, "Fabric qualified the frozen intent against actual configuration readback."),
	newRule("network.operational", "network", "configuration_semantic", "high", true, "Use the operational verification actually captured with this Fabric delivery."),
	newRule("delivery.gpu_identity", "gpu", "identity_match", "high", true, "Compare the verified physical GPU UUID count against the approved equipment scope."),
	newRule("delivery.gpu_fabric", "gpu", "evidence_completeness", "medium", false, "Show recorded NVLink or NVSwitch evidence for this installation scope."),
	newRule("delivery.test", "evidence", "published_measurement", "high", true, "Evaluate the reviewed field result against its recorded criterion."),
)

type deliveryPair struct {
	left, right []evidence.Record
	reason      string
	inScope     bool
}

func (pair *deliveryPair) add(left, right evidence.Record) {
	pair.left = append(pair.left, left)
	pair.right = append(pair.right, right)
}

func eligibility(phase h.LifecycleDeliveryPhase, definition deliveryDefinition) bool {
	switch definition.key {
	case "planning_scope", "placement":
		return true
	case "network_delivery", "network_assurance", "physical_links", "ipam":
		return phase != "planning"
	default:
		return phase == "installed"
	}
}

func snapshotRecords(rule string, recordSets ...evidence.Snapshot) []evidence.Record {
	var out []evidence.Record
	for _, set := range recordSets {
		for _, record := range set.Records {
			if rule == "" || record.Rule == rule {
				out = append(out, record)
			}
		}
	}
	return out
}

func targetRecord(target evidence.DeliveryTarget, rule, domain string, refs []evidence.Reference) evidence.Record {
	return evidence.Record{Key: target.ID.String(), Rule: rule, Domain: domain, State: "present", Evidence: refs,
		Subject: evidence.Subject{AssetID: target.ID, Label: target.Label}, Value: evidence.Value{Boolean: pointer(true)}}
}

func missingSide(item evidence.Record) evidence.Record {
	item.State, item.Value, item.Evidence, item.Outcome = "not_observed", evidence.Value{}, nil, ""
	return item
}

func receiptPairs(targets []evidence.DeliveryTarget, receipts map[uuid.UUID]h.LifecycleSource, rule, domain, system, reason string, plan h.LifecycleSource) deliveryPair {
	out := deliveryPair{inScope: len(targets) > 0, reason: reason}
	for _, target := range targets {
		left := targetRecord(target, rule, domain, deliverySourceRef(plan, "kickoff"))
		right := missingSide(left)
		if receipt, ok := receipts[target.ID]; ok {
			right = targetRecord(target, rule, domain, deliverySourceRef(receipt, system))
		}
		out.add(left, right)
	}
	return out
}

func nativePairs(rule, domain, reason string, stage deliveryStageEvidence, targets []evidence.DeliveryTarget, plan h.LifecycleSource) deliveryPair {
	out := deliveryPair{left: snapshotRecords(rule, stage.left), right: snapshotRecords(rule, stage.right),
		inScope: len(targets) > 0, reason: reason}
	covered := map[uuid.UUID]bool{}
	for _, record := range out.left {
		covered[record.Subject.AssetID] = true
	}
	for _, target := range targets {
		if !covered[target.ID] {
			left := targetRecord(target, rule, domain, deliverySourceRef(plan, "kickoff"))
			out.add(left, missingSide(left))
		}
	}
	return out
}

func runDeliveryPair(def deliveryDefinition, p deliveryInputs, plan h.LifecycleSource) deliveryPair {
	switch def.key {
	case "planning_scope":
		out := deliveryPair{inScope: len(p.targets) > 0, reason: "planning_data_missing"}
		refs := deliverySourceRef(plan, "kickoff")
		for _, target := range p.targets {
			model := targetRecord(target, "delivery.model", "inventory", refs)
			found := model
			if target.ModelRevisionID == nil {
				found.State, found.Value = "missing", evidence.Value{}
			} else {
				model.Value, found.Value = evidence.Value{IDs: []uuid.UUID{*target.ModelRevisionID}}, evidence.Value{IDs: []uuid.UUID{*target.ModelRevisionID}}
			}
			out.add(model, found)
			if target.Group == "network" {
				role := targetRecord(target, "delivery.role", "inventory", refs)
				record := role
				if target.Role == "" {
					record.State, record.Value = "missing", evidence.Value{}
				} else {
					role.Value, record.Value = evidence.Value{Text: &target.Role}, evidence.Value{Text: &target.Role}
				}
				out.add(role, record)
			}
		}
		return out
	case "rack_assembly":
		return assemblyPairs(p, p.phase)
	case "facility_power":
		return facilityEvidencePairs("power", p, plan)
	case "facility_cooling":
		return facilityEvidencePairs("cooling", p, plan)
	case "placement":
		left := snapshotRecords("placement.location", p.planning)
		right := snapshotRecords("placement.location", p.fabric.actual, p.provision.actual)
		return deliveryPair{left: left, right: right, inScope: len(p.targets) > 0, reason: "physical_readback_missing"}
	case "network_delivery":
		pair := nativePairs("network.delivery", "network", "fabric_delivery_missing", p.fabric, p.networkTargets, plan)
		if p.workspace != nil {
			// Keep configuration readback attached to the delivered target rather
			// than treating delivery membership as proof of PFC, ECN or Bond settings.
			pair.left = append(pair.left, snapshotRecords("network.intent", p.fabric.left)...)
			pair.right = append(pair.right, snapshotRecords("network.intent", p.fabric.right)...)
		}
		return pair
	case "network_assurance":
		return nativePairs("network.operational", "network", "operational_readback_missing", p.fabric, p.networkTargets, plan)
	case "physical_links":
		planned := snapshotRecords("connectivity.endpoints", p.planning)
		if p.workspace != nil && p.phase == "planning" {
			return networksPlannedOnly("connectivity.endpoints", p.networkTargets, planned, plan)
		}
		left := slices.Concat(snapshotRecords("connectivity.lldp", p.planning), planned)
		right := slices.Concat(snapshotRecords("connectivity.lldp", p.fabric.actual, p.provision.actual),
			snapshotRecords("connectivity.endpoints", p.fabric.actual, p.provision.actual))
		pair := deliveryPair{left: left, right: right, inScope: len(left)+len(right) > 0, reason: "physical_readback_missing"}
		if p.workspace != nil {
			addMissingLinkEvidence(&pair, "connectivity.endpoints", p.networkTargets, plan)
		}
		return pair
	case "ipam":
		left, right := snapshotRecords("ipam.assignment", p.planning), snapshotRecords("ipam.assignment", p.fabric.actual)
		if p.workspace != nil {
			left = p.ipPlan
			if p.phase == "planning" {
				return networksPlannedOnly("ipam.assignment", p.networkTargets, left, plan)
			}
		}
		pair := deliveryPair{left: left, right: right, inScope: len(p.networkTargets) > 0, reason: "ipam_baseline_missing"}
		if p.workspace != nil {
			addMissingLinkEvidence(&pair, "ipam.assignment", p.networkTargets, plan)
		}
		return pair
	case "installation_delivery":
		return receiptPairs(p.computeTargets, p.provision.receipts, "delivery.receipt", "inventory", "provision", "provision_delivery_missing", plan)
	case "hardware_inventory":
		return deliveryHardwarePairs(p, plan)
	case "software_baseline":
		return nativePairs("software.baseline", "software", "software_baseline_missing", p.provision, p.computeTargets, plan)
	case "gpu_identity":
		return deliveryGPUPairs(p, plan, false)
	case "gpu_fabric":
		return deliveryGPUPairs(p, plan, true)
	case "performance":
		return deliveryPerformancePairs(p)
	}
	return deliveryPair{}
}

func deliveryHardwarePairs(p deliveryInputs, plan h.LifecycleSource) deliveryPair {
	out := deliveryPair{inScope: len(p.computeTargets) > 0, left: snapshotRecords("", p.expected),
		reason: "hardware_evidence_missing"}
	expectedAssets := map[uuid.UUID]bool{}
	keys := map[string]bool{}
	for _, record := range out.left {
		expectedAssets[record.Subject.AssetID] = true
		keys[record.Rule+"/"+record.Key] = true
	}
	for _, target := range p.computeTargets {
		if target.ExpectedGPUCount != nil && *target.ExpectedGPUCount > 0 && !keys["hardware.count/"+target.ID.String()+":gpu"] {
			item := targetRecord(target, "hardware.count", "hardware", deliverySourceRef(plan, "cmdb"))
			item.Key += ":gpu"
			item.Value = evidence.Value{Number: pointer(float64(*target.ExpectedGPUCount)), Unit: "count", Text: pointer("gpu")}
			out.left = append(out.left, item)
			keys[item.Rule+"/"+item.Key] = true
			expectedAssets[target.ID] = true
		}
		if !expectedAssets[target.ID] {
			left := targetRecord(target, "hardware.count", "hardware", deliverySourceRef(plan, "cmdb"))
			left.State = "unknown"
			right := missingSide(left)
			right.Explanation = "The approved equipment model does not declare a component baseline for this device. Recorded inventory remains available."
			out.add(left, right)
		}
	}
	// 实物清单继续保留全部已观测部件。型号验收只比较已定义的预期，
	// 额外的观测类别不能变成「该项目缺少实际采集」。
	for _, record := range p.provision.actual.Records {
		if record.Domain == "hardware" && keys[record.Rule+"/"+record.Key] {
			out.right = append(out.right, record)
		}
	}
	return out
}

func deliveryGPUPairs(p deliveryInputs, plan h.LifecycleSource, interconnect bool) deliveryPair {
	out := deliveryPair{reason: "gpu_evidence_missing"}
	observed := map[uuid.UUID][]evidence.Record{}
	type physicalGPU struct{ asset, component uuid.UUID }
	uuidOwners := map[string]physicalGPU{}
	componentIdentity := map[uuid.UUID]string{}
	duplicates := map[uuid.UUID]bool{}
	gpuOwners := map[uuid.UUID]uuid.UUID{}
	if interconnect {
		for _, record := range p.provision.actual.Records {
			if record.Rule == "gpu.identity" && strings.HasSuffix(record.Key, ":gpu_uuid") && record.State == "present" && record.Subject.ComponentID != nil && record.Value.Text != nil {
				gpuOwners[*record.Subject.ComponentID] = record.Subject.AssetID
			}
		}
	}
	for _, record := range p.provision.actual.Records {
		if interconnect {
			if record.Rule != "gpu.topology" || record.State != "present" || record.Value.Text == nil ||
				*record.Value.Text != "nvlink_connected_to" || !slices.Contains(record.Value.Items, "nvlink") {
				continue
			}
			owners := map[uuid.UUID]bool{}
			for _, endpoint := range record.Value.IDs {
				if owner, ok := gpuOwners[endpoint]; ok && !owners[owner] {
					observed[owner] = append(observed[owner], record)
					owners[owner] = true
				}
			}
		} else if record.Rule == "gpu.identity" && strings.HasSuffix(record.Key, ":gpu_uuid") && record.State == "present" && record.Value.Text != nil && record.Subject.ComponentID != nil {
			observed[record.Subject.AssetID] = append(observed[record.Subject.AssetID], record)
			owner := physicalGPU{record.Subject.AssetID, *record.Subject.ComponentID}
			if prior, present := uuidOwners[*record.Value.Text]; present && prior != owner {
				duplicates[prior.asset], duplicates[owner.asset] = true, true
			}
			if prior, present := componentIdentity[owner.component]; present && prior != *record.Value.Text {
				duplicates[owner.asset] = true
			}
			uuidOwners[*record.Value.Text] = owner
			componentIdentity[owner.component] = *record.Value.Text
		}
	}
	for _, target := range p.computeTargets {
		records := observed[target.ID]
		if (target.ExpectedGPUCount == nil || *target.ExpectedGPUCount == 0) && target.AssetType != "compute_tray" && len(records) == 0 {
			continue
		}
		out.inScope = true
		rule := "delivery.gpu_identity"
		if interconnect {
			rule = "delivery.gpu_fabric"
		}
		left := targetRecord(target, rule, "gpu", deliverySourceRef(plan, "cmdb"))
		right := missingSide(left)
		if target.ExpectedGPUCount != nil && !interconnect {
			left.Value = evidence.Value{Number: pointer(float64(*target.ExpectedGPUCount)), Unit: "count"}
		}
		for _, record := range records {
			right.Evidence = append(right.Evidence, record.Evidence...)
		}
		if interconnect && len(records) > 0 {
			right.Value, right.State = left.Value, "present"
		} else if !interconnect && len(records) > 0 {
			identities := map[string]bool{}
			for _, record := range records {
				identities[*record.Value.Text] = true
			}
			right.Value = evidence.Value{Number: pointer(float64(len(identities))), Unit: "count"}
			if duplicates[target.ID] {
				right.State = "conflict"
			} else if target.ExpectedGPUCount == nil {
				left.State = "unknown"
				right.State = "present"
			} else if len(identities) >= *target.ExpectedGPUCount {
				right.State = "present"
				if len(identities) > *target.ExpectedGPUCount {
					right.Outcome = "value_changed"
				}
			}
		}
		out.add(left, right)
	}
	return out
}

func deliveryPerformancePairs(in deliveryInputs) deliveryPair {
	out := deliveryPair{inScope: len(in.targets) > 0, reason: "performance_source_missing"}
	for _, test := range in.tests {
		report := test.Report
		members := slices.Clone(report.AssetIds)
		slices.SortFunc(members, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
		testKey := jsonHash([]any{report.Kind, report.TestProfile, report.CriteriaRef, members})
		stale := false
		for _, asset := range members {
			if source, ok := in.provision.receipts[asset]; ok && source.RevisionId != nil && source.CapturedAt != nil &&
				*source.RevisionId != report.ActualRevisionId && report.ObservedAt.Before(*source.CapturedAt) {
				stale = true
				break
			}
		}
		for _, metric := range report.Metrics {
			observed := report.ObservedAt
			ref := evidence.Reference{System: "validation", Kind: "field_test", ID: test.Id, ObservedAt: &observed, Hash: test.ArtifactSha256}
			outcome := "matched"
			if status := string(metric.Operator); (status == "gte" && metric.Value < metric.Threshold) ||
				(status == "lte" && metric.Value > metric.Threshold) || (status == "eq" && metric.Value != metric.Threshold) {
				outcome = "value_changed"
			}
			left := evidence.Record{Key: testKey + ":" + metric.Name, Rule: "delivery.test", Domain: "evidence", State: "present",
				Subject: evidence.Subject{Label: report.TestProfile}, Value: evidence.Value{Number: &metric.Threshold, Unit: metric.Unit, Text: &metric.Name},
				Evidence: []evidence.Reference{ref}, Explanation: report.CriteriaRef}
			if len(report.AssetIds) == 1 {
				left.Subject.AssetID = report.AssetIds[0]
			}
			right := left
			right.Value.Number, right.Outcome = &metric.Value, outcome
			if stale {
				right.State = "stale"
			}
			out.add(left, right)
		}
	}
	return out
}

func applyDeliveryCheckStats(check *h.LifecycleDeliveryCheck, count h.LifecycleCoverage, reason string) {
	check.Eligible, check.Compared, check.Differences = pointer(count.Eligible), pointer(count.Compared), pointer(count.Differences)
	check.Inconclusive, check.Blocked = pointer(count.Eligible-count.Compared), pointer(count.Blocking)
	switch {
	case count.Differences > 0:
		check.State = "differences"
	case count.Eligible == 0:
		check.State = "not_applicable"
	case count.Compared < count.Eligible:
		check.State = "insufficient_evidence"
	default:
		check.State = "passed"
	}
	if count.Compared < count.Eligible {
		check.Reason = textRef(reason)
	}
}

func compareDelivery(run *h.LifecycleRun, input deliveryInputs, now time.Time) comparison {
	groups := engineeringGroups(*run.DeliveryScope, input.targets, run.DeliveryWorkspace)
	groupOf, targetOf := map[uuid.UUID][]int{}, map[uuid.UUID]evidence.DeliveryTarget{}
	for i, group := range groups {
		for _, target := range group.members {
			groupOf[target.ID] = append(groupOf[target.ID], i)
			targetOf[target.ID] = target
		}
	}
	for _, member := range input.facilitySubjects {
		targetOf[member.ID] = member
		if member.RackID != nil {
			groupOf[member.ID] = groupOf[*member.RackID]
		}
	}
	rows := make([]h.LifecycleDeliveryRow, len(groups))
	for i, group := range groups {
		rows[i] = h.LifecycleDeliveryRow{Scope: group.scope, Cells: []h.LifecycleDeliveryCell{}}
	}
	result := comparison{Rows: []comparisonRow{}, Domains: []h.LifecycleDomainSummary{}}
	domainStats := map[h.LifecycleDomain]*h.LifecycleCoverage{}
	var checks []h.LifecycleDeliveryCheck
	for _, def := range engineeringDefinitions(run.DeliveryWorkspace) {
		if run.DeliveryCheckKey != nil && *run.DeliveryCheckKey != def.key {
			continue
		}
		check := def.check()
		check.RunId = &run.Id
		pair := deliveryPair{}
		if engineeringEligibility(*run.DeliveryPhase, def, run.DeliveryWorkspace) {
			pair = runDeliveryPair(def, input, *run.DeliveryBaselines.Planning)
			if def.key == "placement" && *run.DeliveryPhase == "planning" {
				pair.right = slices.Clone(pair.left)
				pair.reason = "planning_data_missing"
				located := map[uuid.UUID]bool{}
				for _, record := range pair.left {
					located[record.Subject.AssetID] = true
				}
				for _, target := range input.targets {
					if target.AssetType != "rack" && !located[target.ID] {
						planned := targetRecord(target, "delivery.mounting", "placement", deliverySourceRef(*run.DeliveryBaselines.Planning, "cmdb"))
						pair.add(planned, missingSide(planned))
					}
				}
			}
		}
		stats := h.LifecycleCoverage{}
		perGroup := make([]h.LifecycleCoverage, len(groups))
		if pair.inScope {
			req := h.LifecycleCreate{Domains: []h.LifecycleDomain{def.domain}, ComparisonType: "expected_observed"}
			left, right := evidence.Snapshot{Records: pair.left}, evidence.Snapshot{Records: pair.right}
			out := compareRules(run.Id, now, req, left, right, deliveryRules)
			if domainStats[def.domain] == nil {
				domainStats[def.domain] = &h.LifecycleCoverage{}
			}
			for _, row := range out.Rows {
				item := &row.Finding
				row.Key = def.key + "/" + row.Key
				item.Id = uuid.NewSHA1(run.Id, []byte(row.Key))
				item.DeliveryCheckKey = textRef(def.key)
				if asset := item.Subject.AssetId; asset != nil {
					if target, ok := targetOf[*asset]; ok {
						item.Subject.Label = target.Label
						scope := rowScopeForTarget(target)
						item.DeliveryScope = &scope
					}
				}
				// 缺证据通过覆盖限制签署。明确的工程偏差保留独立阻断及处置。
				item.Blocking = item.Blocking && !slices.Contains([]h.LifecycleOutcome{"source_unavailable", "evidence_insufficient",
					"identity_unresolved", "source_stale", "rule_not_found"}, item.Outcome)
				count(&stats, *item)
				count(&result.Coverage, *item)
				count(domainStats[def.domain], *item)
				if id := item.Subject.AssetId; id != nil {
					for _, group := range groupOf[*id] {
						count(&perGroup[group], *item)
					}
				}
				result.Rows = append(result.Rows, row)
			}
		}
		applyDeliveryCheckStats(&check, stats, pair.reason)
		for i := range rows {
			rowCheck := check
			applyDeliveryCheckStats(&rowCheck, perGroup[i], pair.reason)
			if stats.Eligible > 0 && perGroup[i].Eligible == 0 && def.key == "performance" {
				rowCheck.State, rowCheck.Reason = "insufficient_evidence", pointer("group_test_scope_required")
			}
			addDeliveryCell(&rows[i], def, rowCheck)
		}
		checks = append(checks, check)
	}
	for _, domain := range run.Request.Domains {
		if stat := domainStats[domain]; stat != nil {
			result.Domains = append(result.Domains, h.LifecycleDomainSummary{Domain: domain, Coverage: *stat})
		}
	}
	run.DeliveryChecks, run.DeliveryRows = &checks, &rows
	return result
}

func addDeliveryCell(row *h.LifecycleDeliveryRow, def deliveryDefinition, check h.LifecycleDeliveryCheck) {
	family := h.LifecycleDeliveryCellFamily("planning")
	switch def.domain {
	case "network", "connectivity", "ipam":
		family = "network"
	case "hardware":
		family = "hardware"
	case "gpu":
		family = "gpu"
	case "software":
		family = "software"
	case "evidence":
		family = "performance"
	}
	if def.key == "installation_delivery" {
		family = "hardware"
	}
	for i := range row.Cells {
		if row.Cells[i].Family == family {
			row.Cells[i].Checks = append(row.Cells[i].Checks, check)
			return
		}
	}
	row.Cells = append(row.Cells, h.LifecycleDeliveryCell{Family: family, Checks: []h.LifecycleDeliveryCheck{check}})
}
