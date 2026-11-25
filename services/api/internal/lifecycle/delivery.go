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
	"golang.org/x/sync/errgroup"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/lifecycle/evidence"
	h "keel/services/api/internal/platform/httpapi"
)

const deliveryRuleRevision = "engineering-delivery-1"
const deliveryScope = " AND r.document ? 'delivery_baselines'"

type deliveryDefinition struct {
	key, label string
	domain     h.LifecycleDomain
	action     h.LifecycleDeliveryCheckAction
	source     string
	required   bool
}

var deliveryDefinitions = []deliveryDefinition{
	{"planning_scope", "Planned equipment and model identity", "inventory", "kickoff", "planning", true},
	{"placement", "Rack and mount placement", "placement", "topology", "planning", false},
	{"network_delivery", "Published network configuration and readback", "network", "fabric", "fabric", true},
	{"network_assurance", "Network operational evidence", "network", "fabric", "fabric", false},
	{"physical_links", "Planned ports against LLDP and as-built links", "connectivity", "topology", "fabric", false},
	{"ipam", "Planned and actual interface addresses", "ipam", "fabric", "fabric", false},
	{"installation_delivery", "Nodes and compute trays formally delivered", "inventory", "provision", "provision", true},
	{"hardware_inventory", "Installed hardware against the model", "hardware", "provision", "provision", true},
	{"software_baseline", "OS, GPU driver and firmware baseline", "software", "provision", "provision", true},
	{"gpu_identity", "GPU quantity and verified identities", "gpu", "provision", "provision", true},
	{"gpu_fabric", "Recorded NVLink and NVSwitch interconnect", "gpu", "topology", "provision", false},
	{"performance", "GPU and network performance tests", "evidence", "provision", "provision", false},
}

func (definition deliveryDefinition) check() h.LifecycleDeliveryCheck {
	return h.LifecycleDeliveryCheck{Key: definition.key, Label: definition.label, Domain: definition.domain,
		Action: definition.action, Required: definition.required, State: "ready"}
}

func (s *Service) chooseDeliveryBaselines(ctx context.Context, p *iam.Principal, scope h.LifecycleDeliveryScope) (h.LifecycleDeliveryBaselines, error) {
	var out h.LifecycleDeliveryBaselines
	var selected *evidence.Source
	var owner EvidenceOwner
	switch scope.Type {
	case "fabric_delivery":
		owner = s.Fabric
	case "provision_delivery":
		owner = s.Provision
	}
	var release *uuid.UUID
	if scope.Type == "fabric_delivery" || scope.Type == "provision_delivery" {
		if owner == nil || scope.Id == nil {
			return out, iam.Missing
		}
		// 选择历史交付时沿回执解析它的规划来源，避免同最新项目规划混用。
		stored, err := owner.ReadLifecycleEvidence(ctx, *p, evidence.Request{
			Baseline: evidence.Baseline{Kind: string(scope.Type), ID: *scope.Id, Layer: "observed"},
			Domains:  []string{"scope"},
		})
		if err != nil {
			return out, err
		}
		if stored.Source.ReleaseID == nil || stored.Source.RevisionID == nil {
			return out, iam.Missing
		}
		selected, release = &stored.Source, stored.Source.ReleaseID
	}
	planned, err := s.Kickoff.ReadLifecyclePlanningSource(ctx, *p, release)
	if errors.Is(err, iam.Missing) || errors.Is(err, iam.Denied) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.Planning = sourceOf(planned)
	if planned.RevisionID == nil {
		return out, nil
	}
	group, groupCtx := errgroup.WithContext(ctx)
	group.Go(func() error {
		if selected != nil && scope.Type == "fabric_delivery" {
			out.Fabric = sourceOf(*selected)
			out.FabricHistory = &[]h.LifecycleSource{*out.Fabric}
			return nil
		}
		sources, err := s.compatibleDeliveries(groupCtx, p, s.Fabric, "fabric_delivery", *planned.RevisionID)
		if len(sources) > 0 {
			out.Fabric, out.FabricHistory = &sources[0], &sources
		}
		return err
	})
	group.Go(func() error {
		if selected != nil && scope.Type == "provision_delivery" {
			out.Provision = sourceOf(*selected)
			out.ProvisionHistory = &[]h.LifecycleSource{*out.Provision}
			return nil
		}
		sources, err := s.compatibleDeliveries(groupCtx, p, s.Provision, "provision_delivery", *planned.RevisionID)
		if len(sources) > 0 {
			out.Provision, out.ProvisionHistory = &sources[0], &sources
		}
		return err
	})
	err = group.Wait()
	return out, err
}

