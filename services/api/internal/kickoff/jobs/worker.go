// Package jobs 运行已注册的资料、知识、Fabric 和 Provision 工程任务。
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const KindProvisionBoot = "provision_boot"
const KindProvisionBaseline = "provision_baseline"
const KindProvisionImplementation = "provision_implementation"
const KindLifecycleComparison = "lifecycle_comparison"
const KindLifecycleSuite = "lifecycle_suite"

var ErrYield = errors.New("checkpoint completed; continue next file")

var ErrLeaseLost = errors.New("job lease lost or cancelled")

type Job struct {
	ID, TenantID, ProjectID, Token uuid.UUID
	Kind                           string
	Payload, Checkpoint            json.RawMessage
	Attempts, MaxAttempts          int
	QueueWaitMS                    int64
}
type Handler func(context.Context, Job, func(json.RawMessage) error) error
type Worker struct {
	Pool        *pgxpool.Pool
	Logger      *slog.Logger
	Handlers    map[string]Handler
	Concurrency int
	Lease       time.Duration
}

func (w *Worker) Enqueue(ctx context.Context, tenant, project uuid.UUID, kind, key string, payload json.RawMessage) (uuid.UUID, error) {
	return w.enqueue(ctx, w.Pool, tenant, project, kind, key, payload)
}

// EnqueueTx lets an owning module persist its request and queue reference atomically.
func (w *Worker) EnqueueTx(ctx context.Context, tx pgx.Tx, tenant, project uuid.UUID, kind, key string, payload json.RawMessage) (uuid.UUID, error) {
	return w.enqueue(ctx, tx, tenant, project, kind, key, payload)
}
func (w *Worker) enqueue(ctx context.Context, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, tenant, project uuid.UUID, kind, key string, payload json.RawMessage) (uuid.UUID, error) {
	if tenant == uuid.Nil || project == uuid.Nil || key == "" || !json.Valid(payload) {
		return uuid.Nil, errors.New("invalid kickoff job")
	}
	switch kind {
	case "import", "projection", "fabric", KindProvisionBoot, KindProvisionBaseline, KindProvisionImplementation, KindLifecycleComparison, KindLifecycleSuite:
	default:
		return uuid.Nil, errors.New("invalid kickoff job")
	}
	var id uuid.UUID
	err := db.QueryRow(ctx, `INSERT INTO kickoff.job(job_id,tenant_id,project_id,kind,idempotency_key,payload) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(tenant_id,project_id,kind,idempotency_key) DO UPDATE SET idempotency_key=EXCLUDED.idempotency_key WHERE kickoff.job.payload=EXCLUDED.payload RETURNING job_id`, uuid.New(), tenant, project, kind, key, payload).Scan(&id)
	return id, err
}
func (w *Worker) claim(ctx context.Context) (Job, error) {
	kinds := []string{}
	for k := range w.Handlers {
		kinds = append(kinds, k)
	}
	var j Job
	// 准备、提交任务按已可运行的时间排队。分块主动让出后，已等待的项目可取得执行机会。
	// SKIP LOCKED 与令牌共同隔离并发 worker；过期执行者无法再提交 checkpoint 或完成状态。
	err := w.Pool.QueryRow(ctx, `WITH candidate AS (
 SELECT job_id, CASE WHEN status='running' THEN lease_until ELSE available_at END AS eligible_at
 FROM kickoff.job WHERE kind=ANY($1) AND NOT cancel_requested AND attempts<max_attempts AND
 ((status='queued' AND available_at<=now()) OR (status='running' AND lease_until<now())) ORDER BY eligible_at,created_at FOR UPDATE SKIP LOCKED LIMIT 1)
 UPDATE kickoff.job j SET status='running',attempts=attempts+1,lease_token=$2,lease_until=now()+$3*interval '1 millisecond',updated_at=now()
 FROM candidate c WHERE j.job_id=c.job_id RETURNING j.job_id,tenant_id,project_id,kind,payload,checkpoint,attempts,max_attempts,lease_token,
 (extract(epoch FROM now()-c.eligible_at)*1000)::bigint`, kinds, uuid.New(), w.Lease.Milliseconds()).Scan(&j.ID, &j.TenantID, &j.ProjectID, &j.Kind, &j.Payload, &j.Checkpoint, &j.Attempts, &j.MaxAttempts, &j.Token, &j.QueueWaitMS)
	return j, err
}
func (w *Worker) checkpoint(ctx context.Context, j Job, value json.RawMessage) error {
	if !json.Valid(value) {
		return errors.New("invalid checkpoint")
	}
	tag, err := w.Pool.Exec(ctx, `UPDATE kickoff.job SET checkpoint=$3,lease_until=now()+$4*interval '1 millisecond',updated_at=now() WHERE job_id=$1 AND lease_token=$2 AND status='running' AND lease_until>now() AND NOT cancel_requested`, j.ID, j.Token, value, w.Lease.Milliseconds())
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrLeaseLost
	}
	return nil
}
func (w *Worker) finish(ctx context.Context, j Job, runErr error) error {
	if errors.Is(runErr, ErrYield) {
		delay := 0
		if j.Kind == KindLifecycleSuite || j.Kind == KindProvisionBaseline || j.Kind == KindProvisionImplementation {
			delay = 5
		}
		_, err := w.Pool.Exec(ctx, `UPDATE kickoff.job SET status='queued',attempts=0,available_at=now()+$3*interval '1 second',lease_token=NULL,lease_until=NULL,updated_at=now() WHERE job_id=$1 AND lease_token=$2 AND status='running' AND lease_until>now() AND NOT cancel_requested`, j.ID, j.Token, delay)
		return err
	}
	ok := runErr == nil
	_, err := w.Pool.Exec(ctx, `UPDATE kickoff.job SET status=CASE WHEN cancel_requested THEN 'cancelled' WHEN $3 THEN 'succeeded' WHEN attempts>=max_attempts THEN 'failed' ELSE 'queued' END,error_code=CASE WHEN $3 THEN NULL ELSE 'JOB_FAILED' END,available_at=now()+least(60,attempts*attempts)*interval '1 second',lease_token=NULL,lease_until=NULL,updated_at=now() WHERE job_id=$1 AND lease_token=$2 AND status='running' AND lease_until>now()`, j.ID, j.Token, ok)
	return err
}
func (w *Worker) Cancel(ctx context.Context, id, tenant, project uuid.UUID) error {
	return cancelJob(ctx, w.Pool, id, tenant, project)
}

