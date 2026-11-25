package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/lifecycle/evidence"
	h "keel/services/api/internal/platform/httpapi"
)

const professionalSuitesRoute = "/api/v1/validation/professional-suites"

type savedSuite struct {
	h.LifecycleProfessionalSuiteRun
	PlanningRevision uuid.UUID                                          `json:"planning_revision"`
	ActualRevisions  map[h.LifecycleProfessionalWorkspaceType]uuid.UUID `json:"actual_revisions"`
	PreviousTests    map[uuid.UUID]uuid.UUID                            `json:"previous_tests,omitempty"`
}

func (s *Service) registerQualificationExtensions(mux *http.ServeMux) {
	s.IAM.Route(mux, "GET "+professionalTestsRoute+"/{test_id}/measurements", "", s.listProfessionalMeasurements)
	s.IAM.Route(mux, "GET "+professionalSuitesRoute, "", s.listProfessionalSuites)
	s.IAM.Route(mux, "POST "+professionalSuitesRoute, "", s.launchProfessionalSuite)
	s.IAM.Route(mux, "GET "+professionalSuitesRoute+"/{suite_id}", "", s.getProfessionalSuite)
	s.IAM.Route(mux, "POST "+professionalSuitesRoute+"/{suite_id}/retry", "", s.retryProfessionalSuite)
	s.IAM.Route(mux, "POST /api/v1/validation/delivery/handover", "", s.recordHandover)
}

func suiteProfilePhase(profile h.LifecycleProfessionalProfile, phase h.LifecycleDeliveryPhase) bool {
	return profile.Workspace == "network" && phase == "network_implementation" ||
		profile.Workspace != "network" && phase == "installed"
}

func professionalSuites(plan *h.LifecycleQualificationPlan, phase h.LifecycleDeliveryPhase) []h.LifecycleProfessionalSuite {
	out := []h.LifecycleProfessionalSuite{}
	if plan == nil {
		return out
	}
	index := make(map[string]int)
	for _, profile := range plan.Profiles {
		if profile.SuiteKey == nil || !suiteProfilePhase(profile, phase) {
			continue
		}
		key := *profile.SuiteKey
		pos, present := index[key]
		if !present {
			label := key
			for _, preset := range qualificationPresets() {
				if preset.Key == key {
					label = preset.Label
					break
				}
			}
			pos = len(out)
			index[key] = pos
			out = append(out, h.LifecycleProfessionalSuite{Key: key, Label: label})
		}
		out[pos].ProfileIds = append(out[pos].ProfileIds, profile.Id)
	}
	return out
}