func (s *Service) compatibleDeliveries(ctx context.Context, p *iam.Principal, owner EvidenceOwner, kind string, planning uuid.UUID) ([]h.LifecycleSource, error) {
	if owner == nil {
		return nil, nil
	}
	sources, err := owner.ListLifecycleSources(ctx, *p)
	if errors.Is(err, iam.Denied) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	known := map[uuid.UUID]bool{}
	var matched []h.LifecycleSource
	for _, source := range sources {
		if source.Kind != kind || source.ReleaseID == nil || source.RevisionID == nil {
			continue
		}
		compatible, found := known[*source.ReleaseID]
		if !found {
			official, err := s.Kickoff.ReadLifecyclePlanningSource(ctx, *p, source.ReleaseID)
			var problem *iam.Failure
			switch {
			case err == nil:
				compatible = official.RevisionID != nil && *official.RevisionID == planning
			case errors.Is(err, iam.Missing), errors.Is(err, iam.Denied):
			case errors.As(err, &problem) && problem.Code == "DELIVERY_PLANNING_LINEAGE_AMBIGUOUS":
			default:
				return nil, err
			}
			known[*source.ReleaseID] = compatible
		}
		if compatible {
			matched = append(matched, *sourceOf(source))
		}
	}
	return matched, nil
}

func previewDeliveryChecks(baselines h.LifecycleDeliveryBaselines, phase h.LifecycleDeliveryPhase, targets []evidence.DeliveryTarget, workspace *h.LifecycleEngineeringWorkspace) []h.LifecycleDeliveryCheck {
	network, compute, gpu := false, false, false
	for _, t := range targets {
		network = network || t.Group == "network"
		compute = compute || t.Group == "compute"
		gpu = gpu || t.AssetType == "compute_tray" || t.ExpectedGPUCount != nil && *t.ExpectedGPUCount > 0
	}
	definitions := engineeringDefinitions(workspace)
	checks := make([]h.LifecycleDeliveryCheck, 0, len(definitions))
	for _, definition := range definitions {
		check := definition.check()
		switch {
		case baselines.Planning == nil:
			check.State, check.Reason = "missing_evidence", pointer("planning_source_missing")
		case !engineeringEligibility(phase, definition, workspace), definition.source == "fabric" && !network,
			definition.source == "provision" && !compute, definition.domain == "gpu" && !gpu:
			check.State = "not_applicable"
		case definition.key == "performance":
			check.State, check.Reason = "missing_evidence", pointer("performance_source_missing")
		case workspace != nil && *workspace == "network" && phase == "planning" &&
			(definition.key == "physical_links" || definition.key == "ipam"):
			// 规划端接与地址意图可在实际交付前单独核查。
		case definition.source == "fabric" && baselines.Fabric == nil:
			check.State, check.Reason = "missing_evidence", pointer("fabric_delivery_missing")
		case definition.source == "provision" && baselines.Provision == nil:
			check.State, check.Reason = "missing_evidence", pointer("provision_delivery_missing")
		}
		checks = append(checks, check)
	}
	return checks
}

const deliveryRunMatch = ` AND r.document->>'delivery_phase'=$4 AND r.document#>>'{delivery_scope,type}'=$5
 AND coalesce(r.document#>>'{delivery_scope,id}','')=$6 AND coalesce(r.document->>'delivery_check_key','')=$7`

