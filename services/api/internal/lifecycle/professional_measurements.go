package lifecycle

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"keel/services/api/internal/iam"
	h "keel/services/api/internal/platform/httpapi"
)

type professionalDatasetOwner interface {
	OpenLifecycleProfessionalMeasurements(context.Context, iam.Principal, uuid.UUID) (io.ReadCloser, error)
}

func (s *Service) listProfessionalMeasurements(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "read", false)
	if err != nil {
		return err
	}
	id, err := iam.ID(r, "test_id")
	if err != nil {
		return err
	}
	ctx := r.Context()
	if !s.IAM.Allowed(ctx, p.UserID, "autojobs.execution.read", p.TenantID, p.ProjectID, p.DeploymentID) {
		return iam.Denied
	}
	test, _, err := readProfessionalTest(ctx, s.IAM.Pool, p, id)
	if err != nil {
		return err
	}
	if err := s.authorizeProfessionalTargets(ctx, p, test); err != nil {
		return err
	}

	q := r.URL.Query()
	asset, err := optionalMeasurementID(q.Get("asset_id"))
	if err != nil {
		return err
	}
	from, err := optionalMeasurementTime(q.Get("from"))
	if err != nil {
		return err
	}
	until, err := optionalMeasurementTime(q.Get("to"))
	if err != nil || from != nil && until != nil && until.Before(*from) {
		return iam.Invalid
	}
	gpus := slices.Clone(q["gpu_uuids"])
	if gpu := q.Get("gpu_uuid"); gpu != "" {
		gpus = append(gpus, gpu)
	}
	peers := slices.Clone(q["peer_gpu_uuids"])
	metric, unit, state := q.Get("metric"), q.Get("unit"), q.Get("diagnostic_status")
	if len(gpus) > 16 || len(peers) > 16 || len(metric) > 128 || len(unit) > 48 ||
		state != "" && !h.LifecycleProfessionalDiagnosticState(state).Valid() {
		return iam.Invalid
	}
	for _, group := range [][]string{gpus, peers} {
		for i, value := range group {
			group[i] = strings.ToLower(strings.TrimSpace(value))
		}
		slices.Sort(group)
	}
	if len(gpus) == 0 {
		gpus = nil
	}
	if len(peers) == 0 {
		peers = nil
	}
	pg, err := parsePage(r, p, []any{id, asset, gpus, peers, metric, unit, state, from, until})
	if err != nil {
		return err
	}
	limit := 250
	if value := q.Get("limit"); value != "" {
		limit, err = strconv.Atoi(value)
		if err != nil || limit < 1 || limit > 1000 {
			return iam.Invalid
		}
	}
	var after int64
	if pg.cursor != "" {
		after, err = strconv.ParseInt(pg.cursor, 10, 64)
		if err != nil || after < 1 {
			return iam.Invalid
		}
	}
	out := h.LifecycleProfessionalMeasurementPage{Items: []h.LifecycleProfessionalMeasurement{}}
	if test.Result == nil {
		iam.JSON(w, 200, out)
		return nil
	}
	out.MeasurementCount = test.Result.MeasurementCount
	type item struct {
		ordinal int64
		sample  h.LifecycleProfessionalMeasurement
	}
	page := make([]item, 0, limit+1)
	if test.Result.MeasurementCount != nil {
		rows, err := s.IAM.Pool.Query(ctx, `SELECT ordinal,document FROM validation.professional_measurement
 WHERE test_id=$1 AND ordinal>$2 AND ($3='' OR metric=$3) AND ($4='' OR unit=$4)
 AND ($5::uuid IS NULL OR asset_id=$5) AND ($6::text[] IS NULL OR gpu_uuid=ANY($6))
 AND ($7::text[] IS NULL OR peer_gpu_uuid=ANY($7))
 AND ($8::timestamptz IS NULL OR measured_at>=$8) AND ($9::timestamptz IS NULL OR measured_at<=$9)
 AND ($10='' OR diagnostic_status=$10) ORDER BY ordinal LIMIT $11`,
			id, after, metric, unit, asset, gpus, peers, from, until, state, limit+1)
		if err != nil {
			return err
		}
		page, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (v item, err error) {
			err = row.Scan(&v.ordinal, &v.sample)
			return
		})
		if err != nil {
			return err
		}
	} else {
		// 已完成的旧报告仍可按原数据浏览。
		for i, sample := range test.Result.Measurements {
			ordinal := int64(i + 1)
			if ordinal <= after || metric != "" && sample.Metric != metric || unit != "" && sample.Unit != unit ||
				asset != nil && (sample.AssetId == nil || *asset != *sample.AssetId) ||
				gpus != nil && (sample.GpuUuid == nil || !slices.Contains(gpus, strings.ToLower(*sample.GpuUuid))) ||
				peers != nil && (sample.PeerGpuUuid == nil || !slices.Contains(peers, strings.ToLower(*sample.PeerGpuUuid))) ||
				state != "" && (sample.DiagnosticStatus == nil || state != string(*sample.DiagnosticStatus)) ||
				from != nil && (sample.Timestamp == nil || sample.Timestamp.Before(*from)) ||
				until != nil && (sample.Timestamp == nil || sample.Timestamp.After(*until)) {
				continue
			}
			page = append(page, item{ordinal, sample})
			if len(page) > limit {
				break
			}
		}
	}
	if len(page) > limit {
		out.NextCursor = pg.token(strconv.FormatInt(page[limit-1].ordinal, 10))
		page = page[:limit]
	}
	for _, row := range page {
		out.Items = append(out.Items, row.sample)
	}
	iam.JSON(w, 200, out)
	return nil
}

