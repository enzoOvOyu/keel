package kickoff

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	k "keel/services/api/internal/kickoffclient"
	"log/slog"
	"net/http"
	"time"
)

type topologyTaskFacts interface {
	TopologyProjectAssets(context.Context, iam.Principal, uuid.UUID, *uuid.UUID) ([]uuid.UUID, error)
	CaptureTopologyPreparation(context.Context, pgx.Tx, iam.Principal, uuid.UUID, *uuid.UUID, []uuid.UUID, uuid.UUID) (uuid.UUID, error)
}

const preparationTaskJSON = `jsonb_build_object('task_id',t.task_id,'state',CASE WHEN t.stage='complete' THEN 'succeeded' ELSE j.status END,'stage',t.stage,'total',cardinality(t.asset_ids),'processed',t.processed,'cmdb_revision_id',t.cmdb_revision_id,'readiness_id',t.readiness_id,'failure',t.failure,'created_at',t.created_at,'updated_at',t.updated_at)`

func (s *Service) preparationTasks(w http.ResponseWriter, r *http.Request) error {
	if r.PathValue("scenarioKey") != "topology" {
		return iam.Missing
	}
	p, d, e := queryScope(r)
	if e != nil {
		return e
	}
	permission := "kickoff.scenario.read"
	if r.Method == "POST" {
		permission = "kickoff.scenario.prepare"
	}
	if e = s.scope(r, s.IAM.Pool, p, d, permission); e != nil {
		return e
	}
	if r.Method == "GET" {
		return s.page(w, r, `SELECT `+preparationTaskJSON+`,t.task_id::text FROM kickoff.preparation_task t JOIN kickoff.job j ON j.job_id=t.worker_job_id WHERE t.project_id=$1 AND t.tenant_id=$2 AND t.deployment_id IS NOT DISTINCT FROM $3::uuid AND ($4='' OR t.task_id<nullif($4,'')::uuid) ORDER BY t.task_id DESC LIMIT $5`, p, iam.Current(r).TenantID, d)
	}
	var in struct {
		Views []string `json:"view_scope"`
		scenarioInputSelection
		UseCommittedInput bool       `json:"use_committed_input"`
		RefreshReadiness  *uuid.UUID `json:"refresh_readiness_id"`
	}
	if iam.Decode(r, &in) != nil || len(in.Views) == 0 {
		return iam.Invalid
	}
	for _, v := range in.Views {
		switch v {
		case "global", "network_architecture", "physical_cabling", "link_tracing", "rack_detail":
		default:
			return iam.Invalid
		}
	}
	var committedRevision *uuid.UUID
	if in.RefreshReadiness != nil {
		if in.UseCommittedInput || in.ImportID != nil || in.GenerationID != nil {
			return iam.Invalid
		}
	} else if in.UseCommittedInput || in.ImportID != nil || in.GenerationID != nil {
		id, err := s.completedScenarioInput(r, p, d, in.scenarioInputSelection)
		if err != nil {
			return err
		}
		committedRevision = &id
	}
	request := map[string]any{"project_id": p, "deployment_id": d, "views": in.Views, "committed_revision": committedRevision}
	if in.RefreshReadiness != nil {
		request["refresh_readiness_id"] = in.RefreshReadiness
	}
	_, raw, e := s.writeResponse(r, "topology_prepare_task", request, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) {
		if _, e := tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, p.String()+uuidText(d)+":preparation"); e != nil {
			return uuid.Nil, nil, e
		}
		if in.RefreshReadiness != nil {
			current, err := s.loadTopology(r, p, d, tx)
			if err != nil {
				return uuid.Nil, nil, err
			}
			if !sameUUID(in.RefreshReadiness, current.Readiness) || current.CMDB == nil {
				return uuid.Nil, nil, iam.Conflict
			}
			committedRevision = current.CMDB
		}
		var id uuid.UUID
		var raw json.RawMessage
		var activeRevision *uuid.UUID
		e := tx.QueryRow(r.Context(), `SELECT t.task_id,`+preparationTaskJSON+`,t.cmdb_revision_id FROM kickoff.preparation_task t JOIN kickoff.job j ON j.job_id=t.worker_job_id WHERE t.project_id=$1 AND t.tenant_id=$2 AND t.deployment_id IS NOT DISTINCT FROM $3::uuid AND t.stage<>'complete' AND j.status IN('queued','running') ORDER BY t.task_id DESC LIMIT 1`, p, iam.Current(r).TenantID, d).Scan(&id, &raw, &activeRevision)
		if e == nil {
			if in.RefreshReadiness != nil || committedRevision != nil && !sameUUID(committedRevision, activeRevision) {
				return id, nil, &iam.Failure{Status: 409, Code: "SCENARIO_INPUT_TASK_ACTIVE", Message: "另一入库版本正在核算，请待其完成后重试。"}
			}
			return id, raw, nil
		}
		if e != pgx.ErrNoRows {
			return id, nil, e
		}
		id = uuid.Must(uuid.NewV7())
		job := uuid.New()
		payload := marsh(map[string]any{"operation": "topology_preparation", "task_id": id, "refresh_readiness_id": in.RefreshReadiness})
		if _, e = tx.Exec(r.Context(), `INSERT INTO kickoff.job(job_id,tenant_id,project_id,kind,idempotency_key,payload) VALUES($1,$2,$3,'import',$4,$5)`, job, iam.Current(r).TenantID, p, "topology-preparation:"+id.String(), payload); e != nil {
			return id, nil, e
		}
		if _, e = tx.Exec(r.Context(), `INSERT INTO kickoff.preparation_task(task_id,worker_job_id,tenant_id,project_id,deployment_id,actor_id,view_scope,cmdb_revision_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, id, job, iam.Current(r).TenantID, p, d, iam.Current(r).UserID, in.Views, committedRevision); e != nil {
			return id, nil, e
		}
		e = tx.QueryRow(r.Context(), `SELECT `+preparationTaskJSON+` FROM kickoff.preparation_task t JOIN kickoff.job j ON j.job_id=t.worker_job_id WHERE t.task_id=$1`, id).Scan(&raw)
		return id, raw, e
	})
	if e != nil {
		return e
	}
	iam.JSON(w, 202, json.RawMessage(raw))
	return nil
}
func (s *Service) handleTopologyPreparation(ctx context.Context, j jobs.Job) (err error) {
	started := time.Now()
	var input struct {
		Task             uuid.UUID  `json:"task_id"`
		RefreshReadiness *uuid.UUID `json:"refresh_readiness_id"`
	}
	if err = json.Unmarshal(j.Payload, &input); err != nil {
		return err
	}
	var actor uuid.UUID
	var dep *uuid.UUID
	var stage string
	var ids []uuid.UUID
	var views []string
	var processed int
	var revision, scenarioVersion *uuid.UUID
	err = s.IAM.Pool.QueryRow(ctx, `SELECT actor_id,deployment_id,stage,asset_ids,view_scope,processed,cmdb_revision_id,scenario_revision_id FROM kickoff.preparation_task WHERE task_id=$1 AND tenant_id=$2 AND project_id=$3`, input.Task, j.TenantID, j.ProjectID).Scan(&actor, &dep, &stage, &ids, &views, &processed, &revision, &scenarioVersion)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil && !errors.Is(err, jobs.ErrYield) && !errors.Is(err, jobs.ErrLeaseLost) && !errors.Is(ctx.Err(), context.Canceled) {
			slog.Error("topology_preparation_failed", "task_id", input.Task, "stage", stage, "error", err)
			code, message := "PREPARATION_FAILED", "计算失败，请查看服务端关联日志。"
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				code, message = "PREPARATION_TIMEOUT", "差额计算超过执行时限，当前任务会按重试策略继续；失败后可重新计算。"
			}
			var f *iam.Failure
			if errors.As(err, &f) {
				code, message = f.Code, f.Message
			}
			failureCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			defer cancel()
			_, _ = s.IAM.Pool.Exec(failureCtx, `UPDATE kickoff.preparation_task t SET failure=$2,updated_at=now() FROM kickoff.job j WHERE t.task_id=$1 AND j.job_id=t.worker_job_id AND j.lease_token=$3`, input.Task, marsh(map[string]any{"code": code, "message": message, "stage": stage, "request_id": j.ID}), j.Token)
		}
	}()
	p := iam.Principal{UserID: actor, TenantID: &j.TenantID, ProjectID: &j.ProjectID, DeploymentID: dep}
	if err = s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, j.ProjectID, dep, "kickoff.scenario.prepare", true); err != nil {
		return err
	}
	adapter, ok := s.CMDB.(topologyTaskFacts)
	if !ok {
		return iam.Unavailable
	}
	r, _ := http.NewRequestWithContext(iam.WithPrincipal(ctx, &p), http.MethodPost, "http://keel.internal/topology-preparation", nil)
	r.Header.Set("Idempotency-Key", input.Task.String()+":"+stage+":"+fmt.Sprint(processed))
	update := func(sql string, args ...any) error {
		tx, e := s.IAM.Pool.Begin(ctx)
		if e != nil {
			return e
		}
		defer tx.Rollback(ctx)
		if e = fence(ctx, tx, j); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, sql, args...); e != nil {
			return e
		}
		return tx.Commit(ctx)
	}
	switch stage {
	case "scope":
		if revision == nil {
			ids, err = adapter.TopologyProjectAssets(ctx, p, j.ProjectID, dep)
		} else {
			reader, ok := s.CMDB.(interface {
				TopologySnapshotAssets(context.Context, iam.Principal, uuid.UUID, uuid.UUID, *uuid.UUID) ([]uuid.UUID, error)
			})
			if !ok {
				return iam.Unavailable
			}
			ids, err = reader.TopologySnapshotAssets(ctx, p, *revision, j.ProjectID, dep)
		}
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			return &iam.Failure{Status: 422, Code: "NO_PROJECT_ASSETS", Message: "当前项目尚无已入库设备，请先在识别工作区执行入库。"}
		}
		if revision != nil {
			// CMDB already authorized these exact Revision members. Register
			// one scenario version instead of rechecking each page against live assets.
			err = s.bindTopologySnapshot(r, j, input.Task, dep, ids, views, input.RefreshReadiness, adapter)
			break
		}
		err = update(`UPDATE kickoff.preparation_task SET asset_ids=$2,stage='members',failure=NULL,updated_at=now() WHERE task_id=$1`, input.Task, ids)
	case "members":
		v, e := s.loadTopology(r, j.ProjectID, dep, nil)
		if e != nil {
			return e
		}
		r.Header.Set("Idempotency-Key", input.Task.String()+":"+stage+":"+fmt.Sprint(processed)+":"+fmt.Sprint(v.Revision))
		in := topologyPatch{Expected: v.Revision}
		in.Preparation.Key = "topology"
		in.Preparation.Views = views
		end := min(processed+200, len(ids))
		in.Preparation.Assets = ids[processed:end]
		currentSet := map[uuid.UUID]bool{}
		for _, id := range ids {
			currentSet[id] = true
		}
		for _, id := range v.Assets {
			if !currentSet[id] && len(in.Remove) < 200 {
				in.Remove = append(in.Remove, id)
			}
		}
		if len(in.Remove) > 0 {
			end = processed
			in.Preparation.Assets = nil
		}
		_, err = s.saveTopology(r, j.ProjectID, dep, in)
		if err != nil {
			return err
		}
		next := "members"
		if end == len(ids) {
			next = "capture"
		}
		err = update(`UPDATE kickoff.preparation_task SET processed=$2,stage=$3,failure=NULL,updated_at=now() WHERE task_id=$1`, input.Task, end, next)
	case "capture":
		tx, e := s.IAM.Pool.Begin(ctx)
		if e != nil {
			return e
		}
		defer tx.Rollback(ctx)
		if e = fence(ctx, tx, j); e != nil {
			return e
		}
		v, e := s.loadTopology(r, j.ProjectID, dep, tx)
		if e != nil {
			return e
		}
		var id uuid.UUID
		if revision != nil {
			id = *revision
		} else {
			id, e = adapter.CaptureTopologyPreparation(ctx, tx, p, j.ProjectID, dep, ids, v.Version)
			if e != nil {
				return e
			}
		}
		if _, e = tx.Exec(ctx, `UPDATE kickoff.preparation_task SET cmdb_revision_id=$2,scenario_revision_id=$3,stage='calculate',failure=NULL,updated_at=now() WHERE task_id=$1`, input.Task, id, v.Version); e != nil {
			return e
		}
		err = tx.Commit(ctx)
	case "calculate":
		v, e := s.loadTopology(r, j.ProjectID, dep, nil)
		if e != nil {
			return e
		}
		if revision == nil {
			return iam.Invalid
		}
		if scenarioVersion == nil || *scenarioVersion != v.Version {
			return &iam.Failure{Status: 409, Code: "SCENARIO_CHANGED", Message: "计算期间准备范围已变化，请按新范围重新计算。"}
		}
		var raw json.RawMessage
		e = s.IAM.Pool.QueryRow(ctx, `SELECT payload FROM kickoff.scenario_topology_check WHERE scenario_id=$1 AND cmdb_revision_id=$2 AND scenario_revision_id=$3 ORDER BY created_at DESC LIMIT 1`, v.ID, *revision, v.Version).Scan(&raw)
		if e == pgx.ErrNoRows {
			raw, e = s.calculateTopology(r, j.ProjectID, dep, k.KickoffValidateScenario{ExpectedRevision: v.Revision, CmdbRevisionId: *revision})
		}
		if e != nil {
			return e
		}
		var result struct {
			ID uuid.UUID `json:"readiness_id"`
		}
		if e = json.Unmarshal(raw, &result); e != nil {
			return e
		}
		err = update(`UPDATE kickoff.preparation_task SET readiness_id=$2,stage='complete',failure=NULL,updated_at=now() WHERE task_id=$1`, input.Task, result.ID)
	case "complete":
		return nil
	default:
		return iam.Invalid
	}
	if err != nil {
		return err
	}
	slog.Info("kickoff_topology_preparation_stage", "task_id", input.Task, "stage", stage, "queue_ms", j.QueueWaitMS, "elapsed_ms", time.Since(started).Milliseconds())
	return jobs.ErrYield
}

// Bind the draft and worker checkpoint atomically so a retry cannot create a
// second scenario version after the fixed member set was already saved.
func (s *Service) bindTopologySnapshot(r *http.Request, j jobs.Job, task uuid.UUID, dep *uuid.UUID, ids []uuid.UUID, views []string, refresh *uuid.UUID, adapter topologyTaskFacts) error {
	ctx := r.Context()
	tx, err := s.IAM.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = fence(ctx, tx, j); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, j.ProjectID.String()+uuidText(dep)); err != nil {
		return err
	}
	v, err := s.loadTopology(r, j.ProjectID, dep, tx)
	if err != nil {
		return err
	}
	if refresh != nil && !sameUUID(refresh, v.Readiness) {
		return iam.Conflict
	}
	base := v.CMDB
	v.Assets = ids
	if err = storeTopologyDraft(r, tx, j.ProjectID, dep, &v, views); err != nil {
		return err
	}
	var refreshed *uuid.UUID
	if refresh != nil {
		if base == nil {
			return iam.Conflict
		}
		p := *iam.Current(r)
		id, err := adapter.CaptureTopologyPreparation(ctx, tx, p, j.ProjectID, dep, ids, *base)
		if err != nil {
			return err
		}
		refreshed = &id
	}
	if _, err = tx.Exec(ctx, `UPDATE kickoff.preparation_task
 SET asset_ids=$2,processed=cardinality($2::uuid[]),scenario_revision_id=$3,cmdb_revision_id=coalesce($4,cmdb_revision_id),stage='calculate',failure=NULL,updated_at=now()
 WHERE task_id=$1`, task, ids, v.Version, refreshed); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
