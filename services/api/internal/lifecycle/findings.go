package lifecycle

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	h "keel/services/api/internal/platform/httpapi"
)

const findingTables = " FROM validation.comparison_finding f JOIN validation.comparison_run r ON r.run_id=f.run_id"
const openFindingSQL = `f.disposition NOT IN ('resolved','false_positive') AND (f.disposition<>'accepted_risk' OR NOT coalesce((
 SELECT (d.document->>'expires_at')::timestamptz>now() FROM validation.finding_disposition d
 WHERE d.finding_id=f.finding_id AND d.revision=f.revision),false))`
const findingColumns = `f.document,f.disposition,f.revision,
 (SELECT d.document->'reference' FROM validation.finding_disposition d WHERE d.finding_id=f.finding_id AND d.document ? 'reference'
  ORDER BY d.revision DESC LIMIT 1)`

func scanFinding(row pgx.Row) (h.LifecycleFinding, error) {
	var out h.LifecycleFinding
	var status h.LifecycleDispositionState
	var revision int
	var ref *h.LifecycleReference
	err := row.Scan(&out, &status, &revision, &ref)
	out.Disposition, out.Revision, out.Reference = status, revision, ref
	return out, scopeError(err)
}

func readFinding(ctx context.Context, db queryRower, p *iam.Principal, id uuid.UUID) (h.LifecycleFinding, error) {
	return scanFinding(db.QueryRow(ctx, "SELECT "+findingColumns+findingTables+" WHERE "+scopeSQL+" AND f.finding_id=$4", p.TenantID, p.ProjectID, p.DeploymentID, id))
}

type queryReader interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func attachHistory(ctx context.Context, db queryReader, out *h.LifecycleFinding) error {
	rows, err := db.Query(ctx, "SELECT document FROM validation.finding_disposition WHERE finding_id=$1 ORDER BY revision", out.Id)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (h.LifecycleDisposition, error) {
		var item h.LifecycleDisposition
		err := row.Scan(&item)
		return item, err
	})
	out.History = &list
	return err
}

func (s *Service) getFinding(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "read", false)
	if err != nil {
		return err
	}
	id, err := iam.ID(r, "finding_id")
	if err != nil {
		return err
	}
	item, err := readFinding(r.Context(), s.IAM.Pool, p, id)
	if err != nil {
		return err
	}
	if err = s.checkDeliveryRunByID(r.Context(), p, item.RunId); err != nil {
		return err
	}
	if err = attachHistory(r.Context(), s.IAM.Pool, &item); err != nil {
		return err
	}
	w.Header().Set("ETag", strconv.Quote(strconv.Itoa(item.Revision)))
	iam.JSON(w, 200, item)
	return nil
}

