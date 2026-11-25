package lifecycle

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/lifecycle/evidence"
	h "keel/services/api/internal/platform/httpapi"
)

type qualificationReader interface {
	queryReader
	queryRower
}

type qualificationProjection struct {
	h.LifecycleQualification
	runs       map[uuid.UUID]h.LifecycleRun
	exceptions []h.LifecycleFinding
}

func (s *Service) getQualification(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "read", false)
	if err != nil {
		return err
	}
	scope, err := deliveryQueryScope(r)
	if err != nil {
		return err
	}
	var phase *h.LifecycleDeliveryPhase
	if value := r.URL.Query().Get("phase"); value != "" {
		requested := h.LifecycleDeliveryPhase(value)
		if !requested.Valid() {
			return iam.Invalid
		}
		phase = &requested
	}
	qual, err := s.qualification(r.Context(), s.IAM.Pool, p, scope, phase)
	if err != nil {
		return err
	}
	iam.JSON(w, 200, qual.LifecycleQualification)
	return nil
}

func (s *Service) qualification(ctx context.Context, db qualificationReader, p *iam.Principal, scope h.LifecycleDeliveryScope, requested *h.LifecycleDeliveryPhase) (qualificationProjection, error) {
	out := qualificationProjection{runs: map[uuid.UUID]h.LifecycleRun{}}
	out.Decisions = []h.LifecycleQualificationDecision{}
	b, err := s.chooseDeliveryBaselines(ctx, p, scope)
	if err != nil {
		return out, err
	}
	phase := deliveryPhase(requested, b)
	out.Phase = phase
	baselines := filterDeliverySources(phase, b)
	out.Baselines = &baselines
	selectedBaselines := phaseWorkspaceBaselines(phase, b, scope)
	var memberWorkspace *h.LifecycleEngineeringWorkspace
	if scope.Type != "fabric_delivery" && scope.Type != "provision_delivery" {
		memberWorkspace = pointer(h.LifecycleEngineeringWorkspace("facilities"))
	}
	members, scope, err := s.targetsForWorkspace(ctx, p, selectedBaselines, scope, memberWorkspace)
	if err != nil {
		return out, err
	}
	out.Scope = scope
	memberIDs := deliveryTargetIDs(members)
	out.MemberIds = &memberIDs
	plan, err := activeQualificationPlan(ctx, db, p)
	if err != nil {
		return out, err
	}
	out.Plan = plan
	switch {
	case plan == nil:
		out.Reason = pointer("qualification_plan_required")
	case b.Planning == nil || len(members) == 0:
		out.Reason = pointer("qualification_scope_required")
	case phase == "network_implementation" && b.Fabric == nil || phase == "installed" && b.Provision == nil:
		out.Reason = pointer("qualification_stage_evidence_required")
	}
	if out.Reason != nil {
		return out, nil
	}

	type workspaceRead struct {
		targets []evidence.DeliveryTarget
		byCheck map[string]h.LifecycleRun
	}
	workspaces := map[h.LifecycleEngineeringWorkspace]workspaceRead{}
	impact := newDeliveryImpact(b)
	for _, req := range plan.Requirements {
		if req.Phase != phase {
			continue
		}
		read, exists := workspaces[req.Workspace]
		if !exists {
			scoped, exact, err := s.targetsForWorkspace(ctx, p, selectedBaselines, scope, &req.Workspace)
			if err != nil && !errors.Is(err, iam.Missing) {
				return out, err
			}
			if err == nil {
				runs, err := s.latestEngineeringChecks(ctx, db, p, exact, phase, req.Workspace)
				if err != nil {
					return out, err
				}
				read = workspaceRead{targets: scoped, byCheck: latestCheckRuns(runs)}
			}
			workspaces[req.Workspace] = read
		}
		defs := engineeringDefinitions(&req.Workspace)
		def := defs[slices.IndexFunc(defs, func(def deliveryDefinition) bool { return def.key == req.CheckKey })]
		decision := h.LifecycleQualificationDecision{
			Workspace: h.LifecycleQualificationDecisionWorkspace(req.Workspace), Key: req.CheckKey, Label: def.label,
			Status: "missing", Reason: pointer("qualification_check_missing"),
		}
		if run, exists := read.byCheck[req.CheckKey]; exists {
			out.runs[run.Id] = run
			decision.RunId = &run.Id
			needsRefresh, err := childCheckNeedsRefresh(ctx, db, p, run, req.CheckKey)
			if err != nil {
				return out, err
			}
			scopedCurrent, err := impact.currentFor(ctx, s, p, run, phase, read.targets)
			if err != nil {
				return out, err
			}
			if needsRefresh || !scopedCurrent {
				decision.Status, decision.Reason = "stale", pointer("delivery_inputs_changed")
			} else {
				var observationIDs []uuid.UUID
				if req.CheckKey == "facility_power" || req.CheckKey == "facility_cooling" {
					observationIDs, err = facilityInputIDs(ctx, db, p, b, phase, read.targets)
					if err != nil {
						return out, err
					}
				}
				if !currentFacilityCheck(plan, run, observationIDs, req.CheckKey) {
					decision.Status, decision.Reason = "stale", pointer("delivery_inputs_changed")
				} else {
					exceptions, err := qualificationDecision(ctx, db, &decision, run)
					if err != nil {
						return out, err
					}
					out.exceptions = append(out.exceptions, exceptions...)
				}
			}
		}
		out.Decisions = append(out.Decisions, decision)
	}
	if b.Planning.RevisionId != nil {
		type professionalScope struct {
			targets    []evidence.DeliveryTarget
			authorized map[uuid.UUID]bool
			revision   uuid.UUID
		}
		stageScopes := map[h.LifecycleProfessionalWorkspaceType]professionalScope{}
		for _, profile := range plan.Profiles {
			if !profile.Required || !suiteProfilePhase(profile, phase) && !(profile.Workspace == "network" && phase == "installed") {
				continue
			}
			scoped, exists := stageScopes[profile.Workspace]
			if !exists {
				actual := professionalActualSource(professionalBaselines(b, scope, profile.Workspace), phase, profile.Workspace)
				if actual == nil || actual.RevisionId == nil {
					continue
				}
				targets, _, err := s.professionalTargetsFor(ctx, p, b, scope, phase, profile.Workspace)
				if err != nil && !errors.Is(err, iam.Missing) {
					return out, err
				}
				// 已批准精确组缺实装时仍保留缺项。安装阶段沿规划成员计算预期。
				if phase == "installed" && profile.Workspace != "network" {
					targets = members
				}
				authorized, err := s.qualificationTestMembers(ctx, p, deliveryTargetIDs(targets), *actual.RevisionId)
				if err != nil {
					return out, err
				}
				scoped = professionalScope{targets: targets, authorized: authorized, revision: *actual.RevisionId}
				stageScopes[profile.Workspace] = scoped
			}
			decision, applicable, err := s.professionalDecision(ctx, db, p, profile, scoped.targets, scoped.authorized, *b.Planning.RevisionId, scoped.revision)
			if err != nil {
				return out, err
			}
			if applicable {
				out.Decisions = append(out.Decisions, decision)
			} else if profile.Workspace == "network" {
				out.Decisions = append(out.Decisions, h.LifecycleQualificationDecision{Workspace: "network", Key: profile.Id.String(), Label: profile.Label,
					Status: "missing", Reason: pointer("professional_network_targets_missing")})
			}
		}
	}
	// 签收需要本阶段的工程判定，规划结论不会被当成实际验收签名。
	if len(out.runs) == 0 {
		out.Reason = pointer("qualification_check_missing")
	}
	out.CanSign = out.Reason == nil && len(out.Decisions) > 0 &&
		!slices.ContainsFunc(out.Decisions, func(d h.LifecycleQualificationDecision) bool {
			return d.Status != "passed" && d.Status != "exception"
		})
	basis := jsonHash([]any{out.Scope.Type, out.Scope.Id, out.Phase, plan.Id, memberIDs, out.Baselines, out.Decisions, out.exceptions})
	out.EvidenceHash = basis
	if phase != "planning" && plan.HandoverKinds != nil && len(*plan.HandoverKinds) > 0 {
		handovers, err := qualificationHandover(ctx, db, p, plan.Id, basis)
		if err != nil {
			return out, err
		}
		out.HandoverBasis, out.Handover = &basis, &handovers
		if out.CanSign && len(handovers) < len(*plan.HandoverKinds) {
			out.CanSign = false
			out.Reason = pointer("qualification_handover_waiting")
		}
		out.EvidenceHash = jsonHash([]any{basis, handovers})
	}
	return out, nil
}

