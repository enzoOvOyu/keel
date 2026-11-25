package lifecycle

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/lifecycle/evidence"
	h "keel/services/api/internal/platform/httpapi"
)

const scopeSQL = "r.tenant_id=$1 AND r.project_id=$2 AND r.deployment_id IS NOT DISTINCT FROM $3::uuid"
const runColumns = `r.document-'delivery_rows',CASE WHEN r.state IN ('queued','running') AND j.status IN ('failed','cancelled') THEN j.status ELSE r.state END,
 r.started_at,r.completed_at,coalesce(r.message,CASE WHEN r.state IN ('queued','running') AND j.status='failed' THEN 'Comparison worker exhausted its retries.' END)`
const runTables = ` FROM validation.comparison_run r LEFT JOIN kickoff.job j ON j.job_id=r.job_id`

func scanRun(row pgx.Row) (h.LifecycleRun, error) {
	var out h.LifecycleRun
	var state h.LifecycleRunState
	var started, completed *time.Time
	var message *string
	if err := row.Scan(&out, &state, &started, &completed, &message); err != nil {
		return out, scopeError(err)
	}
	out.State, out.StartedAt, out.CompletedAt, out.Message = state, started, completed, message
	return out, nil
}

type queryRower interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func readRun(ctx context.Context, db queryRower, p *iam.Principal, id uuid.UUID) (h.LifecycleRun, error) {
	return scanRun(db.QueryRow(ctx, "SELECT "+runColumns+runTables+" WHERE "+scopeSQL+" AND r.run_id=$4", p.TenantID, p.ProjectID, p.DeploymentID, id))
}

func (s *Service) getRun(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "read", false)
	if err != nil {
		return err
	}
	id, err := iam.ID(r, "run_id")
	if err != nil {
		return err
	}
	run, err := readRun(r.Context(), s.IAM.Pool, p, id)
	if err != nil {
		return err
	}
	if err := s.visibleDeliveryRun(r.Context(), p, run); err != nil {
		return err
	}
	iam.JSON(w, 200, run)
	return nil
}

