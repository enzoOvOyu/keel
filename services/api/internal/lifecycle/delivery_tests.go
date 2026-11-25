package lifecycle

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"mime"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/lifecycle/evidence"
	h "keel/services/api/internal/platform/httpapi"
)

const maxFieldTestArtifact = 64 << 10
const fieldTestRoute = "/api/v1/validation/delivery/test-evidence"

const fieldTestScope = "tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid"

type fieldTestFlowReader interface {
	ReadLifecycleFieldTest(context.Context, iam.Principal, uuid.UUID) (evidence.DeliveryTestExecution, error)
	ValidateLifecycleReference(context.Context, iam.Principal, string, uuid.UUID) error
}

func decodeFieldTestJSON(raw []byte, value any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		return iam.Invalid
	}
	return nil
}

// A Go numeric zero cannot distinguish a measured zero from an omitted or
// null wire value. Compare only metrics with both numbers explicitly present.
func requireFieldTestNumbers(raw []byte) error {
	var fields struct {
		Metrics []struct {
			Value     *float64 `json:"value"`
			Threshold *float64 `json:"threshold"`
		} `json:"metrics"`
	}
	if err := json.Unmarshal(raw, &fields); err != nil {
		return iam.Invalid
	}
	for _, metric := range fields.Metrics {
		if metric.Value == nil || metric.Threshold == nil {
			return iam.Invalid
		}
	}
	return nil
}

func decodeFieldTestRequest(r *http.Request) (h.LifecycleTestEvidenceCreate, error) {
	var in h.LifecycleTestEvidenceCreate
	var raw json.RawMessage
	if err := iam.Decode(r, &raw); err != nil {
		return in, err
	}
	if err := decodeFieldTestJSON(raw, &in); err != nil {
		return in, err
	}
	if in.Report != nil {
		var fields struct {
			Report json.RawMessage `json:"report"`
		}
		if err := json.Unmarshal(raw, &fields); err != nil {
			return in, iam.Invalid
		}
		if err := requireFieldTestNumbers(fields.Report); err != nil {
			return in, err
		}
	}
	return in, nil
}

func (s *Service) registerFieldTests(mux *http.ServeMux) {
	s.IAM.Route(mux, "GET "+deliveryTestLaunchRoute, "", s.previewFieldTest)
	s.IAM.Route(mux, "POST "+deliveryTestLaunchRoute, "", s.launchFieldTest)
	s.IAM.Route(mux, "GET "+fieldTestRoute, "", s.listFieldTestEvidence)
	s.IAM.Route(mux, "POST "+fieldTestRoute, "", s.attachFieldTestEvidence)
	s.IAM.Route(mux, "GET "+fieldTestRoute+"/{evidence_id}/artifact", "", s.getFieldTestArtifact)
}