func qualificationDecision(ctx context.Context, db queryReader, out *h.LifecycleQualificationDecision, run h.LifecycleRun) ([]h.LifecycleFinding, error) {
	for _, check := range *run.DeliveryChecks {
		if check.Key != out.Key {
			continue
		}
		out.Covered, out.Eligible = check.Compared, check.Eligible
		if check.Eligible == nil || check.Compared == nil || *check.Eligible == 0 || *check.Compared < *check.Eligible {
			out.Reason = check.Reason
			if out.Reason == nil {
				out.Reason = pointer("qualification_evidence_missing")
			}
			return nil, nil
		}
		if check.State == "passed" {
			out.Status, out.Reason = "passed", nil
			return nil, nil
		}
		if check.State != "differences" {
			return nil, nil
		}
		findings, err := signedFindings(ctx, db, run.Id)
		if err != nil {
			return nil, err
		}
		var accepted []h.LifecycleFinding
		var expiry *time.Time
		unresolved := false
		now := time.Now().UTC()
		for _, item := range findings {
			if item.DeliveryCheckKey == nil || *item.DeliveryCheckKey != out.Key || item.Disposition == "false_positive" || item.Disposition == "resolved" {
				continue
			}
			if item.Disposition != "accepted_risk" || item.History == nil || len(*item.History) == 0 {
				unresolved = true
				continue
			}
			history := *item.History
			end := history[len(history)-1].ExpiresAt
			if end == nil || !end.After(now) {
				unresolved = true
				continue
			}
			if expiry == nil || end.Before(*expiry) {
				expiry = end
			}
			accepted = append(accepted, item)
		}
		out.Status, out.Reason = "difference", pointer("qualification_check_difference")
		if !unresolved {
			out.Status, out.Reason = "passed", nil
			if len(accepted) > 0 {
				out.Status, out.ExceptionExpiresAt = "exception", expiry
			}
		}
		return accepted, nil
	}
	return nil, nil
}