func (s *Service) create(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "run", true)
	if err != nil {
		return err
	}
	input, pdef, err := decodeInput(r)
	if err != nil {
		return err
	}
	key, err := requestKey(r)
	if err != nil {
		return err
	}
	ctx, stop := context.WithTimeout(r.Context(), 20*time.Second)
	defer stop()
	var previous *uuid.UUID
	if raw := r.PathValue("run_id"); raw != "" {
		id, err := iam.ID(r, "run_id")
		if err != nil {
			return err
		}
		run, err := readRun(ctx, s.IAM.Pool, p, id)
		if err != nil {
			return err
		}
		if run.State != "complete" && run.State != "partial" && run.State != "failed" {
			return failure(409, "LIFECYCLE_RUN_ACTIVE", "Wait for the previous run to finish.")
		}
		if input.ComparisonType != run.Request.ComparisonType || !slices.Equal(input.Domains, run.Request.Domains) ||
			jsonHash(input.Scope) != jsonHash(run.Request.Scope) {
			return failure(422, "LIFECYCLE_RECHECK_SCOPE_MISMATCH", "A recheck uses the same comparison type, subjects and domains.")
		}
		previous = &id
	}
	hash := jsonHash([]any{input, previous})
	var priorID uuid.UUID
	var priorHash string
	err = s.IAM.Pool.QueryRow(ctx, "SELECT r.run_id,r.request_hash FROM validation.comparison_run r WHERE "+scopeSQL+" AND r.actor_id=$4 AND r.request_key=$5",
		p.TenantID, p.ProjectID, p.DeploymentID, p.UserID, key).Scan(&priorID, &priorHash)
	if err == nil {
		if priorHash != hash {
			return iam.Conflict
		}
		run, err := readRun(ctx, s.IAM.Pool, p, priorID)
		if err != nil {
			return err
		}
		iam.JSON(w, 202, run)
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}

	// 已发布快照本身可复现。对可追加的回读和执行记录，在接单时冻结最小对照投影。
	frozen := frozenInputs{}
	for _, side := range []string{"left", "right"} {
		req := requestFor(input, side)
		if !slices.Contains([]string{"fabric_changeset", "provision_operation", "provision_baseline"}, req.Baseline.Kind) {
			continue
		}
		snapshot, err := s.loadEvidence(ctx, *p, req)
		if err != nil {
			return scopeError(err)
		}
		if side == "left" {
			frozen.Left = &snapshot
		} else {
			frozen.Right = &snapshot
		}
	}

	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	run := h.LifecycleRun{Id: id, ProjectId: *p.ProjectID, DeploymentId: p.DeploymentID, State: "queued", RequestedBy: p.UserID,
		CreatedAt: time.Now().UTC(), ProfileRevisionId: pdef.RevisionId, RuleSetRevision: pdef.RuleSetRevision,
		EngineVersion: engineVersion, Request: input, PreviousRunId: previous, Domains: []h.LifecycleDomainSummary{}}
	err = s.IAM.Transaction(r.WithContext(ctx), "validation.comparison.create", id.String(), func(tx pgx.Tx) error {
		if err := s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, "validation.run", true); err != nil {
			return err
		}
		var saved uuid.UUID
		err := tx.QueryRow(ctx, `INSERT INTO validation.comparison_run(run_id,tenant_id,project_id,deployment_id,actor_id,previous_run_id,
 request_key,request_hash,scope_hash,state,document,frozen_inputs) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,'queued',$10,$11)
 ON CONFLICT(tenant_id,project_id,deployment_id,actor_id,request_key) DO NOTHING RETURNING run_id`,
			id, p.TenantID, p.ProjectID, p.DeploymentID, p.UserID, previous, key, hash, jsonHash(input.Scope), marsh(run), marsh(frozen)).Scan(&saved)
		if errors.Is(err, pgx.ErrNoRows) {
			var existingHash string
			if err = tx.QueryRow(ctx, "SELECT r.run_id,r.request_hash FROM validation.comparison_run r WHERE "+scopeSQL+" AND r.actor_id=$4 AND r.request_key=$5",
				p.TenantID, p.ProjectID, p.DeploymentID, p.UserID, key).Scan(&saved, &existingHash); err != nil {
				return err
			}
			if existingHash != hash {
				return iam.Conflict
			}
			run, err = readRun(ctx, tx, p, saved)
			return err
		}
		if err != nil {
			return err
		}
		job, err := s.Worker.EnqueueTx(ctx, tx, *p.TenantID, *p.ProjectID, jobs.KindLifecycleComparison, id.String(), marsh(id))
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE validation.comparison_run SET job_id=$2 WHERE run_id=$1", id, job)
		iam.Audit(r, nil, map[string]any{"run_id": id, "rule_set_revision": ruleSetRevision})
		return err
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 202, run)
	return nil
}