func optionalMeasurementID(value string) (*uuid.UUID, error) {
	if value == "" {
		return nil, nil
	}
	id, err := uuid.Parse(value)
	if err != nil || id == uuid.Nil {
		return nil, iam.Invalid
	}
	return &id, nil
}

func optionalMeasurementTime(value string) (*time.Time, error) {
	if value == "" {
		return nil, nil
	}
	at, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return nil, iam.Invalid
	}
	return &at, nil
}

func (s *Service) evaluateAndStoreProfessionalDataset(ctx context.Context, p *iam.Principal, test *h.LifecycleProfessionalTest, result *h.LifecycleProfessionalResult) error {
	owner, ok := s.TestFlows.(professionalDatasetOwner)
	digest := result.MeasurementSha256
	if !ok || digest == nil || len(*digest) != 64 || result.MeasurementCount == nil || *result.MeasurementCount < 0 {
		return professionalResultError("The measurement receipt is missing its artifact metadata.")
	}
	stream, err := owner.OpenLifecycleProfessionalMeasurements(ctx, *p, test.Id)
	if err != nil {
		return err
	}
	defer stream.Close()
	tx, err := s.IAM.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var already bool
	if err := tx.QueryRow(ctx, "SELECT completed FROM validation.professional_test WHERE "+qualificationScopeSQL+" AND test_id=$4 FOR UPDATE",
		p.TenantID, p.ProjectID, p.DeploymentID, test.Id).Scan(&already); err != nil {
		return err
	}
	if already {
		stored, _, err := readProfessionalTest(ctx, tx, p, test.Id)
		*test = stored
		return err
	}

	evidenceHash := sha256.New()
	scanner := bufio.NewScanner(io.TeeReader(stream, evidenceHash))
	scanner.Buffer(make([]byte, 8<<10), 64<<10)
	type metricKey struct{ metric, unit string }
	metrics := map[metricKey]bool{}
	var first, last *time.Time
	batch := make([][]any, 0, 512)
	var ordinal int64
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		_, err := tx.CopyFrom(ctx, pgx.Identifier{"validation", "professional_measurement"}, []string{
			"test_id", "ordinal", "metric", "asset_id", "gpu_uuid", "peer_gpu_uuid", "unit", "diagnostic_status", "measured_at", "document",
		}, pgx.CopyFromRows(batch))
		batch = batch[:0]
		return err
	}
	evaluate, state, err := evaluateProfessionalResultStream(test.Profile, test.TargetIds, *result, func(each func(h.LifecycleProfessionalMeasurement) error) error {
		for scanner.Scan() {
			var item h.LifecycleProfessionalMeasurement
			if err := json.Unmarshal(scanner.Bytes(), &item); err != nil {
				return professionalResultError("The measured artifact contains an invalid structured sample.")
			}
			ordinal++
			if ordinal > *result.MeasurementCount {
				return professionalResultError("The sample count differs from the measured artifact.")
			}
			if err := each(item); err != nil {
				return err
			}
			metrics[metricKey{item.Metric, item.Unit}] = true
			if item.Timestamp != nil {
				if first == nil || item.Timestamp.Before(*first) {
					first = item.Timestamp
				}
				if last == nil || item.Timestamp.After(*last) {
					last = item.Timestamp
				}
			}
			batch = append(batch, []any{test.Id, ordinal, item.Metric, item.AssetId, lowerMeasurementGPU(item.GpuUuid), lowerMeasurementGPU(item.PeerGpuUuid), item.Unit, item.DiagnosticStatus, item.Timestamp, marsh(item)})
			if len(batch) == cap(batch) {
				if err := flush(); err != nil {
					return err
				}
			}
		}
		if err := scanner.Err(); err != nil {
			return err
		}
		if ordinal != *result.MeasurementCount || !strings.EqualFold(hex.EncodeToString(evidenceHash.Sum(nil)), *digest) {
			return professionalResultError("The measured artifact checksum or sample count differs from the receipt.")
		}
		return flush()
	})
	if err != nil {
		return err
	}
	var keys []h.LifecycleProfessionalMetric
	for key := range metrics {
		keys = append(keys, h.LifecycleProfessionalMetric{Metric: key.metric, Unit: key.unit})
	}
	slices.SortFunc(keys, func(a, b h.LifecycleProfessionalMetric) int {
		if order := strings.Compare(a.Metric, b.Metric); order != 0 {
			return order
		}
		return strings.Compare(a.Unit, b.Unit)
	})
	result.MeasurementMetrics = &keys
	result.MeasurementFrom, result.MeasurementUntil = first, last
	if err := s.applyProfessionalEvaluation(ctx, p, test, *result, evaluate, state); err != nil {
		return err
	}
	if err := storeCompletedProfessional(ctx, tx, p, test); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func lowerMeasurementGPU(value *string) any {
	if value == nil {
		return nil
	}
	return strings.ToLower(*value)
}

func (s *Service) applyProfessionalEvaluation(ctx context.Context, p *iam.Principal, test *h.LifecycleProfessionalTest, result h.LifecycleProfessionalResult, checks []h.LifecycleProfessionalEvaluation, state string) error {
	test.Result, test.Evaluations = &result, &checks
	if test.State != "failed" && test.State != "cancelled" {
		test.State = h.LifecycleProfessionalTestState(state)
	}
	if test.State == "passed" && result.Ranks != nil {
		valid, err := s.professionalRankIdentities(ctx, p, *test, *result.Ranks)
		if err != nil {
			return err
		}
		if !valid {
			test.State, test.Message = "insufficient_evidence", pointer("professional_gpu_identity_mismatch")
		}
	}
	return nil
}

func storeCompletedProfessional(ctx context.Context, db interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}, p *iam.Principal, test *h.LifecycleProfessionalTest) error {
	_, err := db.Exec(ctx, "UPDATE validation.professional_test SET document=$5,completed=true WHERE "+qualificationScopeSQL+
		" AND test_id=$4 AND NOT completed", p.TenantID, p.ProjectID, p.DeploymentID, test.Id, marsh(test))
	return err
}
