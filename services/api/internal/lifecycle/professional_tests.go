package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	f "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/lifecycle/evidence"
	h "keel/services/api/internal/platform/httpapi"
)

const professionalTestsRoute = "/api/v1/validation/professional-tests"
const professionalTaskKey = "validation.specialist.v1"

type professionalFlows interface {
	fieldTestLauncher
	ReadExecution(context.Context, iam.Principal, uuid.UUID) (f.KeelExecution, error)
	ReadLifecycleProfessionalResult(context.Context, iam.Principal, uuid.UUID) (json.RawMessage, error)
}

func (s *Service) registerProfessionalWorkspaces(mux *http.ServeMux) {
	s.IAM.Route(mux, "GET "+professionalTestsRoute, "", s.professionalWorkspace)
	s.IAM.Route(mux, "POST "+professionalTestsRoute, "", s.launchProfessionalTest)
	s.IAM.Route(mux, "GET "+professionalTestsRoute+"/{test_id}", "", s.getProfessionalTest)
	s.IAM.Route(mux, "GET /api/v1/validation/delivery/plan", "", s.getQualificationPlan)
	s.IAM.Route(mux, "POST /api/v1/validation/delivery/plan", "", s.publishQualificationPlan)
	s.IAM.Route(mux, "GET /api/v1/validation/delivery/facility-observations", "", s.listFacilityObservations)
	s.IAM.Route(mux, "POST /api/v1/validation/delivery/facility-observations", "", s.recordFacilityObservation)
	s.IAM.Route(mux, "GET /api/v1/validation/delivery/qualification", "", s.getQualification)
	s.IAM.Route(mux, "POST /api/v1/validation/delivery/qualification", "", s.signQualification)
}