func (s *Service) listFindings(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "read", false)
	if err != nil {
		return err
	}
	var run, asset *uuid.UUID
	if r.PathValue("run_id") != "" {
		id, err := iam.ID(r, "run_id")
		if err != nil {
			return err
		}
		if _, err = readRun(r.Context(), s.IAM.Pool, p, id); err != nil {
			return err
		}
		run = &id
	}
	q := r.URL.Query()
	if run == nil && q.Get("run_id") != "" {
		id, err := uuid.Parse(q.Get("run_id"))
		if err != nil || id == uuid.Nil {
			return iam.Invalid
		}
		run = &id
	}
	if run != nil {
		if err := s.checkDeliveryRunByID(r.Context(), p, *run); err != nil {
			return err
		}
	}
	if raw := q.Get("asset_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil || id == uuid.Nil {
			return iam.Invalid
		}
		asset = &id
	}
	domain, status, severity, outcome, query, source := q.Get("domain"), q.Get("status"), q.Get("severity"), q.Get("outcome"), strings.TrimSpace(q.Get("q")), q.Get("source")
	if len(query) > 150 || len(source) > 40 || (domain != "" && !h.LifecycleDomain(domain).Valid()) ||
		(status != "" && !h.LifecycleDispositionState(status).Valid()) || (severity != "" && !h.LifecycleSeverity(severity).Valid()) ||
		(outcome != "" && !h.LifecycleOutcome(outcome).Valid()) {
		return iam.Invalid
	}
	var blocking *bool
	if raw := q.Get("blocking"); raw != "" {
		value, err := strconv.ParseBool(raw)
		if err != nil {
			return iam.Invalid
		}
		blocking = &value
	}
	selected, err := deliveryQueryScope(r)
	if err != nil {
		return err
	}
	if selected.Type == "asset" {
		if asset != nil && *asset != *selected.Id {
			return iam.Invalid
		}
		asset = selected.Id
		selected = h.LifecycleDeliveryScope{Type: "project"}
	}
	var members []uuid.UUID
	switch selected.Type {
	case "network_group", "fabric_delivery", "provision_delivery":
		if run == nil {
			return iam.Invalid
		}
		fixed, err := readRun(r.Context(), s.IAM.Pool, p, *run)
		if err != nil {
			return err
		}
		if selected.Type == "network_group" {
			if fixed.DeliveryBaselines == nil {
				return iam.Missing
			}
			targets, _, err := s.deliveryTargets(r.Context(), p, *fixed.DeliveryBaselines, selected)
			if err != nil {
				return err
			}
			members = deliveryTargetIDs(targets)
		} else {
			if fixed.DeliveryScope == nil || deliveryScopeKey(*fixed.DeliveryScope) != deliveryScopeKey(selected) {
				return iam.Invalid
			}
			// 查询已限定到这份回执的核查运行，保留其中所有可见问题。
			selected = h.LifecycleDeliveryScope{Type: "project"}
		}
	case "project", "rack", "unplaced":
	default:
		return iam.Invalid
	}
	checkKey := q.Get("check_key")
	if len(checkKey) > 50 {
		return iam.Invalid
	}
	var openOnly bool
	if raw := q.Get("open_only"); raw != "" {
		value, err := strconv.ParseBool(raw)
		if err != nil {
			return iam.Invalid
		}
		openOnly = value
	}
	pg, err := parsePage(r, p, []any{run, asset, domain, status, severity, outcome, query, source, blocking, checkKey, openOnly, selected.Type, selected.Id})
	if err != nil {
		return err
	}
	var after *uuid.UUID
	var rank int16
	if pg.cursor != "" {
		rawRank, rawID, found := strings.Cut(pg.cursor, ":")
		id, err := uuid.Parse(rawID)
		n, rankErr := strconv.ParseInt(rawRank, 10, 16)
		if !found || err != nil || rankErr != nil {
			return iam.Invalid
		}
		after, rank = &id, int16(n)
	}
	rows, err := s.IAM.Pool.Query(r.Context(), "SELECT "+findingColumns+findingTables+" WHERE "+scopeSQL+`
 AND ($4::uuid IS NULL OR r.run_id=$4) AND ($5::uuid IS NULL OR f.asset_id=$5)
 AND ($6='' OR f.domain=$6) AND ($7='' OR f.disposition=$7) AND ($8='' OR f.severity=$8)
 AND (CASE WHEN $9='' THEN f.outcome<>'matched' ELSE f.outcome=$9 END)
 AND ($10='' OR position(lower($10) in lower(f.label || ' ' || coalesce(f.asset_id::text,'') || ' ' || f.subject_key))>0)
 AND ($11='' OR $11=ANY(f.evidence_systems)) AND ($12::boolean IS NULL OR f.blocking=$12)
 AND ($13::uuid IS NULL OR (f.priority,f.finding_id)<($14,$13))
 AND ($16='' OR f.document->>'delivery_check_key'=$16)
 AND (NOT $17::boolean OR (f.outcome<>'not_applicable' AND `+openFindingSQL+`))
 AND ($18='project' OR ($18='network_group' AND f.asset_id=ANY($20::uuid[]))
   OR (f.document#>>'{delivery_scope,type}'=$18 AND coalesce(f.document#>>'{delivery_scope,id}','')=$19))
 AND ($4::uuid IS NOT NULL OR NOT r.document ? 'delivery_baselines')
 ORDER BY f.priority DESC,f.finding_id DESC LIMIT $15`,
		p.TenantID, p.ProjectID, p.DeploymentID, run, asset, domain, status, severity, outcome, query, source, blocking, after, rank, pg.limit+1, checkKey, openOnly, selected.Type, scopeIDString(selected), members)
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (h.LifecycleFinding, error) { return scanFinding(row) })
	if err != nil {
		return err
	}
	out := h.LifecycleFindingPage{Items: items, HasMore: len(items) > pg.limit}
	if out.HasMore {
		out.Items = items[:pg.limit]
		last := out.Items[len(out.Items)-1]
		out.NextCursor = pg.token(strconv.Itoa(int(priority(last))) + ":" + last.Id.String())
	}
	iam.JSON(w, 200, out)
	return nil
}