func (s *Service) listProfessionalSuites(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "read", false)
	if err != nil {
		return err
	}
	ctx := r.Context()
	scope, err := deliveryQueryScope(r)
	if err != nil {
		return err
	}
	phase := h.LifecycleDeliveryPhase(r.URL.Query().Get("phase"))
	if phase == "" {
		b, err := s.chooseDeliveryBaselines(ctx, p, scope)
		if err != nil {
			return err
		}
		phase = deliveryPhase(nil, b)
	} else if !phase.Valid() {
		return iam.Invalid
	}
	plan, err := activeQualificationPlan(ctx, s.IAM.Pool, p)
	if err != nil {
		return err
	}
	out := h.LifecycleProfessionalSuiteWorkspace{Suites: professionalSuites(plan, phase), Runs: []h.LifecycleProfessionalSuiteRun{}}
	if !s.IAM.Allowed(ctx, p.UserID, "autojobs.execution.read", p.TenantID, p.ProjectID, p.DeploymentID) {
		iam.JSON(w, 200, out)
		return nil
	}
	pg, err := parsePage(r, p, []any{phase, scope.Type, scope.Id, "professional-suites"})
	if err != nil {
		return err
	}
	after, err := pg.afterID()
	if err != nil {
		return err
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT sr.document, j.status FROM validation.professional_suite_run sr JOIN kickoff.job j ON j.job_id=sr.job_id
 WHERE sr.tenant_id=$1 AND sr.project_id=$2 AND sr.deployment_id IS NOT DISTINCT FROM $3::uuid
 AND sr.scope_key=$4 AND sr.phase=$5 AND ($6::uuid IS NULL OR sr.suite_id<$6)
 ORDER BY sr.suite_id DESC LIMIT $7`, p.TenantID, p.ProjectID, p.DeploymentID, deliveryScopeKey(scope), phase, after, pg.limit+1)
	if err != nil {
		return err
	}
	out.Runs, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (h.LifecycleProfessionalSuiteRun, error) {
		var run savedSuite
		var queue string
		err := row.Scan(&run, &queue)
		return suiteView(run, queue), err
	})
	if err != nil {
		return err
	}
	if len(out.Runs) > pg.limit {
		out.Runs = out.Runs[:pg.limit]
		out.NextCursor = pg.token(out.Runs[len(out.Runs)-1].Id.String())
	}
	iam.JSON(w, 200, out)
	return nil
}

func suiteView(run savedSuite, queue string) h.LifecycleProfessionalSuiteRun {
	if queue == "failed" || queue == "cancelled" {
		if run.State == "queued" || run.State == "running" {
			run.State = "failed"
			for i, step := range run.Steps {
				if step.State == "queued" || step.State == "running" {
					run.Steps[i].State = "failed"
					run.Steps[i].Message = pointer("professional_suite_execution_stopped")
				}
			}
		}
	}
	return run.LifecycleProfessionalSuiteRun
}

func (s *Service) getProfessionalSuite(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "read", false)
	if err != nil {
		return err
	}
	if !s.IAM.Allowed(r.Context(), p.UserID, "autojobs.execution.read", p.TenantID, p.ProjectID, p.DeploymentID) {
		return iam.Denied
	}
	id, err := iam.ID(r, "suite_id")
	if err != nil {
		return err
	}
	run, queue, err := readProfessionalSuite(r.Context(), s.IAM.Pool, p, id)
	if err != nil {
		return err
	}
	iam.JSON(w, 200, suiteView(run, queue))
	return nil
}

func readProfessionalSuite(ctx context.Context, db queryRower, p *iam.Principal, id uuid.UUID) (savedSuite, string, error) {
	var run savedSuite
	var queue string
	err := db.QueryRow(ctx, `SELECT sr.document,j.status FROM validation.professional_suite_run sr JOIN kickoff.job j ON j.job_id=sr.job_id
 WHERE sr.tenant_id=$1 AND sr.project_id=$2 AND sr.deployment_id IS NOT DISTINCT FROM $3::uuid AND sr.suite_id=$4`,
		p.TenantID, p.ProjectID, p.DeploymentID, id).Scan(&run, &queue)
	return run, queue, scopeError(err)
}

func (s *Service) launchProfessionalSuite(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "run", true)
	if err != nil {
		return err
	}
	key, err := requestKey(r)
	if err != nil {
		return err
	}
	var input h.LifecycleProfessionalSuiteLaunch
	if err := iam.Decode(r, &input); err != nil {
		return err
	}
	scope, err := normalizeDeliveryScope(&input.Scope)
	if err != nil || !input.Phase.Valid() || !qualificationSuiteKey.MatchString(input.SuiteKey) {
		return iam.Invalid
	}
	input.Scope = scope
	hash := jsonHash(input)
	prior, err := lookupSuiteRequest(r.Context(), s.IAM.Pool, p, key, hash)
	if err == nil {
		iam.JSON(w, 202, prior.LifecycleProfessionalSuiteRun)
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	run, err := s.prepareProfessionalSuite(r.Context(), p, input)
	if err != nil {
		return err
	}
	return s.enqueueProfessionalSuite(w, r, p, key, hash, run)
}

func (s *Service) prepareProfessionalSuite(ctx context.Context, p *iam.Principal, input h.LifecycleProfessionalSuiteLaunch) (savedSuite, error) {
	var run savedSuite
	if !s.IAM.Allowed(ctx, p.UserID, "autojobs.execution.launch", p.TenantID, p.ProjectID, p.DeploymentID) {
		return run, iam.Denied
	}
	plan, err := activeQualificationPlan(ctx, s.IAM.Pool, p)
	if err != nil {
		return run, err
	}
	if plan == nil {
		return run, failure(422, "PROFESSIONAL_PROFILE_REQUIRED", "Approve the acceptance plan before running its suite.")
	}
	b, err := s.chooseDeliveryBaselines(ctx, p, input.Scope)
	if err != nil {
		return run, err
	}
	if b.Planning == nil || b.Planning.RevisionId == nil {
		return run, failure(422, "DELIVERY_PLANNING_REQUIRED", "A released planning revision is required.")
	}
	id, err := uuid.NewV7()
	if err != nil {
		return run, err
	}
	suites := professionalSuites(plan, input.Phase)
	at := slices.IndexFunc(suites, func(item h.LifecycleProfessionalSuite) bool { return item.Key == input.SuiteKey })
	if at < 0 {
		return run, iam.Missing
	}
	run = savedSuite{LifecycleProfessionalSuiteRun: h.LifecycleProfessionalSuiteRun{
		Id: id, SuiteKey: input.SuiteKey, Label: suites[at].Label, State: "queued", Phase: input.Phase, Scope: input.Scope,
		CreatedAt: time.Now().UTC(), PlanId: plan.Id, Steps: []h.LifecycleProfessionalSuiteStep{},
	}, PlanningRevision: *b.Planning.RevisionId, ActualRevisions: map[h.LifecycleProfessionalWorkspaceType]uuid.UUID{}}

	workspaces := map[h.LifecycleProfessionalWorkspaceType][]evidence.DeliveryTarget{}
	for _, profile := range plan.Profiles {
		if !slices.Contains(suites[at].ProfileIds, profile.Id) {
			continue
		}
		targets, cached := workspaces[profile.Workspace]
		if !cached {
			actual := professionalActualSource(professionalBaselines(b, input.Scope, profile.Workspace), input.Phase, profile.Workspace)
			if actual == nil || actual.RevisionId == nil {
				return run, failure(422, "PROFESSIONAL_ACTUAL_BOUNDARY_MISSING", "Publish the actual engineering revision for this stage.")
			}
			var actualScope h.LifecycleDeliveryScope
			targets, actualScope, err = s.professionalTargetsFor(ctx, p, b, input.Scope, input.Phase, profile.Workspace)
			if err != nil {
				return run, err
			}
			if profile.Workspace != "network" {
				targets, err = s.installedProfessionalMembers(ctx, p, b, targets)
				if err != nil {
					return run, err
				}
			}
			run.Scope = actualScope
			run.ActualRevisions[profile.Workspace] = *actual.RevisionId
			workspaces[profile.Workspace] = targets
		}
		// 仅按稳定资产类型区分整柜托盘与普通 8 卡主机。项目批准的精确目标组优先。
		eligible := slices.DeleteFunc(slices.Clone(targets), func(t evidence.DeliveryTarget) bool { return !profileApplies(t, profile) })
		members := make(map[uuid.UUID]evidence.DeliveryTarget, len(eligible))
		for _, target := range eligible {
			members[target.ID] = target
		}
		groups := requiredGroups(profile, eligible)
		if profile.TargetGroups == nil || len(*profile.TargetGroups) == 0 {
			if profile.Unit == "multi_rack" || profile.Unit == "multi_node" {
				continue
			}
		}
		for _, group := range groups {
			ids := slices.Clone(group)
			if err := normalizeProfessionalIDs(ids); err != nil {
				return run, err
			}
			selected := make([]evidence.DeliveryTarget, 0, len(ids))
			for _, id := range ids {
				if target, present := members[id]; present {
					selected = append(selected, target)
				}
			}
			if len(selected) != len(ids) || validateProfessionalTargets(profile, selected) != nil {
				continue
			}
			step := h.LifecycleProfessionalSuiteStep{Id: uuid.NewSHA1(run.Id, []byte(profile.Id.String()+"/"+jsonHash(ids))),
				Label: profile.Label, Workspace: profile.Workspace, State: "queued", ProfileId: profile.Id, TargetIds: ids}
			if profile.Workspace == "network" {
				cfg, err := professionalConfigurationOf(profile)
				if err != nil {
					return run, err
				}
				paths := networkSuitePaths(selected, cfg, profile.Kind == "network_failover")
				if len(paths) == 0 {
					step.State = "insufficient_evidence"
					step.Message = pointer("professional_network_targets_missing")
					run.Steps = append(run.Steps, step)
				}
				for _, path := range paths {
					planeStep := step
					planeStep.Id = uuid.NewSHA1(step.Id, path.plane[:])
					planeStep.NetworkPlaneId, planeStep.NetworkPortIds = &path.plane, &path.ports
					if path.backups != nil {
						planeStep.BackupNetworkPortIds = &path.backups
					}
					if path.label != "" {
						planeStep.Label = step.Label + " · " + path.label
					}
					if len(path.ports) != len(step.TargetIds) {
						planeStep.State = "insufficient_evidence"
						planeStep.Message = pointer("PROFESSIONAL_NETWORK_PORT_AMBIGUOUS")
					}
					run.Steps = append(run.Steps, planeStep)
				}
			} else {
				run.Steps = append(run.Steps, step)
			}
		}
	}
	if len(run.Steps) == 0 {
		return run, failure(422, "PROFESSIONAL_SUITE_TARGETS_MISSING", "The approved suite has no complete eligible group in this range.")
	}
	participants := map[uuid.UUID]bool{}
	for _, step := range run.Steps {
		for _, id := range step.TargetIds {
			participants[id] = true
		}
	}
	run.Scope.MemberCount = pointer(len(participants))
	return run, nil
}

func lookupSuiteRequest(ctx context.Context, db queryRower, p *iam.Principal, key, hash string) (savedSuite, error) {
	var run savedSuite
	var prior string
	err := db.QueryRow(ctx, `SELECT document,request_hash FROM validation.professional_suite_run WHERE `+qualificationScopeSQL+
		" AND actor_id=$4 AND request_key=$5", p.TenantID, p.ProjectID, p.DeploymentID, p.UserID, key).Scan(&run, &prior)
	if err == nil && prior != hash {
		return run, iam.Conflict
	}
	return run, err
}

func (s *Service) enqueueProfessionalSuite(w http.ResponseWriter, r *http.Request, p *iam.Principal, key, hash string, run savedSuite) error {
	ctx := r.Context()
	err := s.IAM.Transaction(r, "validation.suite.enqueue", run.Id.String(), func(tx pgx.Tx) error {
		if err := qualificationLock(ctx, tx, p); err != nil {
			return err
		}
		prior, err := lookupSuiteRequest(ctx, tx, p, key, hash)
		if err == nil {
			run = prior
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		current, err := activeQualificationPlan(ctx, tx, p)
		if err != nil {
			return err
		}
		if current == nil || current.Id != run.PlanId {
			return iam.Conflict
		}
		job, err := s.Worker.EnqueueTx(ctx, tx, *p.TenantID, *p.ProjectID, jobs.KindLifecycleSuite, run.Id.String(), marsh(run.Id))
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO validation.professional_suite_run
 (suite_id,tenant_id,project_id,deployment_id,actor_id,job_id,request_key,request_hash,scope_key,phase,state,document)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, run.Id, p.TenantID, p.ProjectID, p.DeploymentID, p.UserID, job, key, hash, deliveryScopeKey(run.Scope), run.Phase, run.State, marsh(run))
		if err == nil {
			iam.Audit(r, nil, map[string]any{"suite_id": run.Id, "targets": len(run.Steps)})
		}
		return err
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 202, run.LifecycleProfessionalSuiteRun)
	return nil
}

func (s *Service) retryProfessionalSuite(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "run", true)
	if err != nil {
		return err
	}
	if !s.IAM.Allowed(r.Context(), p.UserID, "autojobs.execution.launch", p.TenantID, p.ProjectID, p.DeploymentID) {
		return iam.Denied
	}
	key, err := requestKey(r)
	if err != nil {
		return err
	}
	id, err := iam.ID(r, "suite_id")
	if err != nil {
		return err
	}
	ctx := r.Context()
	old, queue, err := readProfessionalSuite(ctx, s.IAM.Pool, p, id)
	if err != nil {
		return err
	}
	current := suiteView(old, queue)
	if current.State != "partial" && current.State != "failed" {
		return iam.Conflict
	}
	next, err := s.prepareProfessionalSuite(ctx, p, h.LifecycleProfessionalSuiteLaunch{Scope: old.Scope, Phase: old.Phase, SuiteKey: old.SuiteKey})
	if err != nil {
		return err
	}
	next.PreviousId = &id
	next.PreviousTests = map[uuid.UUID]uuid.UUID{}
	matched := map[string]h.LifecycleProfessionalSuiteStep{}
	keyOf := func(step h.LifecycleProfessionalSuiteStep) string {
		return jsonHash([]any{step.ProfileId, step.TargetIds, step.NetworkPlaneId, step.NetworkPortIds, step.BackupNetworkPortIds})
	}
	for _, step := range current.Steps {
		matched[keyOf(step)] = step
	}
	next.Steps = slices.DeleteFunc(next.Steps, func(step h.LifecycleProfessionalSuiteStep) bool {
		prior, exists := matched[keyOf(step)]
		if !exists {
			return false
		}
		if prior.State == "passed" && old.PlanningRevision == next.PlanningRevision && old.ActualRevisions[step.Workspace] == next.ActualRevisions[step.Workspace] {
			return true
		}
		if prior.TestId != nil {
			next.PreviousTests[step.Id] = *prior.TestId
		}
		return false
	})
	if len(next.Steps) == 0 {
		return failure(409, "PROFESSIONAL_SUITE_NO_RETRY_TARGETS", "No unresolved approved group remains in the current scope.")
	}

	return s.enqueueProfessionalSuite(w, r, p, key, jsonHash([]any{"retry", id}), next)
}

func (s *Service) RunProfessionalSuite(ctx context.Context, job jobs.Job, checkpoint func(json.RawMessage) error) error {
	if len(job.Payload) > 0 && job.Payload[0] == '{' {
		return s.runProfessionalResultJob(ctx, job, checkpoint)
	}
	var id uuid.UUID
	if err := json.Unmarshal(job.Payload, &id); err != nil {
		return err
	}
	var run savedSuite
	var actor uuid.UUID
	var deployment *uuid.UUID
	err := s.IAM.Pool.QueryRow(ctx, `SELECT document,actor_id,deployment_id FROM validation.professional_suite_run
 WHERE suite_id=$1 AND job_id=$2 AND tenant_id=$3 AND project_id=$4 AND state IN ('queued','running')`,
		id, job.ID, job.TenantID, job.ProjectID).Scan(&run, &actor, &deployment)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	p := iam.Principal{UserID: actor, TenantID: &job.TenantID, ProjectID: &job.ProjectID, DeploymentID: deployment}
	if err = s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, job.ProjectID, deployment, "validation.run", false); err != nil {
		return err
	}
	run.State = "running"
	persist := func() error {
		tag, err := s.IAM.Pool.Exec(ctx, `UPDATE validation.professional_suite_run sr SET state=$3,document=$4 FROM kickoff.job j
 WHERE sr.suite_id=$1 AND j.job_id=sr.job_id AND j.lease_token=$2 AND j.lease_until>now() AND NOT j.cancel_requested`, id, job.Token, run.State, marsh(run))
		if err == nil && tag.RowsAffected() != 1 {
			return jobs.ErrLeaseLost
		}
		return err
	}
	var activeProfile uuid.UUID
	active := 0
	for _, step := range run.Steps {
		if step.TestId != nil && (step.State == "queued" || step.State == "running") {
			active++
		}
	}
	for i, step := range run.Steps {
		if step.State != "queued" && step.State != "running" {
			continue
		}
		if activeProfile == uuid.Nil {
			activeProfile = step.ProfileId
		}
		if step.ProfileId != activeProfile {
			continue
		}
		var test h.LifecycleProfessionalTest
		if step.TestId == nil {
			if active >= 8 {
				continue
			}
			active++
			var previous *uuid.UUID
			if value, exists := run.PreviousTests[step.Id]; exists {
				previous = &value
			}
			test, err = s.startProfessionalTest(ctx, &p, h.LifecycleProfessionalLaunch{ProfileId: step.ProfileId, Scope: run.Scope, Phase: &run.Phase,
				TargetIds: step.TargetIds, PlanningRevisionId: run.PlanningRevision, ActualRevisionId: run.ActualRevisions[step.Workspace], PreviousId: previous, NetworkPlaneId: step.NetworkPlaneId, NetworkPortIds: step.NetworkPortIds, BackupNetworkPortIds: step.BackupNetworkPortIds}, step.Id.String())
		} else {
			var done bool
			test, done, err = readProfessionalTest(ctx, s.IAM.Pool, &p, *step.TestId)
			if err == nil && !done {
				err = s.observeProfessionalTest(ctx, &p, &test)
			}
		}
		if err != nil {
			var problem *iam.Failure
			if !errors.As(err, &problem) || problem.Status >= 500 {
				return err
			}
			run.Steps[i].State = "failed"
			run.Steps[i].Message = &problem.Code
		} else {
			run.Steps[i].TestId = &test.Id
			run.Steps[i].State = h.LifecycleProfessionalSuiteStepState(test.State)
			run.Steps[i].Message = test.Message
		}
	}
	passed, pending := 0, 0
	for _, step := range run.Steps {
		switch step.State {
		case "passed":
			passed++
		case "queued", "running":
			pending++
		}
	}
	if pending > 0 {
		if err = persist(); err != nil {
			return err
		}
		if err = checkpoint(marsh(map[string]int{"remaining": pending, "passed": passed})); err != nil {
			return err
		}
		return jobs.ErrYield
	}
	run.State = "partial"
	if passed == len(run.Steps) {
		run.State = "completed"
	} else if passed == 0 {
		run.State = "failed"
	}
	return persist()
}

type networkSuitePath struct {
	plane   uuid.UUID
	label   string
	ports   map[string]uuid.UUID
	backups map[string]uuid.UUID
}

// 每个正式平面的结果单独持有其稳定端口，同一平面的多条候选保留为待选。
func networkSuitePaths(targets []evidence.DeliveryTarget, cfg professionalConfiguration, failover bool) []networkSuitePath {
	type planeMembers struct {
		label   string
		members map[uuid.UUID]bool
	}
	registered := map[uuid.UUID]planeMembers{}
	for _, target := range targets {
		for _, path := range target.NetworkPaths {
			if cfg.Transport != "" && cfg.Transport != "rdma" && cfg.Transport != path.Transport {
				continue
			}
			m, exists := registered[path.PlaneID]
			if !exists {
				m = planeMembers{label: path.PlaneName, members: map[uuid.UUID]bool{}}
			}
			m.members[target.ID] = true
			registered[path.PlaneID] = m
		}
	}
	out := make([]networkSuitePath, 0, len(registered))
	for plane, m := range registered {
		if len(m.members) != len(targets) {
			continue
		}
		item := networkSuitePath{plane: plane, label: m.label}
		var pinned, backups map[string]evidence.DeliveryNetworkPath
		var err error
		if failover {
			pinned, backups, err = selectNetworkFailoverPaths(targets, cfg, &plane, nil, nil)
		} else {
			pinned, err = selectNetworkTestPaths(targets, cfg, &plane, nil)
		}
		if err == nil && backups != nil {
			item.backups = map[string]uuid.UUID{}
			for target, path := range backups {
				item.backups[target] = path.LocalPortID
			}
		}
		if err == nil {
			item.ports = map[string]uuid.UUID{}
			for target, path := range pinned {
				item.ports[target] = path.LocalPortID
			}
		}
		out = append(out, item)
	}
	slices.SortFunc(out, func(a, b networkSuitePath) int { return slices.Compare(a.plane[:], b.plane[:]) })
	return out
}

func catalogModelKeyword(target evidence.DeliveryTarget, keys ...string) bool {
	words := strings.FieldsFunc(strings.ToUpper(target.ModelLabel+" "+target.ModelFamily), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	for _, key := range keys {
		if slices.Contains(words, key) {
			return true
		}
	}
	return false
}