func readLatestDeliveryRun(ctx context.Context, db queryRower, p *iam.Principal, scope h.LifecycleDeliveryScope, phase h.LifecycleDeliveryPhase, workspace *h.LifecycleEngineeringWorkspace, checkKey, stateCondition string, rows bool) (h.LifecycleRun, error) {
	columns := runColumns
	if rows {
		columns = strings.Replace(columns, "r.document-'delivery_rows'", "r.document", 1)
	}
	return scanRun(db.QueryRow(ctx, "SELECT "+columns+runTables+" WHERE "+scopeSQL+deliveryScope+deliveryRunMatch+" AND coalesce(r.document->>'delivery_workspace','')=coalesce($8::text,'')"+stateCondition+
		" ORDER BY r.run_id DESC LIMIT 1", p.TenantID, p.ProjectID, p.DeploymentID, phase, scope.Type, scopeIDString(scope), checkKey, workspace))
}

func scopeIDString(scope h.LifecycleDeliveryScope) string {
	if scope.Id == nil {
		return ""
	}
	return scope.Id.String()
}

func sameDeliveryBaselines(a, b *h.LifecycleDeliveryBaselines) bool {
	if a == nil || b == nil {
		return false
	}
	type identity struct {
		id, revision, release, input uuid.UUID
	}
	id := func(source *h.LifecycleSource) identity {
		var key identity
		if source == nil {
			return key
		}
		if source.Id != nil {
			key.id = *source.Id
		}
		if source.RevisionId != nil {
			key.revision = *source.RevisionId
		}
		if source.ReleaseId != nil {
			key.release = *source.ReleaseId
		}
		if source.InputRevisionId != nil {
			key.input = *source.InputRevisionId
		}
		return key
	}
	same := func(x, y *[]h.LifecycleSource) bool {
		if x == nil || y == nil {
			return x == y
		}
		return slices.EqualFunc(*x, *y, func(left, right h.LifecycleSource) bool { return id(&left) == id(&right) })
	}
	return id(a.Planning) == id(b.Planning) && same(a.FabricHistory, b.FabricHistory) && same(a.ProvisionHistory, b.ProvisionHistory)
}

func deliverySigningReason(run h.LifecycleRun, current *h.LifecycleDeliveryBaselines) string {
	if run.DeliveryPhase == nil || run.DeliveryCheckKey != nil {
		return "delivery_check_required"
	}
	oldPhase := filterDeliverySources(*run.DeliveryPhase, *run.DeliveryBaselines)
	currentPhase := filterDeliverySources(*run.DeliveryPhase, *current)
	if !sameDeliveryBaselines(&oldPhase, &currentPhase) {
		return "delivery_inputs_changed"
	}
	if run.State != "complete" && run.State != "partial" || run.EvidenceHash == nil || run.DeliveryChecks == nil {
		return "delivery_check_required"
	}
	requiredEvaluated := false
	for _, check := range *run.DeliveryChecks {
		if !check.Required || check.State == "not_applicable" {
			continue
		}
		if check.Eligible == nil || check.Compared == nil || *check.Compared != *check.Eligible || *check.Compared == 0 {
			return "required_delivery_evidence_missing"
		}
		requiredEvaluated = true
	}
	if !requiredEvaluated {
		return "required_delivery_evidence_missing"
	}
	return ""
}

func (s *Service) deliveryDecisionFreshness(ctx context.Context, p *iam.Principal, run h.LifecycleRun, current h.LifecycleDeliveryBaselines, targets []evidence.DeliveryTarget) (string, error) {
	if run.DeliveryMembersHash == nil || *run.DeliveryMembersHash != jsonHash(deliveryTargetIDs(targets)) {
		return "delivery_inputs_changed", nil
	}
	if run.DeliveryPhase == nil || *run.DeliveryPhase != "installed" || current.Planning == nil || current.Planning.RevisionId == nil {
		return "", nil
	}
	tests, err := s.selectFieldTestEvidence(ctx, p, *current.Planning.RevisionId, deliveryTargetIDs(targets))
	if err != nil {
		return "", err
	}
	selected := make([]uuid.UUID, len(tests))
	for i, test := range tests {
		selected[i] = test.Id
	}
	if !slices.Equal(selected, ids(run.DeliveryTestEvidenceIds)) {
		return "delivery_inputs_changed", nil
	}
	return "", nil
}