func (s *Service) RunComparison(ctx context.Context, job jobs.Job, checkpoint func(json.RawMessage) error) error {
	var id uuid.UUID
	if err := json.Unmarshal(job.Payload, &id); err != nil {
		return err
	}
	var run h.LifecycleRun
	var frozen frozenInputs
	err := s.IAM.Pool.QueryRow(ctx, `UPDATE validation.comparison_run SET state='running',started_at=coalesce(started_at,now())
 WHERE run_id=$1 AND job_id=$2 AND tenant_id=$3 AND project_id=$4 AND state IN ('queued','running')
 RETURNING document,frozen_inputs,started_at`, id, job.ID, job.TenantID, job.ProjectID).Scan(&run, &frozen, &run.StartedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	p := iam.Principal{UserID: run.RequestedBy, ProjectID: &job.ProjectID, TenantID: &job.TenantID, DeploymentID: run.DeploymentId}
	readErr := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, *p.ProjectID, p.DeploymentID, "validation.run", false)
	var left, right evidence.Snapshot
	var delivery deliveryInputs
	version := ruleSetRevision
	if run.DeliveryBaselines != nil {
		version = deliveryRuleRevision
	}
	if readErr == nil && run.RuleSetRevision != version {
		readErr = failure(409, "LIFECYCLE_RULES_CHANGED", "The queued rule version is unavailable. Create a new comparison.")
	}
	if readErr == nil {
		if run.DeliveryBaselines != nil {
			delivery, readErr = s.loadDeliveryInputs(ctx, p, run)
		} else {
			left, right, readErr = s.loadPair(ctx, p, run.Request, frozen)
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err = checkpoint(marsh(map[string]string{"phase": "persisting_results"})); err != nil {
		return err
	}
	result := comparison{}
	run.State = "failed"
	run.CompletedAt = timeRef(time.Now())
	if readErr != nil {
		message := "The selected evidence could not be read."
		var detail *iam.Failure
		if errors.As(readErr, &detail) {
			message = detail.Message
		}
		run.Message = &message
	} else {
		if run.DeliveryBaselines != nil {
			result = compareDelivery(&run, delivery, run.CompletedAt.UTC())
			run.LeftSource = run.DeliveryBaselines.Planning
			run.RightSource = run.DeliveryBaselines.Fabric
			if run.DeliveryPhase != nil && *run.DeliveryPhase == "installed" && run.DeliveryBaselines.Provision != nil {
				run.RightSource = run.DeliveryBaselines.Provision
			}
			if run.DeliveryPhase != nil && *run.DeliveryPhase == "planning" {
				run.RightSource = nil
			}
		} else {
			result = compare(run.Id, run.CompletedAt.UTC(), run.Request, left, right)
			run.LeftSource, run.RightSource = sourceOf(left.Source), sourceOf(right.Source)
		}
		run.State = "complete"
		if result.Coverage.Compared < result.Coverage.Eligible {
			run.State = "partial"
			run.Message = pointer("Some rules could not be evaluated. Review the recorded source coverage.")
		}
		run.Coverage, run.Domains = result.Coverage, result.Domains
		run.EvidenceHash = pointer(jsonHash([]any{run.RuleSetRevision, run.Request, run.LeftSource, run.RightSource, run.DeliveryBaselines, run.DeliveryScope,
			run.DeliveryPhase, run.DeliveryWorkspace, run.DeliveryMembersHash, run.DeliveryTestEvidenceIds, run.QualificationPlanId, run.FacilityObservationIds, result.Rows}))
	}
	return pgx.BeginFunc(ctx, s.IAM.Pool, func(tx pgx.Tx) error {
		var claim uuid.UUID
		err := tx.QueryRow(ctx, `SELECT job_id FROM kickoff.job WHERE job_id=$1 AND lease_token=$2 AND status='running' AND lease_until>now() AND NOT cancel_requested FOR UPDATE`, job.ID, job.Token).Scan(&claim)
		if errors.Is(err, pgx.ErrNoRows) {
			return jobs.ErrLeaseLost
		}
		if err != nil {
			return err
		}
		if len(result.Rows) > 0 {
			rows := make([][]any, 0, len(result.Rows))
			for _, item := range result.Rows {
				f := item.Finding
				rows = append(rows, []any{f.Id, f.RunId, item.Key, f.Subject.AssetId, f.Subject.Label, f.Domain, f.Outcome,
					f.Severity, priority(f), f.Blocking, evidenceSystems(f), marsh(f)})
			}
			_, err = tx.CopyFrom(ctx, pgx.Identifier{"validation", "comparison_finding"}, []string{
				"finding_id", "run_id", "subject_key", "asset_id", "label", "domain", "outcome",
				"severity", "priority", "blocking", "evidence_systems", "document",
			}, pgx.CopyFromRows(rows))
			if err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `UPDATE validation.comparison_run SET state=$2,completed_at=$3,document=$4,message=$5 WHERE run_id=$1 AND job_id=$6`,
			id, run.State, run.CompletedAt, marsh(run), run.Message, job.ID)
		return err
	})
}

func priority(f h.LifecycleFinding) int16 {
	severity := map[h.LifecycleSeverity]int16{"critical": 5, "high": 4, "medium": 3, "low": 2, "info": 1}
	if f.Outcome == "matched" {
		return 0
	}
	value := severity[f.Severity]
	if f.Blocking {
		value += 10
	}
	return value
}

func evidenceSystems(f h.LifecycleFinding) []string {
	set := []string{}
	for _, side := range []h.LifecycleSide{f.Left, f.Right} {
		for _, source := range side.Evidence {
			if !slices.Contains(set, source.System) {
				set = append(set, source.System)
			}
		}
	}
	return set
}

type page struct {
	limit  int
	cursor string
	scope  string
}

func parsePage(r *http.Request, p *iam.Principal, filters any) (page, error) {
	return parsePageWithLimits(r, p, filters, 50, 200)
}

func parsePageWithLimits(r *http.Request, p *iam.Principal, filters any, defaultLimit, maxLimit int) (page, error) {
	out := page{limit: defaultLimit}
	q := r.URL.Query()
	if raw := q.Get("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > maxLimit {
			return out, iam.Invalid
		}
		out.limit = limit
	}
	out.scope = jsonHash([]any{p.UserID, p.TenantID, p.ProjectID, p.DeploymentID, r.URL.Path, filters})
	if raw := q.Get("cursor"); raw != "" {
		bytes, err := base64.RawURLEncoding.DecodeString(raw)
		scope, cursor, valid := strings.Cut(string(bytes), "|")
		if err != nil || !valid || scope != out.scope {
			return out, failure(409, "CURSOR_SCOPE_MISMATCH", "Use the same filters and project to continue.")
		}
		out.cursor = cursor
	}
	return out, nil
}

func (p page) token(value string) *string {
	return pointer(base64.RawURLEncoding.EncodeToString([]byte(p.scope + "|" + value)))
}

func (p page) afterID() (*uuid.UUID, error) {
	if p.cursor == "" {
		return nil, nil
	}
	id, err := uuid.Parse(p.cursor)
	if err != nil {
		return nil, iam.Invalid
	}
	return &id, nil
}

func (s *Service) listRuns(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "read", false)
	if err != nil {
		return err
	}
	pg, err := parsePage(r, p, nil)
	if err != nil {
		return err
	}
	after, err := pg.afterID()
	if err != nil {
		return err
	}
	rows, err := s.IAM.Pool.Query(r.Context(), "SELECT "+runColumns+runTables+" WHERE "+scopeSQL+
		" AND ($4::uuid IS NULL OR r.run_id<$4) ORDER BY r.run_id DESC LIMIT $5", p.TenantID, p.ProjectID, p.DeploymentID, after, pg.limit+1)
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (h.LifecycleRun, error) { return scanRun(row) })
	if err != nil {
		return err
	}
	out := h.LifecycleRunPage{Items: items, HasMore: len(items) > pg.limit}
	if out.HasMore {
		out.Items = out.Items[:pg.limit]
		out.NextCursor = pg.token(out.Items[pg.limit-1].Id.String())
	}
	out.Items, err = filterVisibleDelivery(r.Context(), s, p, out.Items, func(run h.LifecycleRun) h.LifecycleRun { return run })
	if err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}