func (w *Worker) CancelTx(ctx context.Context, tx pgx.Tx, id, tenant, project uuid.UUID) error {
	return cancelJob(ctx, tx, id, tenant, project)
}

func cancelJob(ctx context.Context, db interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}, id, tenant, project uuid.UUID) error {
	tag, err := db.Exec(ctx, `UPDATE kickoff.job SET cancel_requested=true,status=CASE WHEN status='queued' THEN 'cancelled' ELSE status END WHERE job_id=$1 AND tenant_id=$2 AND project_id=$3 AND status IN ('queued','running')`, id, tenant, project)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errors.New("job not cancellable")
	}
	return nil
}
func (w *Worker) Run(ctx context.Context) error {
	if w.Concurrency < 1 || w.Concurrency > 8 || w.Lease < time.Second {
		return errors.New("invalid worker bounds")
	}
	for k, h := range w.Handlers {
		if h == nil {
			return errors.New("unsupported job handler")
		}
		switch k {
		case "import", "projection", "knowledge_ingest", "knowledge_pack", "fabric", KindProvisionBoot, KindProvisionBaseline, KindProvisionImplementation, KindLifecycleComparison, KindLifecycleSuite:
		default:
			return errors.New("unsupported job handler")
		}
	}
	if len(w.Handlers) == 0 {
		return nil
	} // Phase 0 没有业务 handler，不消费任务或伪造完成。
	var wg sync.WaitGroup
	for i := 0; i < w.Concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					_, err := w.Pool.Exec(ctx, `WITH stopped AS (
						UPDATE kickoff.job SET status=CASE WHEN cancel_requested THEN 'cancelled' ELSE 'failed' END,lease_token=NULL,lease_until=NULL
						WHERE (status='queued' AND cancel_requested) OR (status='running' AND lease_until<now() AND (attempts>=max_attempts OR cancel_requested))
						RETURNING job_id)
						UPDATE kickoff.planning_run r SET state='failed',error='规划任务已中断，请重新生成 / Generation interrupted; regenerate the plan'
						FROM stopped WHERE r.worker_job_id=stopped.job_id AND r.state IN ('queued','running')`)
					if err != nil {
						w.logDatabaseFailure(ctx, "job_sweep", "JOB_SWEEP_FAILED", err)
					}
					j, err := w.claim(ctx)
					if errors.Is(err, pgx.ErrNoRows) {
						continue
					}
					if err != nil {
						w.logDatabaseFailure(ctx, "job_claim", "JOB_CLAIM_FAILED", err)
						continue
					}
					// handler 必须在 lease 内完成一段工作，并在安全边界保存 checkpoint；不自动延长失控任务。
					runCtx, cancel := context.WithTimeout(ctx, w.Lease)
					err = w.Handlers[j.Kind](runCtx, j, func(v json.RawMessage) error { return w.checkpoint(runCtx, j, v) })
					cancel()
					if finishErr := w.finish(ctx, j, err); finishErr != nil {
						w.logDatabaseFailure(ctx, "job_finish", "JOB_FINISH_FAILED", finishErr, "job_id", j.ID, "project_id", j.ProjectID, "job_kind", j.Kind)
					}
				}
			}
		}()
	}
	wg.Wait()
	return ctx.Err()
}

func (w *Worker) logDatabaseFailure(ctx context.Context, operation, code string, err error, fields ...any) {
	if w.Logger == nil || ctx.Err() != nil {
		return
	}
	fields = append(fields, "module", "kickoff", "operation", operation, "result", "failure", "error_code", code)
	// 仅记录 SQLSTATE，避免连接配置、查询详情或任务内容出现在日志中。
	var postgresError *pgconn.PgError
	if errors.As(err, &postgresError) {
		fields = append(fields, "sqlstate", postgresError.Code)
	}
	w.Logger.WarnContext(ctx, "job_worker_database_error", fields...)
}

// Status exposes queue state without requiring other modules to query queue tables.
func (w *Worker) Status(ctx context.Context, id, tenant, project uuid.UUID) (string, error) {
	var state string
	e := w.Pool.QueryRow(ctx, `SELECT status FROM kickoff.job WHERE job_id=$1 AND tenant_id=$2 AND project_id=$3`, id, tenant, project).Scan(&state)
	return state, e
}