func (s *Service) deliveryWorkspace(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "read", false)
	if err != nil {
		return err
	}
	selected, err := deliveryQueryScope(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	var workspace *h.LifecycleEngineeringWorkspace
	if value := r.URL.Query().Get("workspace"); value != "" {
		requested := h.LifecycleEngineeringWorkspace(value)
		if !requested.Valid() {
			return iam.Invalid
		}
		workspace = &requested
	}
	baselines, err := s.chooseDeliveryBaselines(ctx, p, selected)
	if err != nil {
		return err
	}
	var requested *h.LifecycleDeliveryPhase
	if raw := r.URL.Query().Get("phase"); raw != "" {
		phase := h.LifecycleDeliveryPhase(raw)
		if !phase.Valid() {
			return iam.Invalid
		}
		requested = &phase
	}
	phase := deliveryPhase(requested, baselines)
	selectedBaselines := baselines
	if workspace != nil {
		selectedBaselines = phaseWorkspaceBaselines(phase, baselines, selected)
	}
	targets, selected, err := s.targetsForWorkspace(ctx, p, selectedBaselines, selected, workspace)
	if err != nil {
		return err
	}
	out := h.LifecycleDeliveryWorkspace{
		Planning: baselines.Planning, Fabric: baselines.Fabric, Provision: baselines.Provision,
		FabricHistory: baselines.FabricHistory, ProvisionHistory: baselines.ProvisionHistory,
		Scope: &selected, Phase: &phase, Workspace: workspace, Checks: previewDeliveryChecks(baselines, phase, targets, workspace),
		CanRun: len(targets) > 0, SignReason: pointer("delivery_check_required"),
	}
	if workspace != nil {
		runs, err := s.latestEngineeringChecks(ctx, s.IAM.Pool, p, selected, phase, *workspace)
		if err != nil {
			return err
		}
		if err := s.engineeringProjection(ctx, p, runs, phase, baselines, targets, &out); err != nil {
			return err
		}
		if err := fillDeliveryMatrix(r, p, baselines, phase, selected, targets, out.Rows, &out); err != nil {
			return err
		}
		iam.JSON(w, 200, out)
		return nil
	}
	var frozenRows *[]h.LifecycleDeliveryRow
	run, err := readLatestDeliveryRun(ctx, s.IAM.Pool, p, selected, phase, nil, "", "", true)
	if err == nil {
		if err = s.visibleDeliveryRun(ctx, p, run); err != nil {
			return err
		}
		reason := deliverySigningReason(run, &baselines)
		if run.State == "complete" || run.State == "partial" {
			fresh, err := s.deliveryDecisionFreshness(ctx, p, run, baselines, targets)
			if err != nil {
				return err
			}
			if fresh != "" {
				reason = fresh
			}
		}
		if reason == "" {
			var blockers bool
			err = s.IAM.Pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM validation.comparison_finding f WHERE f.run_id=$1 AND f.blocking AND "+openFindingSQL+")", run.Id).Scan(&blockers)
			if err != nil {
				return err
			}
			if blockers {
				reason = "unresolved_delivery_blockers"
			}
		}
		if reason != "delivery_inputs_changed" {
			frozenRows = run.DeliveryRows
		}
		run.DeliveryRows = nil
		out.LatestRun = &run
		out.ReadyToSign, out.SignReason = reason == "", textRef(reason)
	} else if !errors.Is(err, iam.Missing) {
		return err
	}
	report, err := scanAcceptance(s.IAM.Pool.QueryRow(ctx, "SELECT a.document||'{\"findings\":[]}'::jsonb"+acceptanceTables+" WHERE "+
		scopeSQL+deliveryScope+deliveryRunMatch+" ORDER BY a.acceptance_id DESC LIMIT 1",
		p.TenantID, p.ProjectID, p.DeploymentID, phase, selected.Type, scopeIDString(selected), ""))
	if err == nil {
		if err := s.visibleDeliveryRun(ctx, p, report.Run); err != nil {
			return err
		}
		out.LatestAcceptance = &report
	} else if !errors.Is(err, iam.Missing) {
		return err
	}
	if err := fillDeliveryMatrix(r, p, baselines, phase, selected, targets, frozenRows, &out); err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}

