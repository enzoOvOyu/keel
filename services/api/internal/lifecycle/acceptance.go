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

func (s *Service) sources(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "read", false)
	if err != nil {
		return err
	}
	kind := h.LifecycleSourceKind(r.URL.Query().Get("kind"))
	if kind != "" && !kind.Valid() {
		return iam.Invalid
	}
	pg, err := parsePage(r, p, kind)
	if err != nil {
		return err
	}
	var all []evidence.Source
	directories := []struct {
		kinds []h.LifecycleSourceKind
		read  func(context.Context, iam.Principal) ([]evidence.Source, error)
	}{
		{[]h.LifecycleSourceKind{"cmdb_revision"}, s.CMDB.ListLifecycleSources},
		{[]h.LifecycleSourceKind{"kickoff_release"}, s.Kickoff.ListLifecycleSources},
		{[]h.LifecycleSourceKind{"fabric_changeset", "fabric_delivery"}, s.Fabric.ListLifecycleSources},
		{[]h.LifecycleSourceKind{"provision_baseline", "provision_operation", "provision_delivery"}, s.Provision.ListLifecycleSources},
	}
	for _, directory := range directories {
		if kind != "" && !slices.Contains(directory.kinds, kind) {
			continue
		}
		values, err := directory.read(r.Context(), *p)
		if errors.Is(err, iam.Denied) {
			continue
		}
		if err != nil {
			return err
		}
		for _, value := range values {
			if kind == "" || string(kind) == value.Kind {
				all = append(all, value)
			}
		}
	}
	key := func(s evidence.Source) string { return s.Kind + ":" + s.ID.String() }
	slices.SortFunc(all, func(a, b evidence.Source) int {
		if order := b.CapturedAt.Compare(a.CapturedAt); order != 0 {
			return order
		}
		return strings.Compare(key(a), key(b))
	})
	if pg.cursor != "" {
		index := slices.IndexFunc(all, func(source evidence.Source) bool { return key(source) == pg.cursor })
		if index < 0 {
			return failure(409, "SOURCE_CURSOR_EXPIRED", "Refresh the baseline directory.")
		}
		all = all[index+1:]
	}
	out := h.LifecycleSourcePage{Items: []h.LifecycleSource{}, HasMore: len(all) > pg.limit}
	if out.HasMore {
		all = all[:pg.limit]
		out.NextCursor = pg.token(key(all[len(all)-1]))
	}
	for _, source := range all {
		out.Items = append(out.Items, *sourceOf(source))
	}
	iam.JSON(w, 200, out)
	return nil
}

const acceptanceTables = " FROM validation.acceptance_record a JOIN validation.comparison_run r ON r.run_id=a.run_id"

func scanAcceptance(row pgx.Row) (h.LifecycleAcceptance, error) {
	var out h.LifecycleAcceptance
	err := row.Scan(&out)
	return out, scopeError(err)
}

func (s *Service) listAcceptances(w http.ResponseWriter, r *http.Request) error {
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
	// The list carries frozen summaries. A report opens its full signed exception ledger on demand.
	rows, err := s.IAM.Pool.Query(r.Context(), "SELECT a.document||'{\"findings\":[]}'::jsonb"+acceptanceTables+" WHERE "+scopeSQL+
		" AND ($4::uuid IS NULL OR a.acceptance_id<$4) ORDER BY a.acceptance_id DESC LIMIT $5", p.TenantID, p.ProjectID, p.DeploymentID, after, pg.limit+1)
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (h.LifecycleAcceptance, error) { return scanAcceptance(row) })
	if err != nil {
		return err
	}
	out := h.LifecycleAcceptancePage{Items: items, HasMore: len(items) > pg.limit}
	if out.HasMore {
		out.Items = items[:pg.limit]
		out.NextCursor = pg.token(out.Items[pg.limit-1].Id.String())
	}
	allowed := out.Items[:0]
	for _, item := range out.Items {
		if err := s.visibleQualificationReport(r.Context(), p, item); err != nil {
			if errors.Is(err, iam.Denied) || errors.Is(err, iam.Missing) {
				continue
			}
			return err
		}
		allowed = append(allowed, item)
	}
	out.Items = allowed
	iam.JSON(w, 200, out)
	return nil
}

func (s *Service) getAcceptance(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "read", false)
	if err != nil {
		return err
	}
	id, err := iam.ID(r, "acceptance_id")
	if err != nil {
		return err
	}
	record, err := scanAcceptance(s.IAM.Pool.QueryRow(r.Context(), "SELECT a.document"+acceptanceTables+" WHERE "+scopeSQL+" AND a.acceptance_id=$4",
		p.TenantID, p.ProjectID, p.DeploymentID, id))
	if err != nil {
		return err
	}
	if err = s.visibleQualificationReport(r.Context(), p, record); err != nil {
		return err
	}
	iam.JSON(w, 200, record)
	return nil
}