func requiredGroups(profile h.LifecycleProfessionalProfile, targets []evidence.DeliveryTarget) [][]uuid.UUID {
	inScope := map[uuid.UUID]evidence.DeliveryTarget{}
	for _, target := range targets {
		if profileApplies(target, profile) {
			inScope[target.ID] = target
		}
	}
	if profile.TargetGroups != nil && len(*profile.TargetGroups) > 0 {
		var out [][]uuid.UUID
		for _, group := range *profile.TargetGroups {
			if slices.ContainsFunc(group, func(id uuid.UUID) bool { _, found := inScope[id]; return found }) {
				out = append(out, group)
			}
		}
		return out
	}
	units := map[uuid.UUID][]uuid.UUID{}
	for _, target := range targets {
		if _, present := inScope[target.ID]; !present {
			continue
		}
		key := target.ID
		if profile.Unit == "rack" && target.RackID != nil {
			key = *target.RackID
		}
		units[key] = append(units[key], target.ID)
	}
	groups := make([][]uuid.UUID, 0, len(units))
	for _, group := range units {
		groups = append(groups, group)
	}
	slices.SortFunc(groups, func(a, b []uuid.UUID) int { return strings.Compare(a[0].String(), b[0].String()) })
	return groups
}

// 规划目标已经按固定版本授权。实际版本一次读取，供所有专项及目标组使用。
func (s *Service) qualificationTestMembers(ctx context.Context, p *iam.Principal, members []uuid.UUID, actual uuid.UUID) (map[uuid.UUID]bool, error) {
	if !s.IAM.Allowed(ctx, p.UserID, "autojobs.execution.read", p.TenantID, p.ProjectID, p.DeploymentID) {
		return map[uuid.UUID]bool{}, nil
	}
	fixed, err := s.CMDB.ReadLifecycleEvidence(ctx, *p, evidence.Request{
		Baseline: evidence.Baseline{Kind: "cmdb_revision", ID: actual, Layer: "recorded"},
		Scope:    evidence.Scope{AssetIDs: members}, Domains: []string{"scope"},
	})
	if errors.Is(err, iam.Denied) || errors.Is(err, iam.Missing) {
		return map[uuid.UUID]bool{}, nil
	}
	return deliveryIDSet(fixed.AssetIDs), err
}