func (s *Service) disposition(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "disposition", true)
	if err != nil {
		return err
	}
	id, err := iam.ID(r, "finding_id")
	if err != nil {
		return err
	}
	var input h.LifecycleDispositionCreate
	if err = iam.Decode(r, &input); err != nil {
		return err
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if !input.Action.Valid() || input.Reason == "" || len(input.Reason) > 3000 {
		return iam.Invalid
	}
	key, err := requestKey(r)
	if err != nil {
		return err
	}
	expected, err := strconv.Atoi(strings.Trim(strings.TrimSpace(r.Header.Get("If-Match")), "\""))
	if err != nil || expected < 0 {
		return failure(400, "REVISION_REQUIRED", "Provide the current finding revision in If-Match.")
	}
	if input.Reference != nil {
		if input.Action != "remediation_linked" || input.Reference.Id == uuid.Nil || !input.Reference.Kind.Valid() {
			return iam.Invalid
		}
	} else if input.Action == "remediation_linked" {
		return iam.Invalid
	}
	if (input.RecheckRunId != nil) != (input.Action == "resolved") || (input.ExpiresAt != nil) != (input.Action == "accepted_risk") {
		return iam.Invalid
	}
	hash := jsonHash(input)
	ctx := r.Context()
	var out h.LifecycleFinding
	err = s.IAM.Transaction(r, "validation.finding.disposition", id.String(), func(tx pgx.Tx) error {
		if err := s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, "validation.disposition", true); err != nil {
			return err
		}
		var runID uuid.UUID
		var subject string
		// 签署和处置使用同一 Run 锁，避免签署同时读取到部分处置状态。
		err := tx.QueryRow(ctx, "SELECT r.run_id,f.subject_key"+findingTables+" WHERE "+scopeSQL+" AND f.finding_id=$4 FOR UPDATE OF r", p.TenantID, p.ProjectID, p.DeploymentID, id).Scan(&runID, &subject)
		if err != nil {
			return scopeError(err)
		}
		if err = s.checkDeliveryRunByID(ctx, p, runID); err != nil {
			return err
		}
		var retryHash string
		err = tx.QueryRow(ctx, "SELECT request_hash FROM validation.finding_disposition WHERE finding_id=$1 AND actor_id=$2 AND request_key=$3",
			id, p.UserID, key).Scan(&retryHash)
		if err == nil {
			if retryHash != hash {
				return iam.Conflict
			}
			out, err = readFinding(ctx, tx, p, id)
			return err
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		out, err = readFinding(ctx, tx, p, id)
		if err != nil {
			return err
		}
		if out.Revision != expected {
			return failure(409, "LIFECYCLE_FINDING_REVISION_CONFLICT", "Reload the finding before adding a disposition.")
		}
		if out.Outcome == "matched" || out.Outcome == "not_applicable" || !allowsDisposition(out.Disposition, input.Action) {
			return failure(422, "LIFECYCLE_DISPOSITION_INVALID", "This disposition does not apply to the finding's current state.")
		}
		now := time.Now().UTC()
		switch input.Action {
		case "accepted_risk":
			if !input.ExpiresAt.After(now) {
				return failure(422, "LIFECYCLE_ACCEPTED_RISK_EXPIRED", "Specify a future risk review date.")
			}
			if err = s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, "validation.signoff", false); err != nil {
				return err
			}
		case "remediation_linked":
			if s.ValidateReference == nil {
				return iam.Unavailable
			}
			if err = s.ValidateReference(ctx, *p, string(input.Reference.Kind), input.Reference.Id); err != nil {
				return scopeError(err)
			}
		case "resolved":
			var proven bool
			// 只接受同一范围、同一规则对象在直接复核 Run 中的明确匹配。
			err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM validation.comparison_run n
 JOIN validation.comparison_finding check_row ON check_row.run_id=n.run_id
 WHERE n.run_id=$1 AND n.previous_run_id=$2 AND n.state IN ('complete','partial') AND check_row.subject_key=$3
 AND check_row.outcome='matched' AND check_row.document->'rule'->>'version'=$4)`, input.RecheckRunId, runID, subject, out.Rule.Version).Scan(&proven)
			if err != nil {
				return err
			}
			if !proven {
				return failure(422, "LIFECYCLE_RECHECK_EVIDENCE_REQUIRED", "Resolve using a linked recheck with a matching result for this rule and subject.")
			}
		}
		item := h.LifecycleDisposition{Id: uuid.New(), Action: input.Action, PreviousState: out.Disposition, Reason: input.Reason,
			ActorId: p.UserID, CreatedAt: now, Revision: expected + 1, Reference: input.Reference, ExpiresAt: input.ExpiresAt, RecheckRunId: input.RecheckRunId}
		_, err = tx.Exec(ctx, `INSERT INTO validation.finding_disposition(disposition_id,finding_id,actor_id,request_key,request_hash,revision,document)
 VALUES($1,$2,$3,$4,$5,$6,$7)`, item.Id, id, p.UserID, key, hash, item.Revision, marsh(item))
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE validation.comparison_finding SET disposition=$2,revision=$3 WHERE finding_id=$1", id, item.Action, item.Revision)
		if err != nil {
			return err
		}
		out.Disposition, out.Revision = h.LifecycleDispositionState(item.Action), item.Revision
		if item.Reference != nil {
			out.Reference = item.Reference
		}
		iam.Audit(r, nil, map[string]any{"run_id": runID, "revision": out.Revision, "state": out.Disposition})
		return nil
	})
	if err != nil {
		return err
	}
	if err = attachHistory(ctx, s.IAM.Pool, &out); err != nil {
		return err
	}
	w.Header().Set("ETag", strconv.Quote(strconv.Itoa(out.Revision)))
	iam.JSON(w, 201, out)
	return nil
}

func allowsDisposition(from h.LifecycleDispositionState, action h.LifecycleDispositionAction) bool {
	closed := slices.Contains([]h.LifecycleDispositionState{"resolved", "false_positive", "accepted_risk"}, from)
	switch action {
	case "resolved":
		return from == "fixed_pending_recheck"
	case "reopened":
		return closed || from == "fixed_pending_recheck"
	case "fixed_pending_recheck":
		return from == "confirmed_issue" || from == "remediation_required" || from == "remediation_linked"
	default:
		return !closed
	}
}