func fillDeliveryMatrix(r *http.Request, p *iam.Principal, b h.LifecycleDeliveryBaselines, phase h.LifecycleDeliveryPhase,
	scope h.LifecycleDeliveryScope, targets []evidence.DeliveryTarget, frozen *[]h.LifecycleDeliveryRow, out *h.LifecycleDeliveryWorkspace) error {
	query := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	if len(query) > 150 {
		return iam.Invalid
	}
	pg, err := parsePage(r, p, []any{scope.Type, scope.Id, phase, query, out.Workspace, jsonHash(filterDeliverySources(phase, b))})
	if err != nil {
		return err
	}
	pg.limit = 40
	rows := []h.LifecycleDeliveryRow{}
	options := []h.LifecycleDeliveryScope{{Type: "project"}}
	fixed := map[string]h.LifecycleDeliveryRow{}
	if frozen != nil {
		for _, row := range *frozen {
			fixed[deliveryScopeKey(row.Scope)] = row
		}
	}
	groups := engineeringGroups(scope, targets, out.Workspace)
	for _, group := range groups {
		if len(options) < 81 {
			options = append(options, group.scope)
		}
		if query != "" && !(group.scope.Label != nil && strings.Contains(strings.ToLower(*group.scope.Label), query)) &&
			!slices.ContainsFunc(group.members, func(item evidence.DeliveryTarget) bool {
				return strings.Contains(strings.ToLower(item.Label+" "+item.Role+" "+item.ID.String()), query)
			}) {
			continue
		}
		fixedRow, ok := fixed[deliveryScopeKey(group.scope)]
		row := fixedRow
		if !ok || out.Workspace != nil {
			row = h.LifecycleDeliveryRow{Scope: group.scope, Cells: []h.LifecycleDeliveryCell{}}
			checks := previewDeliveryChecks(b, phase, group.members, out.Workspace)
			for i, def := range engineeringDefinitions(out.Workspace) {
				check := checks[i]
				for _, cell := range fixedRow.Cells {
					if at := slices.IndexFunc(cell.Checks, func(value h.LifecycleDeliveryCheck) bool { return value.Key == def.key }); at >= 0 {
						check = cell.Checks[at]
						break
					}
				}
				addDeliveryCell(&row, def, check)
			}
		}
		rows = append(rows, row)
	}
	for _, list := range []*[]h.LifecycleSource{b.FabricHistory, b.ProvisionHistory} {
		if list == nil {
			continue
		}
		for _, source := range *list {
			if len(options) >= 100 {
				break
			}
			options = append(options, h.LifecycleDeliveryScope{Type: h.LifecycleDeliveryScopeType(source.Kind), Id: source.Id, Label: textRef(source.Label)})
		}
	}
	if pg.cursor != "" {
		i := slices.IndexFunc(rows, func(row h.LifecycleDeliveryRow) bool { return deliveryScopeKey(row.Scope) == pg.cursor })
		if i < 0 {
			return failure(409, "DELIVERY_CURSOR_EXPIRED", "Refresh the delivery workbench to continue.")
		}
		rows = rows[i+1:]
	}
	if len(rows) > pg.limit {
		rows = rows[:pg.limit]
		out.NextCursor = pg.token(deliveryScopeKey(rows[len(rows)-1].Scope))
	}
	out.Rows, out.ScopeOptions = &rows, &options
	return nil
}