func (s *Service) professionalDecision(ctx context.Context, db queryReader, p *iam.Principal, profile h.LifecycleProfessionalProfile,
	targets []evidence.DeliveryTarget, authorized map[uuid.UUID]bool, planning, actual uuid.UUID) (h.LifecycleQualificationDecision, bool, error) {
	out := h.LifecycleQualificationDecision{Workspace: h.LifecycleQualificationDecisionWorkspace(profile.Workspace),
		Key: profile.Id.String(), Label: profile.Label, Status: "missing"}
	groups := requiredGroups(profile, targets)
	if len(groups) == 0 {
		return out, false, nil
	}
	type slot struct {
		members []uuid.UUID
		plane   *uuid.UUID
	}
	slots := make([]slot, 0, len(groups))
	if profile.Workspace == "network" {
		cfg, err := professionalConfigurationOf(profile)
		if err != nil {
			return out, true, err
		}
		byTarget := map[uuid.UUID]evidence.DeliveryTarget{}
		for _, target := range targets {
			byTarget[target.ID] = target
		}
		for _, group := range groups {
			var selected []evidence.DeliveryTarget
			for _, id := range group {
				if item, ok := byTarget[id]; ok {
					selected = append(selected, item)
				}
			}
			paths := []networkSuitePath{}
			if len(selected) == len(group) {
				paths = networkSuitePaths(selected, cfg, profile.Kind == "network_failover")
			}
			if len(paths) == 0 {
				slots = append(slots, slot{members: group})
				continue
			}
			for _, path := range paths {
				slots = append(slots, slot{members: group, plane: &path.plane})
			}
		}
	} else {
		for _, group := range groups {
			slots = append(slots, slot{members: group})
		}
	}
	out.Eligible, out.Covered = pointer(len(slots)), pointer(0)
	if len(authorized) == 0 {
		out.Reason = pointer("qualification_test_source_permission")
		return out, true, nil
	}
	scopeIDs := deliveryIDSet(deliveryTargetIDs(targets))
	rows, err := db.Query(ctx, `SELECT DISTINCT ON (target_ids,coalesce(document->>'network_plane_id','')) document,completed FROM validation.professional_test
 WHERE `+qualificationScopeSQL+` AND profile_id=$4 AND planning_revision_id=$5 AND actual_revision_id=$6 AND target_ids <@ $7::uuid[]
 ORDER BY target_ids,coalesce(document->>'network_plane_id',''),test_id DESC`, p.TenantID, p.ProjectID, p.DeploymentID, profile.Id, planning, actual, deliveryTargetIDs(targets))
	if err != nil {
		return out, true, err
	}
	type savedTest struct {
		test h.LifecycleProfessionalTest
		done bool
	}
	results, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (v savedTest, err error) {
		err = row.Scan(&v.test, &v.done)
		return
	})
	if err != nil {
		return out, true, err
	}
	byMembers := map[string]savedTest{}
	for _, result := range results {
		byMembers[jsonHash([]any{result.test.TargetIds, result.test.NetworkPlaneId})] = result
	}
	var testIDs []uuid.UUID
	out.Status = "passed"
	for _, required := range slots {
		group := required.members
		if profile.Workspace == "network" && required.plane == nil {
			if out.Status != "difference" {
				out.Status, out.Reason = "missing", pointer("professional_network_targets_missing")
			}
			continue
		}
		if slices.ContainsFunc(group, func(id uuid.UUID) bool { return !scopeIDs[id] }) {
			out.Status, out.Reason = "missing", pointer("qualification_exact_test_group_required")
			continue
		}
		value, found := byMembers[jsonHash([]any{group, required.plane})]
		if !found {
			if out.Status != "difference" {
				out.Status, out.Reason = "missing", pointer("qualification_test_missing")
			}
			continue
		}
		test := value.test
		if slices.ContainsFunc(test.TargetIds, func(id uuid.UUID) bool { return !authorized[id] }) {
			if out.Status != "difference" {
				out.Status, out.Reason = "missing", pointer("qualification_test_source_permission")
			}
			continue
		}
		if !value.done {
			// 运行状态沿 Flows。只有标准所需的本组结果参与刷新。
			if err := s.observeProfessionalTest(ctx, p, &test); err != nil {
				return out, true, err
			}
		}
		testIDs = append(testIDs, test.Id)
		switch test.State {
		case "passed":
			*out.Covered++
		case "difference":
			out.Status, out.Reason = "difference", pointer("qualification_test_difference")
		default:
			if out.Status != "difference" {
				out.Status, out.Reason = "missing", pointer("qualification_test_incomplete")
			}
		}
	}
	if len(testIDs) > 0 {
		out.TestIds = &testIDs
	}
	return out, true, nil
}