func normalizeProfessionalIDs(targets []uuid.UUID) error {
	if len(targets) == 0 || len(targets) > 2000 || slices.Contains(targets, uuid.Nil) {
		return iam.Invalid
	}
	slices.SortFunc(targets, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	for i := 1; i < len(targets); i++ {
		if targets[i] == targets[i-1] {
			return iam.Invalid
		}
	}
	return nil
}

func professionalTarget(t evidence.DeliveryTarget) h.LifecycleProfessionalTarget {
	out := h.LifecycleProfessionalTarget{Id: t.ID, Label: t.Label, AssetType: t.AssetType,
		RackId: t.RackID, RackLabel: textRef(t.RackLabel), ExpectedGpuCount: t.ExpectedGPUCount}
	if len(t.NetworkPaths) > 0 {
		paths := make([]h.LifecycleProfessionalNetworkPath, 0, len(t.NetworkPaths))
		for _, item := range t.NetworkPaths {
			paths = append(paths, h.LifecycleProfessionalNetworkPath{
				PlaneId: item.PlaneID, PlaneName: textRef(item.PlaneName), Transport: pointer(item.Transport),
				LocalPortId: &item.LocalPortID, RemoteAssetId: &item.RemoteAssetID, RemotePortId: &item.RemotePortID, Observed: &item.Observed,
			})
		}
		out.NetworkPaths = &paths
	}
	return out
}

func profileApplies(t evidence.DeliveryTarget, profile h.LifecycleProfessionalProfile) bool {
	if t.Group != "compute" || !catalogSuiteTarget(profile, t) {
		return false
	}
	switch profile.Kind {
	case "nccl", "nvbandwidth", "dcgm":
		return t.AssetType == "compute_tray" || t.ExpectedGPUCount != nil && *t.ExpectedGPUCount > 0
	default:
		return true
	}
}

func (s *Service) installedProfessionalMembers(ctx context.Context, p *iam.Principal, b h.LifecycleDeliveryBaselines, targets []evidence.DeliveryTarget) ([]evidence.DeliveryTarget, error) {
	if b.Provision == nil || b.Provision.RevisionId == nil || b.ProvisionHistory == nil || len(targets) == 0 {
		return nil, nil
	}
	qualified := map[uuid.UUID]bool{}
	// 交付批次的成员必须同时出现在本次实测冻结的实际快照中。
	for _, source := range *b.ProvisionHistory {
		receipt, err := s.Provision.ReadLifecycleEvidence(ctx, *p, evidence.Request{
			Baseline: evidence.Baseline{Kind: "provision_delivery", ID: *source.Id},
			Scope:    evidence.Scope{AssetIDs: deliveryTargetIDs(targets)}, Domains: []string{"scope"},
		})
		if errors.Is(err, iam.Missing) || errors.Is(err, iam.Denied) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, id := range receipt.AssetIDs {
			qualified[id] = true
		}
	}
	visible := slices.Clone(targets)
	visible = slices.DeleteFunc(visible, func(item evidence.DeliveryTarget) bool { return item.Group != "compute" || !qualified[item.ID] })
	if len(visible) == 0 {
		return nil, nil
	}
	fixed, err := s.CMDB.ReadLifecycleEvidence(ctx, *p, evidence.Request{
		Baseline: evidence.Baseline{Kind: "cmdb_revision", ID: *b.Provision.RevisionId, Layer: "observed"},
		Scope:    evidence.Scope{AssetIDs: deliveryTargetIDs(visible)}, Domains: []string{"scope"},
	})
	if err != nil {
		return nil, err
	}
	present := deliveryIDSet(fixed.AssetIDs)
	return slices.DeleteFunc(visible, func(item evidence.DeliveryTarget) bool { return !present[item.ID] }), nil
}

func (s *Service) professionalWorkspace(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "read", false)
	if err != nil {
		return err
	}
	scope, err := deliveryQueryScope(r)
	if err != nil {
		return err
	}
	workspace := h.LifecycleProfessionalWorkspaceType(r.URL.Query().Get("workspace"))
	if !workspace.Valid() {
		return iam.Invalid
	}
	ctx := r.Context()
	b, err := s.chooseDeliveryBaselines(ctx, p, scope)
	if err != nil {
		return err
	}
	var requestedPhase *h.LifecycleDeliveryPhase
	if rawPhase := r.URL.Query().Get("phase"); rawPhase != "" {
		phase := h.LifecycleDeliveryPhase(rawPhase)
		if !phase.Valid() {
			return iam.Invalid
		}
		requestedPhase = &phase
	}
	phase := professionalPhase(requestedPhase, b, workspace)
	b = professionalBaselines(b, scope, workspace)
	targets, scope, err := s.professionalTargetsFor(ctx, p, b, scope, phase, workspace)
	if err != nil {
		return err
	}
	out := h.LifecycleProfessionalWorkspace{Scope: scope, Phase: &phase, Targets: []h.LifecycleProfessionalTarget{},
		Profiles: []h.LifecycleProfessionalProfile{}, Runs: []h.LifecycleProfessionalTest{}}
	plan, err := activeQualificationPlan(ctx, s.IAM.Pool, p)
	if err != nil {
		return err
	}
	if plan != nil {
		for _, profile := range plan.Profiles {
			if profile.Workspace == workspace {
				out.Profiles = append(out.Profiles, profile)
			}
		}
	}
	if b.Planning == nil {
		out.Reason = pointer("professional_planning_missing")
		iam.JSON(w, 200, out)
		return nil
	}
	out.PlanningRevisionId = b.Planning.RevisionId
	actual := professionalActualSource(b, phase, workspace)
	if actual != nil {
		out.ActualRevisionId = actual.RevisionId
		installed := slices.Clone(targets)
		if workspace != "network" {
			installed, err = s.installedProfessionalMembers(ctx, p, b, installed)
			if err != nil {
				return err
			}
		}
		if len(out.Profiles) > 0 {
			installed = slices.DeleteFunc(installed, func(t evidence.DeliveryTarget) bool {
				return !slices.ContainsFunc(out.Profiles, func(profile h.LifecycleProfessionalProfile) bool { return profileApplies(t, profile) })
			})
		}
		after := r.URL.Query().Get("target_cursor")
		targetPage := *r
		targetURL := *r.URL
		tq := targetURL.Query()
		tq.Set("cursor", after)
		targetURL.RawQuery = tq.Encode()
		targetPage.URL = &targetURL
		pg, err := parsePage(&targetPage, p, []any{workspace, phase, scope.Type, scope.Id, out.ActualRevisionId, "targets"})
		if err != nil {
			return err
		}
		if pg.cursor != "" {
			at := slices.IndexFunc(installed, func(item evidence.DeliveryTarget) bool { return item.ID.String() == pg.cursor })
			if at < 0 {
				return failure(409, "DELIVERY_CURSOR_EXPIRED", "The available targets changed.")
			}
			installed = installed[at+1:]
		}
		const targetLimit = 100
		if len(installed) > targetLimit {
			out.TargetNextCursor = pg.token(installed[targetLimit-1].ID.String())
			installed = installed[:targetLimit]
		}
		for _, t := range installed {
			out.Targets = append(out.Targets, professionalTarget(t))
		}
	}
	switch {
	case out.ActualRevisionId == nil && workspace == "network":
		out.Reason = pointer("professional_network_delivery_missing")
	case out.ActualRevisionId == nil:
		out.Reason = pointer("professional_installation_missing")
	case len(out.Profiles) == 0:
		out.Reason = pointer("professional_profile_missing")
	case len(out.Targets) == 0 && workspace == "network":
		out.Reason = pointer("professional_network_targets_missing")
	case len(out.Targets) == 0:
		out.Reason = pointer("professional_targets_missing")
	}
	pg, err := parsePage(r, p, []any{workspace, phase, scope.Type, scope.Id, jsonHash(deliveryTargetIDs(targets)), "history"})
	if err != nil {
		return err
	}
	after, err := pg.afterID()
	if err != nil {
		return err
	}
	if !s.IAM.Allowed(ctx, p.UserID, "autojobs.execution.read", p.TenantID, p.ProjectID, p.DeploymentID) {
		iam.JSON(w, 200, out)
		return nil
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT document-'result'-'evaluations' FROM validation.professional_test
 WHERE `+qualificationScopeSQL+` AND workspace=$4 AND target_ids <@ $5::uuid[]
 AND coalesce(document->>'phase','installed')=$8
 AND ($6::uuid IS NULL OR test_id<$6) ORDER BY test_id DESC LIMIT $7`,
		p.TenantID, p.ProjectID, p.DeploymentID, workspace, deliveryTargetIDs(targets), after, pg.limit+1, phase)
	if err != nil {
		return err
	}
	out.Runs, err = pgx.CollectRows(rows, pgx.RowTo[h.LifecycleProfessionalTest])
	if err != nil {
		return err
	}
	if len(out.Runs) > pg.limit {
		out.Runs = out.Runs[:pg.limit]
		out.NextCursor = pg.token(out.Runs[pg.limit-1].Id.String())
	}
	iam.JSON(w, 200, out)
	return nil
}

func validateProfessionalTargets(profile h.LifecycleProfessionalProfile, selected []evidence.DeliveryTarget) error {
	for _, t := range selected {
		if !profileApplies(t, profile) {
			return failure(422, "PROFESSIONAL_TARGET_NOT_APPLICABLE", "The approved profile does not apply to every selected device.")
		}
	}
	racks := map[uuid.UUID]bool{}
	for _, t := range selected {
		if t.RackID != nil {
			racks[*t.RackID] = true
		}
	}
	switch profile.Unit {
	case "node", "asset":
		if len(selected) != 1 {
			return failure(422, "PROFESSIONAL_UNIT_MISMATCH", "Select one device for this profile.")
		}
	case "rack":
		if len(racks) != 1 || slices.ContainsFunc(selected, func(t evidence.DeliveryTarget) bool { return t.RackID == nil }) {
			return failure(422, "PROFESSIONAL_UNIT_MISMATCH", "Select registered members of one rack.")
		}
	case "multi_rack":
		if len(racks) < 2 || slices.ContainsFunc(selected, func(t evidence.DeliveryTarget) bool { return t.RackID == nil }) {
			return failure(422, "PROFESSIONAL_UNIT_MISMATCH", "Select registered members across multiple racks.")
		}
	case "multi_node":
		if len(selected) < 2 || (profile.Kind == "rdma" || profile.Kind == "network_failover") && len(selected) != 2 {
			return failure(422, "PROFESSIONAL_UNIT_MISMATCH", "Select the real nodes in this coordinated test group.")
		}
	}
	if profile.TargetGroups != nil && len(*profile.TargetGroups) != 0 &&
		!slices.ContainsFunc(*profile.TargetGroups, func(group []uuid.UUID) bool { return sameTestAssets(group, deliveryTargetIDs(selected)) }) {
		return failure(422, "PROFESSIONAL_GROUP_NOT_APPROVED", "Select an exact group listed in this approved profile.")
	}
	return nil
}

func (s *Service) launchProfessionalTest(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "run", true)
	if err != nil {
		return err
	}
	key, err := requestKey(r)
	if err != nil {
		return err
	}
	var input h.LifecycleProfessionalLaunch
	if err := iam.Decode(r, &input); err != nil {
		return err
	}
	test, err := s.startProfessionalTest(r.Context(), p, input, key)
	if err != nil {
		return err
	}
	iam.Audit(r, nil, map[string]any{"test_id": test.Id, "profile_id": test.Profile.Id, "targets": len(test.TargetIds)})
	iam.JSON(w, 202, test)
	return nil
}

func (s *Service) startProfessionalTest(ctx context.Context, p *iam.Principal, input h.LifecycleProfessionalLaunch, key string) (h.LifecycleProfessionalTest, error) {
	var empty h.LifecycleProfessionalTest
	if input.Phase != nil && !input.Phase.Valid() {
		return empty, iam.Invalid
	}
	if err := normalizeProfessionalIDs(input.TargetIds); err != nil {
		return empty, err
	}
	scope, err := normalizeDeliveryScope(&input.Scope)
	if err != nil {
		return empty, err
	}
	plan, err := activeQualificationPlan(ctx, s.IAM.Pool, p)
	if err != nil {
		return empty, err
	}
	if plan == nil {
		return empty, failure(422, "PROFESSIONAL_PROFILE_REQUIRED", "Approve an applicable qualification profile first.")
	}
	idx := slices.IndexFunc(plan.Profiles, func(v h.LifecycleProfessionalProfile) bool { return v.Id == input.ProfileId })
	if idx < 0 {
		return empty, failure(409, "QUALIFICATION_PLAN_CHANGED", "Use a profile in the current approved qualification plan.")
	}
	profile := plan.Profiles[idx]
	b, err := s.chooseDeliveryBaselines(ctx, p, scope)
	if err != nil {
		return empty, err
	}
	phase := professionalPhase(input.Phase, b, profile.Workspace)
	b = professionalBaselines(b, scope, profile.Workspace)
	actual := professionalActualSource(b, phase, profile.Workspace)
	if b.Planning == nil || b.Planning.RevisionId == nil || *b.Planning.RevisionId != input.PlanningRevisionId ||
		actual == nil || actual.RevisionId == nil || *actual.RevisionId != input.ActualRevisionId {
		return empty, failure(409, "PROFESSIONAL_INPUTS_CHANGED", "Refresh the fixed planning and stage evidence.")
	}
	targets, scope, err := s.professionalTargetsFor(ctx, p, b, scope, phase, profile.Workspace)
	if err != nil {
		return empty, err
	}
	allowed := deliveryIDSet(input.TargetIds)
	targets = slices.DeleteFunc(targets, func(t evidence.DeliveryTarget) bool { return !allowed[t.ID] })
	if len(targets) != len(input.TargetIds) {
		return empty, failure(422, "PROFESSIONAL_TARGET_OUTSIDE_SCOPE", "Select targets in the current engineering scope.")
	}
	var selectedPlane *uuid.UUID
	var endpoints map[string]map[string]string
	var primaryPorts, backupPorts *map[string]uuid.UUID
	if profile.Workspace == "network" {
		cfg, err := professionalConfigurationOf(profile)
		if err != nil {
			return empty, err
		}
		if err := validateProfessionalTargets(profile, targets); err != nil {
			return empty, err
		}
		var paths, standbys map[string]evidence.DeliveryNetworkPath
		if profile.Kind == "network_failover" {
			paths, standbys, err = selectNetworkFailoverPaths(targets, cfg, input.NetworkPlaneId, input.NetworkPortIds, input.BackupNetworkPortIds)
		} else {
			paths, err = selectNetworkTestPaths(targets, cfg, input.NetworkPlaneId, input.NetworkPortIds)
		}
		if err != nil {
			return empty, err
		}
		endpoints = make(map[string]map[string]string, len(paths))
		pinned := make(map[string]uuid.UUID, len(paths))
		primaryPorts = &pinned
		standby := make(map[string]uuid.UUID, len(standbys))
		for host, path := range paths {
			pinned[host] = path.LocalPortID
			selectedPlane = &path.PlaneID
			endpoints[host] = map[string]string{
				"plane_id": path.PlaneID.String(), "transport": path.Transport,
				"local_port_id": path.LocalPortID.String(), "remote_port_id": path.RemotePortID.String(),
				"remote_asset_id": path.RemoteAssetID.String(),
			}
			if backup, exists := standbys[host]; exists {
				standby[host] = backup.LocalPortID
				endpoints[host]["backup_local_port_id"] = backup.LocalPortID.String()
				endpoints[host]["backup_remote_port_id"] = backup.RemotePortID.String()
				endpoints[host]["backup_remote_asset_id"] = backup.RemoteAssetID.String()
			}
		}
		if len(standby) > 0 {
			backupPorts = &standby
		}
	} else {
		installed, err := s.installedProfessionalMembers(ctx, p, b, targets)
		if err != nil {
			return empty, err
		}
		if len(installed) != len(targets) {
			return empty, failure(422, "PROFESSIONAL_INSTALLATION_REQUIRED", "Every target needs its fixed installation delivery evidence.")
		}
		if err := validateProfessionalTargets(profile, installed); err != nil {
			return empty, err
		}
	}
	if input.PreviousId != nil {
		prior, _, err := readProfessionalTest(ctx, s.IAM.Pool, p, *input.PreviousId)
		if err != nil {
			return empty, err
		}
		if prior.Profile.Kind != profile.Kind || prior.Profile.Unit != profile.Unit ||
			!sameTestAssets(prior.TargetIds, input.TargetIds) {
			return empty, failure(422, "PROFESSIONAL_RETEST_SCOPE_MISMATCH", "A retest must use the original test kind and exact member set.")
		}
		if prior.NetworkPlaneId != nil && (selectedPlane == nil || *prior.NetworkPlaneId != *selectedPlane) {
			return empty, failure(422, "PROFESSIONAL_RETEST_SCOPE_MISMATCH", "A network retest must use the original registered network plane.")
		}
	}
	flow, ok := s.TestFlows.(professionalFlows)
	if !ok {
		return empty, iam.Unavailable
	}
	if !s.IAM.Allowed(ctx, p.UserID, "autojobs.execution.launch", p.TenantID, p.ProjectID, p.DeploymentID) {
		return empty, iam.Denied
	}
	config := profile.Configuration
	parameters := []any{profile.Id, input.PlanningRevisionId, input.ActualRevisionId, input.TargetIds, config}
	if endpoints != nil || actual.ReleaseId != nil {
		parameters = append(parameters, actual.ReleaseId, endpoints)
	}
	params := map[string]any{
		"kind": string(profile.Kind), "protocol_revision_id": profile.Id.String(),
		"parameter_digest":     jsonHash(parameters),
		"planning_revision_id": input.PlanningRevisionId.String(), "actual_revision_id": input.ActualRevisionId.String(),
		"configuration": config,
	}
	if endpoints != nil {
		params["network_endpoints"] = endpoints
	}
	if actual.ReleaseId != nil {
		params["source_release_id"] = actual.ReleaseId.String()
	}
	def, binding, err := flow.TaskBinding(ctx, *p, professionalTaskKey, params)
	if err != nil {
		return empty, err
	}
	requestID := uuid.NewSHA1(p.UserID, []byte(p.ProjectID.String()+"/"+uuidString(p.DeploymentID)+"/professional/"+key))
	execution, err := flow.LaunchAutoJob(ctx, *p, requestID.String(), f.AutoJobLaunch{
		TaskKey: def.TaskKey, InputSchemaVersion: def.InputSchemaVersion, ExpectedBindingRevision: &binding.BindingRevision,
		RequestId: requestID, TargetAssets: input.TargetIds, Parameters: params,
	})
	if err != nil {
		return empty, err
	}
	test := h.LifecycleProfessionalTest{Id: execution.KeelExecutionId, Profile: profile, TargetIds: input.TargetIds, Scope: scope,
		PlanningRevisionId: input.PlanningRevisionId, ActualRevisionId: input.ActualRevisionId, CreatedAt: time.Now().UTC(),
		State: "queued", RequestedBy: &p.UserID, Phase: &phase, NetworkPlaneId: selectedPlane, NetworkPortIds: primaryPorts, BackupNetworkPortIds: backupPorts, ExecutionStatus: pointer(string(execution.Status)), PreviousId: input.PreviousId}
	// Flows 先持久化同一幂等请求。客户端重试时再补齐 Validation 记录，不会发起第二次实测。
	_, err = s.IAM.Pool.Exec(ctx, `INSERT INTO validation.professional_test
 (test_id,tenant_id,project_id,deployment_id,profile_id,planning_revision_id,actual_revision_id,workspace,target_ids,document)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) ON CONFLICT(test_id) DO NOTHING`,
		test.Id, p.TenantID, p.ProjectID, p.DeploymentID, profile.Id, test.PlanningRevisionId, test.ActualRevisionId, profile.Workspace, input.TargetIds, marsh(test))
	if err != nil {
		return empty, err
	}
	test, done, err := readProfessionalTest(ctx, s.IAM.Pool, p, test.Id)
	if err == nil && !done {
		err = s.ensureProfessionalResultJob(ctx, p, test)
	}
	return test, err
}

func readProfessionalTest(ctx context.Context, db queryRower, p *iam.Principal, id uuid.UUID) (h.LifecycleProfessionalTest, bool, error) {
	var item h.LifecycleProfessionalTest
	var done bool
	err := db.QueryRow(ctx, "SELECT document,completed FROM validation.professional_test WHERE "+qualificationScopeSQL+
		" AND test_id=$4", p.TenantID, p.ProjectID, p.DeploymentID, id).Scan(&item, &done)
	return item, done, scopeError(err)
}

func (s *Service) getProfessionalTest(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "read", false)
	if err != nil {
		return err
	}
	id, err := iam.ID(r, "test_id")
	if err != nil {
		return err
	}
	ctx := r.Context()
	test, done, err := readProfessionalTest(ctx, s.IAM.Pool, p, id)
	if err != nil {
		return err
	}
	if !s.IAM.Allowed(ctx, p.UserID, "autojobs.execution.read", p.TenantID, p.ProjectID, p.DeploymentID) {
		return iam.Denied
	}
	if err := s.authorizeProfessionalTargets(ctx, p, test); err != nil {
		return err
	}
	if !done {
		if err := s.observeProfessionalTest(ctx, p, &test); err != nil {
			return err
		}
	}
	iam.JSON(w, 200, test)
	return nil
}

func (s *Service) authorizeProfessionalTargets(ctx context.Context, p *iam.Principal, test h.LifecycleProfessionalTest) error {
	for _, rev := range []uuid.UUID{test.PlanningRevisionId, test.ActualRevisionId} {
		fixed, err := s.CMDB.ReadLifecycleEvidence(ctx, *p, evidence.Request{
			Baseline: evidence.Baseline{Kind: "cmdb_revision", ID: rev, Layer: "recorded"},
			Scope:    evidence.Scope{AssetIDs: test.TargetIds}, Domains: []string{"scope"},
		})
		if err != nil {
			return err
		}
		if !sameTestAssets(fixed.AssetIDs, test.TargetIds) {
			return iam.Denied
		}
	}
	return nil
}

func (s *Service) refreshProfessionalTest(ctx context.Context, p *iam.Principal, test *h.LifecycleProfessionalTest) error {
	flow, ok := s.TestFlows.(professionalFlows)
	if !ok {
		return iam.Unavailable
	}
	execution, err := flow.ReadExecution(ctx, *p, test.Id)
	if err != nil {
		return err
	}
	test.ExecutionStatus = pointer(string(execution.Status))
	switch execution.Status {
	case "queued", "running":
		test.State = h.LifecycleProfessionalTestState(execution.Status)
		return nil
	case "cancelled":
		test.State = "cancelled"
	case "failed", "timed_out":
		test.State = "failed"
	default:
		test.State = "insufficient_evidence"
	}
	raw, err := flow.ReadLifecycleProfessionalResult(ctx, *p, test.Id)
	if err != nil {
		var detail *iam.Failure
		if !errors.As(err, &detail) || detail.Status != http.StatusUnprocessableEntity && detail.Code != "VALIDATION_SPECIALIST_RESULT_UNAVAILABLE" {
			return err
		}
		test.Message = textRef(detail.Code)
	} else {
		var result h.LifecycleProfessionalResult
		if err := json.Unmarshal(raw, &result); err != nil {
			return err
		}
		if result.MeasurementCount != nil {
			err := s.evaluateAndStoreProfessionalDataset(ctx, p, test, &result)
			if err == nil {
				return nil
			}
			var problem *iam.Failure
			if !errors.As(err, &problem) || problem.Status != http.StatusUnprocessableEntity {
				return err
			}
			test.Message = pointer("professional_result_invalid")
		} else {
			checks, state, err := evaluateProfessionalResult(test.Profile, test.TargetIds, result)
			if err != nil {
				test.Message = pointer("professional_result_invalid")
			} else if err := s.applyProfessionalEvaluation(ctx, p, test, result, checks, state); err != nil {
				return err
			}
		}
	}
	return storeCompletedProfessional(ctx, s.IAM.Pool, p, test)
}

func (s *Service) professionalRankIdentities(ctx context.Context, p *iam.Principal, test h.LifecycleProfessionalTest, ranks []h.LifecycleProfessionalRank) (bool, error) {
	snapshot, err := s.CMDB.ReadLifecycleEvidence(ctx, *p, evidence.Request{
		Baseline: evidence.Baseline{Kind: "cmdb_revision", ID: test.ActualRevisionId, Layer: "observed"},
		Scope:    evidence.Scope{AssetIDs: test.TargetIds}, Domains: []string{"gpu"},
	})
	if err != nil {
		return false, err
	}
	verified := make(map[string]uuid.UUID)
	conflicting := make(map[string]bool)
	for _, rec := range snapshot.Records {
		if rec.Rule == "gpu.identity" && rec.State == "present" && strings.HasSuffix(rec.Key, ":gpu_uuid") && rec.Value.Text != nil {
			key := strings.ToLower(*rec.Value.Text)
			if prior, exists := verified[key]; exists && prior != rec.Subject.AssetID {
				conflicting[key] = true
			}
			verified[key] = rec.Subject.AssetID
		}
	}
	for _, rank := range ranks {
		key := strings.ToLower(rank.GpuUuid)
		if conflicting[key] || verified[key] != rank.AssetId {
			return false, nil
		}
	}
	return true, nil
}