func (s *Service) sign(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "signoff", true)
	if err != nil {
		return err
	}
	key, err := requestKey(r)
	if err != nil {
		return err
	}
	var input h.LifecycleAcceptanceCreate
	if err = iam.Decode(r, &input); err != nil {
		return err
	}
	input.Rationale = strings.TrimSpace(input.Rationale)
	if input.RunId == uuid.Nil || input.Rationale == "" || len(input.Rationale) > 3000 {
		return iam.Invalid
	}
	var out h.LifecycleAcceptance
	ctx := r.Context()
	hash := jsonHash(input)
	err = s.IAM.Transaction(r, "validation.acceptance.sign", input.RunId.String(), func(tx pgx.Tx) error {
		if err := s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, "validation.signoff", true); err != nil {
			return err
		}
		var id uuid.UUID
		err := tx.QueryRow(ctx, "SELECT r.run_id FROM validation.comparison_run r WHERE "+scopeSQL+" AND r.run_id=$4 FOR UPDATE",
			p.TenantID, p.ProjectID, p.DeploymentID, input.RunId).Scan(&id)
		if err != nil {
			return scopeError(err)
		}
		var priorHash string
		err = tx.QueryRow(ctx, "SELECT document,request_hash FROM validation.acceptance_record WHERE run_id=$1 AND actor_id=$2 AND request_key=$3",
			id, p.UserID, key).Scan(&out, &priorHash)
		if err == nil {
			if priorHash != hash {
				return iam.Conflict
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		run, err := readRun(ctx, tx, p, id)
		if err != nil {
			return err
		}
		if run.DeliveryBaselines != nil {
			plan, err := activeQualificationPlan(ctx, tx, p)
			if err != nil {
				return err
			}
			if plan != nil || run.DeliveryWorkspace != nil {
				return failure(409, "QUALIFICATION_REVIEW_REQUIRED", "Sign from the project's approved qualification workspace.")
			}
			if err := s.visibleDeliveryRun(ctx, p, run); err != nil {
				return err
			}
			current, err := s.chooseDeliveryBaselines(ctx, p, *run.DeliveryScope)
			if err != nil {
				return err
			}
			if reason := deliverySigningReason(run, &current); reason != "" {
				return failure(409, "DELIVERY_SIGNOFF_NOT_READY", reason)
			}
			targets, _, err := s.deliveryTargets(ctx, p, current, *run.DeliveryScope)
			if err != nil {
				return err
			}
			if reason, err := s.deliveryDecisionFreshness(ctx, p, run, current, targets); err != nil {
				return err
			} else if reason != "" {
				return failure(409, "DELIVERY_SIGNOFF_NOT_READY", reason)
			}
		} else if run.State != "complete" || run.EvidenceHash == nil || run.Coverage.Compared == 0 || run.Coverage.Compared != run.Coverage.Eligible {
			return failure(409, "LIFECYCLE_ACCEPTANCE_COVERAGE_INCOMPLETE", "The run needs evaluable evidence for all eligible comparisons before sign-off.")
		}
		now := time.Now().UTC()
		findings, err := signedFindings(ctx, tx, id)
		if err != nil {
			return err
		}
		conclusion := h.LifecycleAcceptanceConclusion("accepted")
		for _, item := range findings {
			if item.Disposition == "accepted_risk" {
				history := *item.History
				if len(history) > 0 && history[len(history)-1].ExpiresAt != nil && history[len(history)-1].ExpiresAt.After(now) {
					conclusion = "accepted_with_risk"
					continue
				}
				return failure(409, "LIFECYCLE_RISK_REVIEW_REQUIRED", "An accepted risk needs renewed evaluation before sign-off.")
			}
			if item.Blocking && item.Disposition != "false_positive" && item.Disposition != "resolved" {
				return failure(409, "LIFECYCLE_ACCEPTANCE_BLOCKED", "Resolve or dispose all blocking findings before signing this run.")
			}
			if item.Disposition != "false_positive" && item.Disposition != "resolved" &&
				(run.DeliveryBaselines == nil || !slices.Contains([]h.LifecycleOutcome{"source_unavailable", "source_stale", "evidence_insufficient", "identity_unresolved", "rule_not_found"}, item.Outcome)) {
				conclusion = "accepted_with_risk"
			}
		}
		acceptanceID, err := uuid.NewV7()
		if err != nil {
			return err
		}
		out = h.LifecycleAcceptance{Id: acceptanceID, Run: run, ProjectId: *p.ProjectID, DeploymentId: p.DeploymentID,
			SignedAt: now, SignedBy: p.UserID, Conclusion: conclusion, Rationale: input.Rationale, Findings: findings}
		out.EvidenceHash = jsonHash(out)
		_, err = tx.Exec(ctx, "INSERT INTO validation.acceptance_record(acceptance_id,run_id,actor_id,request_key,request_hash,document) VALUES($1,$2,$3,$4,$5,$6)",
			out.Id, id, p.UserID, key, hash, marsh(out))
		iam.Audit(r, nil, map[string]any{"acceptance_id": out.Id, "run_id": id, "conclusion": out.Conclusion, "evidence_hash": out.EvidenceHash})
		return err
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 201, out)
	return nil
}

func signedFindings(ctx context.Context, db queryReader, run uuid.UUID) ([]h.LifecycleFinding, error) {
	rows, err := db.Query(ctx, "SELECT "+findingColumns+`,
 coalesce((SELECT jsonb_agg(d.document ORDER BY d.revision) FROM validation.finding_disposition d WHERE d.finding_id=f.finding_id),'[]'::jsonb)
 FROM validation.comparison_finding f WHERE run_id=$1 AND outcome NOT IN ('matched','not_applicable')
 ORDER BY f.priority DESC,f.finding_id`, run)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (h.LifecycleFinding, error) {
		var item h.LifecycleFinding
		var state h.LifecycleDispositionState
		var version int
		var ref *h.LifecycleReference
		var history []h.LifecycleDisposition
		err := row.Scan(&item, &state, &version, &ref, &history)
		item.Disposition, item.Revision, item.Reference, item.History = state, version, ref, &history
		return item, err
	})
}