func (s *Service) createDeliveryRun(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "run", true)
	if err != nil {
		return err
	}
	key, err := requestKey(r)
	if err != nil {
		return err
	}
	var input h.LifecycleDeliveryRequest
	if r.ContentLength != 0 {
		if err = iam.Decode(r, &input); err != nil {
			return err
		}
	}
	selected, err := normalizeDeliveryScope(input.Scope)
	if err != nil {
		return err
	}
	input.Scope = &selected
	if input.Phase != nil && !input.Phase.Valid() || input.Workspace != nil && !input.Workspace.Valid() {
		return iam.Invalid
	}
	checkKey := ""
	if input.CheckKey != nil {
		checkKey = *input.CheckKey
		if !slices.ContainsFunc(engineeringDefinitions(input.Workspace), func(d deliveryDefinition) bool { return d.key == checkKey }) {
			return iam.Invalid
		}
	}
	requestHash := jsonHash(input)
	ctx, stop := context.WithTimeout(r.Context(), 20*time.Second)
	defer stop()
	// 重试保留原批次，即使用户等待期间上游又发布了新交付。
	findRetry := func(db queryRower) (uuid.UUID, error) {
		var id uuid.UUID
		var acceptedHash string
		err := db.QueryRow(ctx, "SELECT r.run_id,r.request_hash FROM validation.comparison_run r WHERE "+
			scopeSQL+" AND r.actor_id=$4 AND r.request_key=$5", p.TenantID, p.ProjectID, p.DeploymentID, p.UserID, key).Scan(&id, &acceptedHash)
		if err == nil && acceptedHash != requestHash {
			return uuid.Nil, iam.Conflict
		}
		return id, err
	}
	if prior, err := findRetry(s.IAM.Pool); err == nil {
		run, err := readRun(ctx, s.IAM.Pool, p, prior)
		if err == nil {
			iam.JSON(w, 202, run)
		}
		return err
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}

	baselines, err := s.chooseDeliveryBaselines(ctx, p, selected)
	if err != nil {
		return err
	}
	if baselines.Planning == nil || baselines.Planning.RevisionId == nil {
		return failure(422, "DELIVERY_PLANNING_REQUIRED", "Confirm and commit a planning baseline in Kickoff first.")
	}
	phase := deliveryPhase(input.Phase, baselines)
	if input.Workspace != nil {
		baselines = phaseWorkspaceBaselines(phase, baselines, selected)
	}
	targets, selected, err := s.targetsForWorkspace(ctx, p, baselines, selected, input.Workspace)
	if err != nil {
		return err
	}
	if len(targets) == 0 {
		return failure(422, "DELIVERY_TARGETS_REQUIRED", "Select an engineering scope with planned implementation targets.")
	}
	if input.PreviousRunId != nil {
		previous, err := readRun(ctx, s.IAM.Pool, p, *input.PreviousRunId)
		if err != nil {
			return err
		}
		if previous.DeliveryScope == nil || previous.DeliveryPhase == nil || *previous.DeliveryPhase != phase ||
			(previous.State != "complete" && previous.State != "partial") {
			return failure(409, "DELIVERY_RECHECK_SCOPE_MISMATCH", "Select an eligible delivery check in this phase.")
		}
		if err := s.visibleDeliveryRun(ctx, p, previous); err != nil {
			return err
		}
		if input.Workspace != nil {
			if previous.DeliveryWorkspace == nil || *previous.DeliveryWorkspace != *input.Workspace {
				return failure(409, "DELIVERY_RECHECK_SCOPE_MISMATCH", "Choose a check from the current engineering workspace.")
			}
			if deliveryScopeKey(*previous.DeliveryScope) != deliveryScopeKey(selected) {
				parent, _, err := s.targetsForWorkspace(ctx, p, *previous.DeliveryBaselines, *previous.DeliveryScope, input.Workspace)
				if err != nil {
					return err
				}
				contained := deliveryIDSet(deliveryTargetIDs(parent))
				for _, target := range targets {
					if !contained[target.ID] {
						return failure(409, "DELIVERY_RECHECK_SCOPE_MISMATCH", "The selected targets are outside the original engineering check.")
					}
				}
			}
		}
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	left := h.LifecycleBaseline{Kind: "cmdb_revision", Id: baselines.Planning.RevisionId, Layer: pointer(h.LifecycleBaselineLayer("planned"))}
	right := left
	for _, source := range []*h.LifecycleSource{baselines.Fabric, baselines.Provision} {
		if source != nil {
			right = h.LifecycleBaseline{Kind: source.Kind, Id: source.Id, Layer: pointer(h.LifecycleBaselineLayer("observed"))}
		}
	}
	run := h.LifecycleRun{
		Id: id, ProjectId: *p.ProjectID, DeploymentId: p.DeploymentID, State: "queued", CreatedAt: time.Now().UTC(),
		RequestedBy: p.UserID, ProfileRevisionId: uuid.NewSHA1(uuid.NameSpaceURL, []byte(deliveryRuleRevision)),
		RuleSetRevision: deliveryRuleRevision, EngineVersion: engineVersion, DeliveryBaselines: &baselines,
		DeliveryScope: &selected, DeliveryPhase: &phase, DeliveryWorkspace: input.Workspace, DeliveryCheckKey: input.CheckKey, PreviousRunId: input.PreviousRunId,
		DeliveryMembersHash: pointer(jsonHash(deliveryTargetIDs(targets))),
		DeliveryChecks:      pointer(previewDeliveryChecks(baselines, phase, targets, input.Workspace)), LeftSource: baselines.Planning, Domains: []h.LifecycleDomainSummary{},
		Request: h.LifecycleCreate{ComparisonType: "cross_stage", LeftBaseline: left, RightBaseline: right,
			Domains: []h.LifecycleDomain{"inventory", "placement", "connectivity", "ipam", "network", "hardware", "software", "gpu", "evidence"}},
	}
	if input.Workspace == nil && phase == "installed" && (checkKey == "" || checkKey == "performance") {
		tests, err := s.selectFieldTestEvidence(ctx, p, *baselines.Planning.RevisionId, deliveryTargetIDs(targets))
		if err != nil {
			return err
		}
		fieldIDs := make([]uuid.UUID, len(tests))
		for i, test := range tests {
			fieldIDs[i] = test.Id
		}
		run.DeliveryTestEvidenceIds = &fieldIDs
	}
	if input.Workspace != nil && *input.Workspace == "facilities" {
		if err := s.freezeFacilityInputs(ctx, p, &run, targets); err != nil {
			return err
		}
	}
	err = s.IAM.Transaction(r.WithContext(ctx), "validation.delivery.check", id.String(), func(tx pgx.Tx) error {
		if err := s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, "validation.run", true); err != nil {
			return err
		}
		scopeHash := jsonHash([]any{selected.Type, selected.Id, phase, input.Workspace, checkKey})
		lockKey := p.ProjectID.String() + "/" + scopeHash
		if p.DeploymentID != nil {
			lockKey += "/" + p.DeploymentID.String()
		}
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "validation/delivery/"+lockKey); err != nil {
			return err
		}
		if prior, err := findRetry(tx); err == nil {
			run, err = readRun(ctx, tx, p, prior)
			return err
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		active, err := readLatestDeliveryRun(ctx, tx, p, selected, phase, input.Workspace, checkKey, " AND r.state IN ('queued','running') AND j.status IN ('queued','running')", false)
		if err == nil {
			run = active
			return nil
		}
		if !errors.Is(err, iam.Missing) {
			return err
		}
		if run.PreviousRunId == nil {
			previous, err := readLatestDeliveryRun(ctx, tx, p, selected, phase, input.Workspace, "", " AND r.state IN ('complete','partial')", false)
			if err == nil {
				run.PreviousRunId = &previous.Id
			} else if !errors.Is(err, iam.Missing) {
				return err
			}
		}
		job, err := s.Worker.EnqueueTx(ctx, tx, *p.TenantID, *p.ProjectID, jobs.KindLifecycleComparison, id.String(), marsh(id))
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO validation.comparison_run(run_id,tenant_id,project_id,deployment_id,actor_id,job_id,previous_run_id,
 request_key,request_hash,scope_hash,state,document) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,'queued',$11)`,
			id, p.TenantID, p.ProjectID, p.DeploymentID, p.UserID, job, run.PreviousRunId, key, requestHash, scopeHash, marsh(run))
		if err == nil {
			iam.Audit(r, nil, map[string]any{"run_id": id, "planning_revision": baselines.Planning.RevisionId})
		}
		return err
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 202, run)
	return nil
}