func (s *Service) signQualification(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "signoff", true)
	if err != nil {
		return err
	}
	key, err := requestKey(r)
	if err != nil {
		return err
	}
	var input h.LifecycleQualificationSign
	if err := iam.Decode(r, &input); err != nil {
		return err
	}
	scope, err := normalizeDeliveryScope(&input.Scope)
	if err != nil {
		return err
	}
	input.Scope = scope
	input.Rationale = strings.TrimSpace(input.Rationale)
	if input.PlanId == uuid.Nil || !input.Phase.Valid() || len(input.EvidenceHash) != 64 ||
		input.Rationale == "" || len(input.Rationale) > 3000 {
		return iam.Invalid
	}
	ctx := r.Context()
	var out h.LifecycleAcceptance
	hash := jsonHash(input)
	err = s.IAM.Transaction(r, "validation.qualification.sign", input.PlanId.String(), func(tx pgx.Tx) error {
		if err := qualificationLock(ctx, tx, p); err != nil {
			return err
		}
		if err := s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, "validation.signoff", true); err != nil {
			return err
		}
		var previous string
		err := tx.QueryRow(ctx, "SELECT a.document,a.request_hash"+acceptanceTables+" WHERE "+scopeSQL+
			" AND a.actor_id=$4 AND a.request_key=$5 AND a.document ? 'qualification' ORDER BY a.acceptance_id DESC LIMIT 1",
			p.TenantID, p.ProjectID, p.DeploymentID, p.UserID, key).Scan(&out, &previous)
		if err == nil {
			if previous != hash {
				return iam.Conflict
			}
			return s.visibleQualificationReport(ctx, p, out)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		// 与历史处置更新共享 Run 锁，签署时再次计算例外与精确证据。
		qual, err := s.qualification(ctx, tx, p, scope, &input.Phase)
		if err != nil {
			return err
		}
		if qual.Plan == nil || qual.Plan.Id != input.PlanId || qual.EvidenceHash != input.EvidenceHash || !qual.CanSign {
			return failure(409, "QUALIFICATION_CHANGED", "Review the current findings and fixed evidence before signing.")
		}
		runIDs := runIDsFromQualification(&qual.LifecycleQualification)
		slices.SortFunc(runIDs, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
		locked, err := tx.Query(ctx, "SELECT run_id FROM validation.comparison_run WHERE run_id=ANY($1) ORDER BY run_id FOR UPDATE", runIDs)
		if err != nil {
			return err
		}
		_, err = pgx.CollectRows(locked, pgx.RowTo[uuid.UUID])
		if err != nil {
			return err
		}
		qual, err = s.qualification(ctx, tx, p, scope, &input.Phase)
		if err != nil {
			return err
		}
		if !qual.CanSign || qual.EvidenceHash != input.EvidenceHash {
			return failure(409, "QUALIFICATION_CHANGED", "Review the updated findings before signing.")
		}
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		run := qual.runs[runIDs[0]]
		run.DeliveryRows = nil
		conclusion := h.LifecycleAcceptanceConclusion("accepted")
		if len(qual.exceptions) > 0 {
			conclusion = "accepted_with_risk"
		}
		out = h.LifecycleAcceptance{Id: id, Run: run, ProjectId: *p.ProjectID, DeploymentId: p.DeploymentID,
			SignedAt: time.Now().UTC(), SignedBy: p.UserID, Conclusion: conclusion, Rationale: input.Rationale,
			Qualification: &qual.LifecycleQualification, Findings: qual.exceptions}
		if out.Findings == nil {
			out.Findings = []h.LifecycleFinding{}
		}
		out.EvidenceHash = jsonHash(out)
		_, err = tx.Exec(ctx, `INSERT INTO validation.acceptance_record(acceptance_id,run_id,actor_id,request_key,request_hash,document)
 VALUES($1,$2,$3,$4,$5,$6)`, id, run.Id, p.UserID, key, hash, marsh(out))
		if err == nil {
			iam.Audit(r, nil, map[string]any{"acceptance_id": id, "scope": scope.Type, "plan_id": input.PlanId, "evidence_hash": out.EvidenceHash})
		}
		return err
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 201, out)
	return nil
}

func (s *Service) visibleQualificationReport(ctx context.Context, p *iam.Principal, record h.LifecycleAcceptance) error {
	if err := s.visibleDeliveryRun(ctx, p, record.Run); err != nil {
		return err
	}
	if record.Qualification == nil {
		return nil
	}
	for _, id := range runIDsFromQualification(record.Qualification) {
		if id == record.Run.Id {
			continue
		}
		if err := s.checkDeliveryRunByID(ctx, p, id); err != nil {
			return err
		}
	}
	for _, decision := range record.Qualification.Decisions {
		for _, id := range ids(decision.TestIds) {
			if !s.IAM.Allowed(ctx, p.UserID, "autojobs.execution.read", p.TenantID, p.ProjectID, p.DeploymentID) {
				return iam.Denied
			}
			test, _, err := readProfessionalTest(ctx, s.IAM.Pool, p, id)
			if err != nil {
				return err
			}
			if err = s.authorizeProfessionalTargets(ctx, p, test); err != nil {
				return err
			}
		}
	}
	return nil
}