func (s *Service) summary(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "read", false)
	if err != nil {
		return err
	}
	ctx := r.Context()
	args := []any{p.TenantID, p.ProjectID, p.DeploymentID}
	out := h.LifecycleSummary{Priorities: []h.LifecycleFinding{}}
	run, err := scanRun(s.IAM.Pool.QueryRow(ctx, "SELECT "+runColumns+runTables+" WHERE "+scopeSQL+" ORDER BY r.run_id DESC LIMIT 1", args...))
	if errors.Is(err, iam.Missing) {
		iam.JSON(w, 200, out)
		return nil
	}
	if err != nil {
		return err
	}
	if err := s.visibleDeliveryRun(ctx, p, run); err != nil {
		if errors.Is(err, iam.Missing) || errors.Is(err, iam.Denied) {
			iam.JSON(w, 200, out)
			return nil
		}
		return err
	}
	out.LatestRun = &run
	record, err := scanAcceptance(s.IAM.Pool.QueryRow(ctx, "SELECT a.document||'{\"findings\":[]}'::jsonb"+acceptanceTables+" WHERE "+scopeSQL+" ORDER BY a.acceptance_id DESC LIMIT 1", args...))
	if err == nil {
		visible := s.visibleQualificationReport(ctx, p, record)
		if visible == nil {
			out.LatestAcceptance = &record
		} else if !errors.Is(visible, iam.Missing) && !errors.Is(visible, iam.Denied) {
			return visible
		}
	} else if !errors.Is(err, iam.Missing) {
		return err
	}
	if err = s.IAM.Pool.QueryRow(ctx, `SELECT
 count(*) FILTER(WHERE blocking AND disposition NOT IN ('false_positive','resolved') AND NOT risk.active),
 count(*) FILTER(WHERE disposition IN ('remediation_required','remediation_linked','fixed_pending_recheck')),
 count(*) FILTER(WHERE risk.active)
 FROM validation.comparison_finding f
 LEFT JOIN validation.finding_disposition d ON f.disposition='accepted_risk' AND d.finding_id=f.finding_id AND d.revision=f.revision
 CROSS JOIN LATERAL (SELECT coalesce((d.document->>'expires_at')::timestamptz>now(),false) AS active) risk
 WHERE f.run_id=$1`, run.Id).Scan(&out.OpenBlocking, &out.OpenRemediation, &out.AcceptedRisks); err != nil {
		return err
	}
	rows, err := s.IAM.Pool.Query(ctx, "SELECT "+findingColumns+` FROM validation.comparison_finding f
 LEFT JOIN validation.finding_disposition d ON f.disposition='accepted_risk' AND d.finding_id=f.finding_id AND d.revision=f.revision
 WHERE f.run_id=$1 AND f.outcome NOT IN ('matched','not_applicable')
 AND f.disposition NOT IN ('resolved','false_positive') AND NOT coalesce((d.document->>'expires_at')::timestamptz>now(),false)
 ORDER BY f.priority DESC,f.finding_id DESC LIMIT 8`, run.Id)
	if err != nil {
		return err
	}
	out.Priorities, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (h.LifecycleFinding, error) { return scanFinding(row) })
	if err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}