func sameTestAssets(a, b []uuid.UUID) bool {
	order := func(ids []uuid.UUID) []uuid.UUID {
		copied := slices.Clone(ids)
		slices.SortFunc(copied, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
		return copied
	}
	return slices.Equal(order(a), order(b))
}

func evaluateFieldReport(report *h.LifecycleTestReport, now time.Time) (bool, error) {
	switch report.Kind {
	case "nccl", "dcgm", "nvlink", "rdma", "site_power", "site_cooling", "hpl", "workload", "storage":
	default:
		return false, iam.Invalid
	}
	if report.PlanningRevisionId == uuid.Nil || report.ActualRevisionId == uuid.Nil ||
		len(report.AssetIds) == 0 || len(report.AssetIds) > 1000 || report.ObservedAt.IsZero() ||
		report.ObservedAt.After(now) || report.Samples < 1 || len(report.Metrics) == 0 || len(report.Metrics) > 32 {
		return false, iam.Invalid
	}
	for _, value := range []*string{&report.Tool, &report.ToolVersion, &report.CriteriaRef, &report.TestProfile, &report.Conditions} {
		*value = strings.TrimSpace(*value)
		if *value == "" || len(*value) > 2000 {
			return false, iam.Invalid
		}
	}
	slices.SortFunc(report.AssetIds, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	if slices.Contains(report.AssetIds, uuid.Nil) || len(slices.Compact(slices.Clone(report.AssetIds))) != len(report.AssetIds) {
		return false, iam.Invalid
	}
	passed := true
	keys := make(map[string]struct{}, len(report.Metrics))
	for i := range report.Metrics {
		metric := &report.Metrics[i]
		metric.Name, metric.Unit = strings.TrimSpace(metric.Name), strings.TrimSpace(metric.Unit)
		if metric.Name == "" || metric.Unit == "" || len(metric.Name) > 128 || len(metric.Unit) > 32 ||
			math.IsInf(float64(metric.Value), 0) || math.IsNaN(float64(metric.Value)) ||
			math.IsInf(float64(metric.Threshold), 0) || math.IsNaN(float64(metric.Threshold)) {
			return false, iam.Invalid
		}
		key := metric.Name + "\x00" + metric.Unit
		if _, duplicate := keys[key]; duplicate {
			return false, iam.Invalid
		}
		keys[key] = struct{}{}
		switch metric.Operator {
		case "gte":
			passed = passed && metric.Value >= metric.Threshold
		case "lte":
			passed = passed && metric.Value <= metric.Threshold
		case "eq":
			passed = passed && metric.Value == metric.Threshold
		default:
			return false, iam.Invalid
		}
	}
	return passed, nil
}

func (s *Service) testArtifactInput(ctx context.Context, p *iam.Principal, in h.LifecycleTestEvidenceCreate) (h.LifecycleTestReport, string, []byte, error) {
	if in.FlowExecutionId == nil {
		if in.Report == nil || in.ArtifactName == nil || in.ArtifactText == nil {
			return h.LifecycleTestReport{}, "", nil, iam.Invalid
		}
		data := []byte(*in.ArtifactText)
		name := strings.TrimSpace(*in.ArtifactName)
		if name == "" || len(name) > 160 || strings.ContainsAny(name, "/\\\r\n\x00") ||
			len(data) > maxFieldTestArtifact || len(bytes.TrimSpace(data)) == 0 || !utf8.Valid(data) ||
			bytes.IndexByte(data, 0) >= 0 {
			return h.LifecycleTestReport{}, "", nil, iam.Invalid
		}
		return *in.Report, name, data, nil
	}
	if *in.FlowExecutionId == uuid.Nil || in.Report != nil || in.ArtifactName != nil || in.ArtifactText != nil {
		return h.LifecycleTestReport{}, "", nil, iam.Invalid
	}
	if s.TestFlows == nil {
		return h.LifecycleTestReport{}, "", nil, iam.Unavailable
	}
	execution, err := s.TestFlows.ReadLifecycleFieldTest(ctx, *p, *in.FlowExecutionId)
	if err != nil {
		return h.LifecycleTestReport{}, "", nil, err
	}
	var report h.LifecycleTestReport
	if len(execution.Report) > maxFieldTestArtifact || decodeFieldTestJSON(execution.Report, &report) != nil ||
		requireFieldTestNumbers(execution.Report) != nil ||
		(execution.StartedAt != nil && report.ObservedAt.Before(*execution.StartedAt)) ||
		!sameTestAssets(report.AssetIds, execution.AssetIDs) || report.ObservedAt.After(execution.CompletedAt) {
		return h.LifecycleTestReport{}, "", nil, failure(422, "FIELD_TEST_TARGET_MISMATCH", "The typed report must use the exact submitted targets and recorded execution time.")
	}
	return report, "keel-delivery-test-report.json", execution.Report, nil
}

func (s *Service) verifyFieldTestTargets(ctx context.Context, p *iam.Principal, report h.LifecycleTestReport) error {
	// Use the same fixed CMDB read on upload, report detail and worker attach.
	for _, rev := range []uuid.UUID{report.PlanningRevisionId, report.ActualRevisionId} {
		facts, err := s.CMDB.ReadLifecycleEvidence(ctx, *p, evidence.Request{
			Baseline: evidence.Baseline{Kind: "cmdb_revision", Layer: "recorded", ID: rev},
			Scope:    evidence.Scope{AssetIDs: report.AssetIds},
			Domains:  []string{"lifecycle"},
		})
		if err != nil {
			return err
		}
		if !sameTestAssets(facts.AssetIDs, report.AssetIds) {
			return failure(422, "FIELD_TEST_TARGET_MISMATCH", "Every tested target must be visible in both fixed revisions.")
		}
	}
	return nil
}

func (s *Service) attachFieldTestEvidence(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "signoff", true)
	if err != nil {
		return err
	}
	key, err := requestKey(r)
	if err != nil {
		return err
	}
	in, err := decodeFieldTestRequest(r)
	if err != nil {
		return err
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Reason == "" || len(in.Reason) > 2000 {
		return iam.Invalid
	}
	ctx, stop := context.WithTimeout(r.Context(), 20*time.Second)
	defer stop()
	requestHash := jsonHash(in)
	retry := func(db queryRower) (out h.LifecycleTestEvidence, err error) {
		var prior string
		err = db.QueryRow(ctx, "SELECT document,request_hash FROM validation.field_test_evidence WHERE "+fieldTestScope+
			" AND reviewed_by=$4 AND request_key=$5", p.TenantID, p.ProjectID, p.DeploymentID, p.UserID, key).Scan(&out, &prior)
		if err == nil && prior != requestHash {
			return out, iam.Conflict
		}
		return
	}
	if prior, err := retry(s.IAM.Pool); err == nil {
		if err := s.authorizeFieldTest(ctx, p, prior); err != nil {
			return err
		}
		iam.JSON(w, 201, prior)
		return nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	// Freeze workflow-derived test runs and manual reviewed artifacts identically.
	report, name, data, err := s.testArtifactInput(ctx, p, in)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	passed, err := evaluateFieldReport(&report, now)
	if err != nil {
		return err
	}
	approvedPlan, err := s.Kickoff.ReadLifecyclePlanningSource(ctx, *p, nil)
	if err != nil {
		return err
	}
	if approvedPlan.RevisionID == nil || *approvedPlan.RevisionID != report.PlanningRevisionId {
		return failure(409, "FIELD_TEST_PLANNING_CHANGED", "The report must be scoped to the approved planning revision currently being checked.")
	}
	if err := s.verifyFieldTestTargets(ctx, p, report); err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	digest := sha256.Sum256(data)
	item := h.LifecycleTestEvidence{Id: id, Report: report, Source: "reviewed_report", ArtifactName: &name,
		ArtifactSha256: hex.EncodeToString(digest[:]), ReviewedBy: p.UserID, ReviewedAt: now, Reason: in.Reason, Conclusion: "difference"}
	if passed {
		item.Conclusion = "passed"
	}
	if in.FlowExecutionId != nil {
		item.Source, item.FlowExecutionId = "flows_execution", in.FlowExecutionId
	}
	err = s.IAM.Transaction(r.WithContext(ctx), "validation.test_evidence.attach", id.String(), func(tx pgx.Tx) error {
		if err := s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, "validation.signoff", true); err != nil {
			return err
		}
		var inserted uuid.UUID
		err := tx.QueryRow(ctx, `INSERT INTO validation.field_test_evidence
 (evidence_id,tenant_id,project_id,deployment_id,planning_revision_id,actual_revision_id,reviewed_by,request_key,request_hash,document,artifact_bytes,reviewed_at)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) ON CONFLICT (tenant_id,project_id,deployment_id,reviewed_by,request_key)
 DO NOTHING RETURNING evidence_id`, id, p.TenantID, p.ProjectID, p.DeploymentID, report.PlanningRevisionId,
			report.ActualRevisionId, p.UserID, key, requestHash, marsh(item), data, now).Scan(&inserted)
		if errors.Is(err, pgx.ErrNoRows) {
			item, err = retry(tx)
			return err
		}
		if err != nil {
			return err
		}
		iam.Audit(r, nil, map[string]any{"test_evidence_id": id, "artifact_sha256": item.ArtifactSha256, "conclusion": item.Conclusion})
		return nil
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 201, item)
	return nil
}

func (s *Service) authorizeFieldTest(ctx context.Context, p *iam.Principal, item h.LifecycleTestEvidence) error {
	if item.FlowExecutionId != nil {
		if s.TestFlows == nil {
			return iam.Unavailable
		}
		if err := s.TestFlows.ValidateLifecycleReference(ctx, *p, "flows_execution", *item.FlowExecutionId); err != nil {
			return err
		}
	}
	return s.verifyFieldTestTargets(ctx, p, item.Report)
}

func fieldTestHidden(err error) bool {
	var f *iam.Failure
	return errors.Is(err, iam.Denied) || errors.Is(err, iam.Missing) ||
		errors.As(err, &f) && (f.Status == 403 || f.Status == 404 || f.Code == "FIELD_TEST_TARGET_MISMATCH")
}

func (s *Service) listFieldTestEvidence(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "read", false)
	if err != nil {
		return err
	}
	var planning *uuid.UUID
	if value := r.URL.Query().Get("planning_revision_id"); value != "" {
		id, err := uuid.Parse(value)
		if err != nil || id == uuid.Nil {
			return iam.Invalid
		}
		planning = &id
	}
	pg, err := parsePage(r, p, planning)
	if err != nil {
		return err
	}
	after, err := pg.afterID()
	if err != nil {
		return err
	}
	out := h.LifecycleTestEvidencePage{Items: []h.LifecycleTestEvidence{}}
	ctx := r.Context()
	for {
		rows, err := s.IAM.Pool.Query(ctx, "SELECT document FROM validation.field_test_evidence WHERE "+fieldTestScope+
			" AND ($4::uuid IS NULL OR planning_revision_id=$4) AND ($5::uuid IS NULL OR evidence_id<$5)"+
			" ORDER BY evidence_id DESC LIMIT $6", p.TenantID, p.ProjectID, p.DeploymentID, planning, after, pg.limit+1)
		if err != nil {
			return err
		}
		items, err := pgx.CollectRows(rows, pgx.RowTo[h.LifecycleTestEvidence])
		if err != nil {
			return err
		}
		for _, item := range items {
			if err := s.authorizeFieldTest(ctx, p, item); err != nil {
				if fieldTestHidden(err) {
					continue
				}
				return err
			}
			if len(out.Items) == pg.limit {
				out.HasMore = true
				out.NextCursor = pg.token(out.Items[len(out.Items)-1].Id.String())
				iam.JSON(w, 200, out)
				return nil
			}
			out.Items = append(out.Items, item)
		}
		if len(items) < pg.limit+1 {
			break
		}
		after = &items[len(items)-1].Id
	}
	iam.JSON(w, 200, out)
	return nil
}

func (s *Service) getFieldTestArtifact(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "read", false)
	if err != nil {
		return err
	}
	id, err := iam.ID(r, "evidence_id")
	if err != nil {
		return err
	}
	ctx := r.Context()
	var item h.LifecycleTestEvidence
	var data []byte
	err = s.IAM.Pool.QueryRow(ctx, "SELECT document,artifact_bytes FROM validation.field_test_evidence WHERE "+
		fieldTestScope+" AND evidence_id=$4", p.TenantID, p.ProjectID, p.DeploymentID, id).Scan(&item, &data)
	if err != nil {
		return scopeError(err)
	}
	if err := s.authorizeFieldTest(ctx, p, item); err != nil {
		return err
	}
	digest := sha256.Sum256(data)
	if len(data) > maxFieldTestArtifact || hex.EncodeToString(digest[:]) != item.ArtifactSha256 {
		return failure(409, "FIELD_TEST_ARTIFACT_MISMATCH", "The source artifact no longer matches its reviewed checksum.")
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	filename := "field-test-report.txt"
	if item.ArtifactName != nil {
		filename = *item.ArtifactName
	}
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, err = w.Write(data)
	return err
}

// selectFieldTestEvidence freezes a check's compatible, fully scoped reviewed set.
// The newest result for the same kind, membership, profile and criterion wins.
func (s *Service) selectFieldTestEvidence(ctx context.Context, p *iam.Principal, planning uuid.UUID, scopeAssetIDs []uuid.UUID) ([]h.LifecycleTestEvidence, error) {
	return s.queryFieldTests(ctx, p, planning, nil, scopeAssetIDs)
}

// readFieldTestEvidenceByIDs lets a worker read exactly the references persisted
// by the run creator, while rechecking current origin and asset visibility.
func (s *Service) readFieldTestEvidenceByIDs(ctx context.Context, p *iam.Principal, planning uuid.UUID, frozenIDs []uuid.UUID) ([]h.LifecycleTestEvidence, error) {
	if len(frozenIDs) == 0 {
		return nil, nil
	}
	return s.queryFieldTests(ctx, p, planning, &frozenIDs, nil)
}

func (s *Service) queryFieldTests(ctx context.Context, p *iam.Principal, planning uuid.UUID, exactIDs *[]uuid.UUID, scopeAssetIDs []uuid.UUID) ([]h.LifecycleTestEvidence, error) {
	rows, err := s.IAM.Pool.Query(ctx, "SELECT document FROM validation.field_test_evidence WHERE "+fieldTestScope+
		" AND planning_revision_id=$4 AND ($5::uuid[] IS NULL OR evidence_id=ANY($5))"+
		" ORDER BY (document#>>'{report,observed_at}')::timestamptz DESC,evidence_id DESC",
		p.TenantID, p.ProjectID, p.DeploymentID, planning, exactIDs)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowTo[h.LifecycleTestEvidence])
	if err != nil {
		return nil, err
	}
	scope := make(map[uuid.UUID]struct{}, len(scopeAssetIDs))
	for _, id := range scopeAssetIDs {
		scope[id] = struct{}{}
	}
	artifactKeys := make(map[string]struct{}, len(items))
	var selected []h.LifecycleTestEvidence
	for _, item := range items {
		if len(scope) > 0 && slices.ContainsFunc(item.Report.AssetIds, func(id uuid.UUID) bool {
			_, allowed := scope[id]
			return !allowed
		}) {
			continue
		}
		key := fieldTestFingerprint(item.Report)
		if _, duplicate := artifactKeys[key]; exactIDs == nil && duplicate {
			continue
		}
		if err := s.authorizeFieldTest(ctx, p, item); err != nil {
			if fieldTestHidden(err) {
				continue
			}
			return nil, err
		}
		artifactKeys[key] = struct{}{}
		selected = append(selected, item)
	}
	return selected, nil
}

func fieldTestFingerprint(report h.LifecycleTestReport) string {
	criteria := slices.Clone(report.Metrics)
	for i := range criteria {
		criteria[i].Value = 0
	}
	slices.SortFunc(criteria, func(a, b h.LifecycleTestMetric) int {
		return strings.Compare(a.Name+"\x00"+a.Unit, b.Name+"\x00"+b.Unit)
	})
	return jsonHash([]any{report.Kind, report.AssetIds, report.TestProfile, report.Tool, report.ToolVersion,
		report.CriteriaRef, report.Conditions, criteria})
}