func (s *Service) cancelRun(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "run", true)
	if err != nil {
		return err
	}
	id, err := iam.ID(r, "run_id")
	if err != nil {
		return err
	}
	ctx := r.Context()
	var run h.LifecycleRun
	err = s.IAM.Transaction(r, "validation.comparison.cancel", id.String(), func(tx pgx.Tx) error {
		if err := s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, "validation.run", true); err != nil {
			return err
		}
		var job uuid.UUID
		var jobState string
		// 与比较结果提交保持同一加锁顺序，先获取队列任务的租约行。
		err := tx.QueryRow(ctx, `SELECT j.job_id,j.status FROM validation.comparison_run r
 JOIN kickoff.job j ON j.job_id=r.job_id WHERE `+scopeSQL+` AND r.run_id=$4 FOR UPDATE OF j`,
			p.TenantID, p.ProjectID, p.DeploymentID, id).Scan(&job, &jobState)
		if err != nil {
			return scopeError(err)
		}
		run, err = readRun(ctx, tx, p, id)
		if err != nil {
			return err
		}
		if run.State == "cancelled" {
			return nil
		}
		if run.State != "queued" && run.State != "running" {
			return failure(409, "LIFECYCLE_RUN_FINISHED", "This comparison has already finished.")
		}
		if err = s.Worker.CancelTx(ctx, tx, job, *p.TenantID, *p.ProjectID); err != nil {
			return err
		}
		if jobState == "queued" {
			run.State = "cancelled"
		}
		iam.Audit(r, nil, map[string]any{"run_id": id, "job_id": job})
		return nil
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 202, run)
	return nil
}
