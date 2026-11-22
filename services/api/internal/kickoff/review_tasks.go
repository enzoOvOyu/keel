package kickoff

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	c "keel/services/api/internal/kickoffclient"
	"net/http"
	"strings"
	"time"
)

type reviewTaskInput struct {
	ModelRevisionID *uuid.UUID `json:"model_revision_id"`
	Action          string     `json:"action"`
	Filters         struct {
		Lane  string `json:"review_lane"`
		State string `json:"review_state"`
		Group string `json:"issue_group_id"`
	} `json:"filters"`
	Items []struct {
		ID       uuid.UUID `json:"candidate_id"`
		Revision int64     `json:"expected_revision"`
	} `json:"items"`
}

// 入库执行者停止后，已确认批次回到可重试冻结态；显式取消批次仍保留取消语义。
const reviewTaskStateSQL = `CASE WHEN t.state='cancelled' THEN 'cancelled' WHEN t.state='committing' AND w.status IN('failed','cancelled') THEN 'frozen' WHEN w.status='cancelled' THEN 'cancelled' WHEN w.status='failed' THEN 'failed' ELSE t.state END`

const reviewTaskBaseJSON = `jsonb_build_object('model_group_id',nullif(w.payload->>'model_group_id',''),'inference_count',t.inference_count,'action',t.action,'task_id',t.task_id,'import_id',t.import_id,'state',` + reviewTaskStateSQL + `,'frozen_at',t.frozen_at,'frozen_by',t.frozen_by,'total',t.total,'prepared',t.prepared,'processed',t.processed,'accepted',t.accepted,'skipped',t.skipped,'ready',t.ready,'model_matched',t.model_matched,'model_unmatched',t.model_unmatched,'error_code',w.error_code,'worker_queued',w.status='queued','created_at',t.created_at,'updated_at',t.updated_at)`

const reviewTaskJSON = reviewTaskBaseJSON + ` || jsonb_build_object('committed',CASE WHEN t.action='match_models' THEN 0 ELSE (SELECT count(*) FROM kickoff.review_task_item i JOIN kickoff.candidate c USING(candidate_id) WHERE i.task_id=t.task_id AND i.state='done' AND i.snapshot IS NOT NULL AND c.committed_at IS NOT NULL) END,'samples',CASE WHEN t.state='ready' THEN coalesce((SELECT jsonb_agg(sample) FROM (SELECT ` + candidateSelectionJSON + ` sample FROM kickoff.review_task_item i JOIN kickoff.candidate c USING(candidate_id)` + reviewEndpointJoin + ` WHERE i.task_id=t.task_id ORDER BY (c.issue_type='NAMING_INFERENCE_CONFIRMATION_REQUIRED') DESC,(c.content->>'entity_type'='device') DESC,c.candidate_id LIMIT 30) x),'[]'::jsonb) ELSE '[]'::jsonb END)`

const reviewTaskByIDSQL = `WITH review_imports AS (
 SELECT import_id FROM kickoff.review_task WHERE task_id=$1 AND state='ready'
), ` + sourceEndpointReviewCTE + ` SELECT ` + reviewTaskJSON + ` FROM kickoff.review_task t JOIN kickoff.job w ON w.job_id=t.worker_job_id WHERE t.task_id=$1`

// 型号组只取任务元信息，不执行采用样例和入库计数的相关子查询。
const modelMatchingTaskJSON = reviewTaskBaseJSON + ` || jsonb_build_object('committed',0,'samples','[]'::jsonb)`

func (s *Service) reviewTasks(w http.ResponseWriter, r *http.Request) error {
	id, _, _, e := s.resource(r, "import_job", "import_id", "importId", "kickoff.import.read")
	if e != nil {
		return e
	}
	category := r.URL.Query().Get("category")
	if category != "" && category != "model_matching" && category != "adoption" {
		return iam.Invalid
	}
	return s.page(w, r, reviewImportCTE+` SELECT `+reviewTaskJSON+`,t.task_id::text FROM kickoff.review_task t JOIN kickoff.job w ON w.job_id=t.worker_job_id WHERE t.import_id=$1 AND ($2='' OR ($2='model_matching' AND t.action='match_models') OR ($2='adoption' AND t.action IS DISTINCT FROM 'match_models')) AND ($3='' OR t.task_id<nullif($3,'')::uuid) ORDER BY t.task_id DESC LIMIT $4`, id, category)
}
func (s *Service) createReviewTask(w http.ResponseWriter, r *http.Request) error {
	var in reviewTaskInput
	if iam.Decode(r, &in) != nil || (in.Action != "" && in.Action != "reject" && in.Action != "match_models") || (in.ModelRevisionID != nil && (in.Action != "match_models" || *in.ModelRevisionID == uuid.Nil)) {
		return iam.Invalid
	}
	id, project, _, e := s.resource(r, "import_job", "import_id", "importId", "kickoff.review.approve")
	if e != nil {
		return e
	}
	_, response, e := s.writeResponse(r, "review_task_create", map[string]any{"import_id": id, "selection": in}, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) {
		task := uuid.Must(uuid.NewV7())
		job := uuid.New()
		if _, _, e := s.lockReview(r, tx, id); e != nil {
			return task, nil, e
		}

		modelGroupID := ""
		if in.Action == "match_models" {
			modelGroupID = in.Filters.Group
		}
		payload := marsh(map[string]any{"import_id": id, "actor_id": iam.Current(r).UserID, "operation": "review_task", "task_id": task, "model_revision_id": in.ModelRevisionID, "model_group_id": modelGroupID, "confirm_commit": r.Context().Value(planningConfirmationKey{}) == true})
		if _, e := tx.Exec(r.Context(), `INSERT INTO kickoff.job(job_id,tenant_id,project_id,kind,idempotency_key,payload) VALUES($1,$2,$3,'import',$4,$5)`, job, iam.Current(r).TenantID, project, "review-prepare:"+task.String(), payload); e != nil {
			return task, nil, e
		}
		if _, e := tx.Exec(r.Context(), `INSERT INTO kickoff.review_task(task_id,import_id,actor_id,worker_job_id) VALUES($1,$2,$3,$4)`, task, id, iam.Current(r).UserID, job); e != nil {
			return task, nil, e
		}
		prefix, filter := recognitionCandidateFilter(in.Filters.Group)
		// Freeze IDs and revisions in PostgreSQL; selection never depends on a mounted browser.
		query := prefix + `INSERT INTO kickoff.review_task_item(task_id,candidate_id,candidate_revision) SELECT $5,c.candidate_id,c.revision` + filter + ` AND c.committed_at IS NULL AND c.review_state NOT IN('rejected','superseded')`
		args := []any{id, in.Filters.State, in.Filters.Group, in.Filters.Lane, task}
		if in.Action == "match_models" {
			query += ` AND c.content->>'entity_type'='device' AND c.review_state IN('suggested','needs_input')`
			reason := "Match published model configurations without adoption or CMDB writes"
			if in.ModelRevisionID != nil {
				reason = "User selected published configuration " + in.ModelRevisionID.String() + " for model group " + in.Filters.Group
			}
			if _, e := tx.Exec(r.Context(), `UPDATE kickoff.review_task SET action='match_models',reason=$2 WHERE task_id=$1`, task, reason); e != nil {
				return task, nil, e
			}
		}
		if len(in.Items) > 0 {
			query += ` AND EXISTS(SELECT 1 FROM jsonb_to_recordset($6::jsonb) AS x(candidate_id uuid,expected_revision bigint) WHERE x.candidate_id=c.candidate_id AND x.expected_revision=c.revision)`
			args = append(args, marsh(in.Items))
		}
		if _, e := tx.Exec(r.Context(), query, args...); e != nil {
			return task, nil, e
		}
		if in.Action == "" {
			if e := addSourceConnectionDependencies(r.Context(), tx, id, task, nil); e != nil {
				return task, nil, e
			}
		}
		// 独立型号组可同时排队；只排斥候选相交的匹配任务。采用/入库仍占用整批资料。
		var active bool
		if e := tx.QueryRow(r.Context(), `SELECT EXISTS(
          SELECT 1 FROM kickoff.review_task t JOIN kickoff.job w ON w.job_id=t.worker_job_id
          WHERE t.import_id=$1 AND t.task_id<>$2 AND (`+reviewTaskStateSQL+`) IN('preparing','ready','running','frozen','committing')
          AND ($3<>'match_models' OR t.action IS DISTINCT FROM 'match_models' OR EXISTS(
            SELECT 1 FROM kickoff.review_task_item old JOIN kickoff.review_task_item selected USING(candidate_id)
            WHERE old.task_id=t.task_id AND selected.task_id=$2)))`, id, task, in.Action).Scan(&active); e != nil {
			return task, nil, e
		}
		if active {
			return task, nil, &iam.Failure{Status: 409, Code: "ADOPTION_IN_PROGRESS", Message: "本次操作与正在执行的任务范围重叠，请等待该任务完成。"}
		}
		if _, e := tx.Exec(r.Context(), `UPDATE kickoff.review_task SET total=(SELECT count(*) FROM kickoff.review_task_item WHERE task_id=$1) WHERE task_id=$1`, task); e != nil {
			return task, nil, e
		}
		if in.Action == "reject" {
			if _, e := tx.Exec(r.Context(), `UPDATE kickoff.review_task_item SET state='prepared' WHERE task_id=$1`, task); e != nil {
				return task, nil, e
			}
			if _, e := tx.Exec(r.Context(), `UPDATE kickoff.review_task SET state='running',action='reject',reason='User explicitly ignored selected source reference records',prepared=total WHERE task_id=$1`, task); e != nil {
				return task, nil, e
			}
		}
		var raw json.RawMessage
		e := tx.QueryRow(r.Context(), reviewTaskByIDSQL, task).Scan(&raw)
		return task, raw, e
	})
	if e != nil {
		return e
	}
	iam.JSON(w, 202, json.RawMessage(response))
	return nil
}
func (s *Service) runReviewTask(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Action string `json:"action"`
		Reason string `json:"reason"`
	}
	if iam.Decode(r, &in) != nil || (in.Action != "accept" && in.Action != "reject" && in.Action != "cancel" && in.Action != "commit" && in.Action != "confirm_inferences") || strings.TrimSpace(in.Reason) == "" {
		return iam.Invalid
	}
	task, e := iam.ID(r, "taskId")
	if e != nil {
		return e
	}
	var importID uuid.UUID
	if e = s.IAM.Pool.QueryRow(r.Context(), `SELECT t.import_id FROM kickoff.review_task t JOIN kickoff.import_job j USING(import_id) WHERE t.task_id=$1 AND j.tenant_id=$2`, task, iam.Current(r).TenantID).Scan(&importID); e != nil {
		return iam.Missing
	}
	r.SetPathValue("importId", importID.String())
	_, project, dep, e := s.resource(r, "import_job", "import_id", "importId", "kickoff.review.approve")
	if e != nil {
		return e
	}
	_, response, e := s.writeResponse(r, "review_task_run", map[string]any{"task_id": task, "input": in}, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) {
		if _, e := tx.Exec(r.Context(), `SELECT w.job_id FROM kickoff.review_task t JOIN kickoff.job w ON w.job_id=t.worker_job_id WHERE t.task_id=$1 FOR UPDATE OF w`, task); e != nil {
			return task, nil, e
		}

		if _, _, e := s.lockReview(r, tx, importID); e != nil {
			return task, nil, e
		}
		var state string
		if e := tx.QueryRow(r.Context(), `SELECT `+reviewTaskStateSQL+` FROM kickoff.review_task t JOIN kickoff.job w ON w.job_id=t.worker_job_id WHERE t.task_id=$1 FOR UPDATE OF t`, task).Scan(&state); e != nil {
			return task, nil, e
		}

		if in.Action == "cancel" {
			if state != "ready" && state != "preparing" && state != "frozen" {
				return task, nil, iam.Conflict
			}
			if _, e := tx.Exec(r.Context(), `UPDATE kickoff.job SET cancel_requested=true,status=CASE WHEN status='queued' THEN 'cancelled' ELSE status END WHERE job_id=(SELECT worker_job_id FROM kickoff.review_task WHERE task_id=$1)`, task); e != nil {
				return task, nil, e
			}
			if _, e := tx.Exec(r.Context(), `UPDATE kickoff.review_task SET state='cancelled',updated_at=now() WHERE task_id=$1`, task); e != nil {
				return task, nil, e
			}
			var raw json.RawMessage
			e := tx.QueryRow(r.Context(), reviewTaskByIDSQL, task).Scan(&raw)
			return task, raw, e
		}
		var other bool
		if e := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM kickoff.review_task t JOIN kickoff.job w ON w.job_id=t.worker_job_id WHERE t.import_id=$1 AND t.task_id<>$2 AND (`+reviewTaskStateSQL+`) IN('preparing','ready','running','frozen','committing'))`, importID, task).Scan(&other); e != nil {
			return task, nil, e
		}
		if other {
			return task, nil, &iam.Failure{Status: 409, Code: "ADOPTION_IN_PROGRESS", Message: "当前导入已有采用操作，请等待完成或取消待确认的选择。"}
		}
		if in.Action == "commit" {
			if e := s.scope(r, tx, project, dep, "cmdb.assets.update"); e != nil {
				return task, nil, e
			}
		}
		if in.Action == "commit" {
			if state != "frozen" {
				return task, nil, iam.Conflict
			}
			var changed bool
			if e := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM kickoff.review_task_item i JOIN kickoff.candidate c USING(candidate_id) WHERE i.task_id=$1 AND i.state='done' AND (i.snapshot IS NULL OR (c.committed_at IS NULL AND c.revision<>i.candidate_revision)))`, task).Scan(&changed); e != nil {
				return task, nil, e
			}
			if changed {
				return task, nil, &iam.Failure{Status: 409, Code: "FROZEN_BATCH_CHANGED", Message: "冻结后的候选已变化，请取消此批次并重新确认变更。"}
			}
			if _, e := tx.Exec(r.Context(), `UPDATE kickoff.review_task SET actor_id=$2 WHERE task_id=$1`, task, iam.Current(r).UserID); e != nil {
				return task, nil, e
			}
			if _, e := s.queueTaskCommit(r, tx, task, importID, project, dep, true); e != nil {
				return task, nil, e
			}
			var raw json.RawMessage
			e := tx.QueryRow(r.Context(), reviewTaskByIDSQL, task).Scan(&raw)
			return task, raw, e
		}
		if state != "ready" {
			return task, nil, iam.Conflict
		}
		job := uuid.New()
		payload := marsh(map[string]any{"import_id": importID, "actor_id": iam.Current(r).UserID, "operation": "review_task", "task_id": task, "confirm_commit": r.Context().Value(planningConfirmationKey{}) == true})
		if _, e := tx.Exec(r.Context(), `INSERT INTO kickoff.job(job_id,tenant_id,project_id,kind,idempotency_key,payload) VALUES($1,$2,$3,'import',$4,$5)`, job, iam.Current(r).TenantID, project, "review-run:"+task.String()+":"+in.Action, payload); e != nil {
			return task, nil, e
		}
		if _, e := tx.Exec(r.Context(), `UPDATE kickoff.review_task SET state='running',processed=0,action=$2,reason=$3,actor_id=$4,worker_job_id=$5,updated_at=now() WHERE task_id=$1`, task, in.Action, in.Reason, iam.Current(r).UserID, job); e != nil {
			return task, nil, e
		}
		var raw json.RawMessage
		e := tx.QueryRow(r.Context(), reviewTaskByIDSQL, task).Scan(&raw)
		return task, raw, e
	})
	if e != nil {
		return e
	}
	iam.JSON(w, 202, json.RawMessage(response))
	return nil
}
func (s *Service) handleReviewTask(ctx context.Context, j jobs.Job) error {
	// Work in checkpointed transactions inside the existing bounded import worker.
	until := time.Now().Add(15 * time.Second)
	for time.Now().Before(until) {
		done, e := s.reviewTaskBatch(ctx, j)
		if e != nil {
			return e
		}
		if done {
			return nil
		}
	}
	return jobs.ErrYield
}
func (s *Service) reviewTaskBatch(ctx context.Context, j jobs.Job) (bool, error) {
	var in struct {
		ImportID        uuid.UUID  `json:"import_id"`
		TaskID          uuid.UUID  `json:"task_id"`
		ActorID         uuid.UUID  `json:"actor_id"`
		ModelRevisionID *uuid.UUID `json:"model_revision_id"`
		ConfirmCommit   bool       `json:"confirm_commit"`
	}
	if e := json.Unmarshal(j.Payload, &in); e != nil {
		return false, e
	}
	tx, e := s.IAM.Pool.Begin(ctx)
	if e != nil {
		return false, e
	}
	defer tx.Rollback(ctx)
	if e = fence(ctx, tx, j); e != nil {
		return false, e
	}
	// 重映射只作废批次、不反向锁执行者；旧执行者在下一安全边界自行退出。
	var cancelled bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM kickoff.review_task WHERE task_id=$1 AND worker_job_id=$2 AND state='cancelled')`, in.TaskID, j.ID).Scan(&cancelled); e != nil {
		return false, e
	}
	if cancelled {
		return true, tx.Commit(ctx)
	}
	p := &iam.Principal{UserID: in.ActorID, TenantID: &j.TenantID}
	r, _ := http.NewRequestWithContext(iam.WithPrincipal(ctx, p), http.MethodPost, "http://keel.internal/review-task", nil)
	if _, _, e = s.lockReview(r, tx, in.ImportID); e != nil {
		return false, e
	}
	var state, action, reason string
	var dep *uuid.UUID
	if e = tx.QueryRow(ctx, `SELECT t.state,coalesce(t.action,''),t.reason,j.deployment_id FROM kickoff.review_task t JOIN kickoff.import_job j USING(import_id) WHERE t.task_id=$1 AND t.worker_job_id=$2 AND j.tenant_id=$3 AND j.project_id=$4 FOR UPDATE OF t`, in.TaskID, j.ID, j.TenantID, j.ProjectID).Scan(&state, &action, &reason, &dep); e != nil {
		return false, e
	}
	if state == "ready" || state == "succeeded" || state == "cancelled" || state == "committing" || state == "frozen" {
		return true, tx.Commit(ctx)
	}
	itemState := "pending"
	if state == "running" {
		itemState = "prepared"
	}
	rows, e := tx.Query(ctx, `SELECT candidate_id,candidate_revision FROM kickoff.review_task_item WHERE task_id=$1 AND state=$2 ORDER BY candidate_id LIMIT 200`, in.TaskID, itemState)
	if e != nil {
		return false, e
	}
	ids := []uuid.UUID{}
	expected := map[uuid.UUID]int64{}
	for rows.Next() {
		var id uuid.UUID
		var rev int64
		if e = rows.Scan(&id, &rev); e != nil {
			rows.Close()
			return false, e
		}
		ids = append(ids, id)
		expected[id] = rev
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return false, e
	}
	if len(ids) == 0 {

		next := "ready"
		if action == "match_models" {
			next = "succeeded"
		}
		if state == "running" {
			next = "succeeded"
			if action == "accept" {
				next = "frozen"
			}
			if action == "confirm_inferences" {
				next = "ready"
				if _, e = tx.Exec(ctx, `UPDATE kickoff.review_task_item SET state='prepared' WHERE task_id=$1 AND state='done'`, in.TaskID); e != nil {
					return false, e
				}
			}
		}
		_, e = tx.Exec(ctx, `UPDATE kickoff.review_task SET state=$2,frozen_at=CASE WHEN $2='frozen' THEN now() ELSE frozen_at END,frozen_by=CASE WHEN $2='frozen' THEN actor_id ELSE frozen_by END,updated_at=now() WHERE task_id=$1`, in.TaskID, next)
		if e != nil {
			return false, e
		}
		if action == "reject" && next == "succeeded" {
			if e = s.settleImport(ctx, tx, in.ImportID, false); e != nil {
				return false, e
			}
		}
		if in.ConfirmCommit {
			if next == "ready" {
				// 用户已确认整个工程方案，内部准备完成后继续原采用阶段。
				_, e = tx.Exec(ctx, `UPDATE kickoff.review_task SET state='running',action='accept',processed=0,reason='User confirmed the complete interactive engineering solution' WHERE task_id=$1`, in.TaskID)
				if e != nil {
					return false, e
				}
				return false, tx.Commit(ctx)
			}
			if next == "frozen" {
				if _, e = s.queueTaskCommit(r, tx, in.TaskID, in.ImportID, j.ProjectID, dep, true); e != nil {
					return false, e
				}
			}
		}
		return true, tx.Commit(ctx)
	}
	rows, e = tx.Query(ctx, `SELECT `+reviewColumns+` FROM kickoff.candidate WHERE import_id=$1 AND candidate_id=ANY($2::uuid[]) ORDER BY candidate_id FOR UPDATE`, in.ImportID, ids)
	if e != nil {
		return false, e
	}
	vs := []reviewCandidate{}
	skipped := 0
	for rows.Next() {
		v, err := scanReview(rows)
		if err != nil {
			rows.Close()
			return false, err
		}
		if v.Revision != expected[v.ID] || v.Committed || v.State == "rejected" || v.State == "superseded" {
			skipped++
			continue
		}
		vs = append(vs, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return false, e
	}
	// Mark every selected member first; valid members below advance to prepared/done atomically.
	if _, e = tx.Exec(ctx, `UPDATE kickoff.review_task_item SET state='skipped' WHERE task_id=$1 AND candidate_id=ANY($2::uuid[])`, in.TaskID, ids); e != nil {
		return false, e
	}
	ready, matched, unmatched, accepted := 0, 0, 0, 0
	inferenceCount, confirmed := 0, 0
	if state == "preparing" {
		fresh := []reviewCandidate{}
		positions := []int{}
		for i, v := range vs {
			if v.State != "accepted" {
				if in.ModelRevisionID != nil {
					resolution := map[string]any{}
					for k, value := range v.Resolution {
						resolution[k] = value
					}
					resolution["model_revision_id"] = in.ModelRevisionID.String()
					v.Resolution = resolution
				}
				fresh = append(fresh, v)
				positions = append(positions, i)
			}
		}
		if len(fresh) > 0 {
			if e = s.resolveCandidates(ctx, *p, j.ProjectID, dep, fresh); e != nil {
				return false, e
			}
		}
		for i, pos := range positions {
			if in.ModelRevisionID != nil && !hasModelChoice(fresh[i], *in.ModelRevisionID) {
				return false, failure("MODEL_CONFIGURATION_INCOMPATIBLE")
			}
			vs[pos] = fresh[i]
		}
	}
	confirmedIDs := map[uuid.UUID]bool{}
	if state == "running" && action == "confirm_inferences" {
		fresh := []reviewCandidate{}
		positions := []int{}
		for i := range vs {
			if vs[i].State != "accepted" && pendingNamingInference(vs[i]) {
				confirmNamingInference(&vs[i])
				confirmed++
				confirmedIDs[vs[i].ID] = true
				positions = append(positions, i)
				fresh = append(fresh, vs[i])
			}
		}
		if len(fresh) > 0 {
			if e = s.resolveCandidates(ctx, *p, j.ProjectID, dep, fresh); e != nil {
				return false, e
			}
		}
		for i, pos := range positions {
			vs[pos] = fresh[i]
		}
	}

	for _, v := range vs {
		next := "done"
		if state == "preparing" {
			if pendingNamingInference(v) {
				inferenceCount++
			}
			if v.State != "accepted" {
				if e = saveResolution(ctx, tx, v); e != nil {
					return false, e
				}
				if in.ModelRevisionID != nil {
					decision, err := recordDecision(r, tx, v, "correct", reason)
					if err != nil {
						return false, err
					}
					_, e = tx.Exec(ctx, `UPDATE kickoff.candidate SET resolution=$2,decision_id=$3,semantic_suggestion=NULL,revision=revision+1 WHERE candidate_id=$1`, v.ID, marsh(v.Resolution), decision)
				} else {
					_, e = tx.Exec(ctx, `UPDATE kickoff.candidate SET revision=revision+1 WHERE candidate_id=$1`, v.ID)
				}
				if e != nil {
					return false, e
				}
				v.Revision++
			}
			next = "prepared"
			if adoptableCandidate(v) {
				ready++
			}
			if effectiveModel(v) != nil {
				matched++
			} else if textField(v.Content, "entity_type") == "device" {
				unmatched++
			}
		} else if action == "confirm_inferences" {
			if confirmedIDs[v.ID] {
				if e = saveResolution(ctx, tx, v); e != nil {
					return false, e
				}
				if _, e = recordDecision(r, tx, v, "correct", reason); e != nil {
					return false, e
				}
				if _, e = tx.Exec(ctx, `UPDATE kickoff.candidate SET content=$2,resolution=$3,revision=revision+1 WHERE candidate_id=$1`, v.ID, marsh(v.Content), marsh(v.Resolution)); e != nil {
					return false, e
				}
				v.Revision++
				if adoptableCandidate(v) {
					ready++
				}
			}
		} else if v.State == "accepted" && action == "accept" {
			accepted++
		} else if action == "reject" || adoptableCandidate(v) {
			decision, err := recordDecision(r, tx, v, action, reason)
			if err != nil {
				return false, err
			}
			reviewState := "accepted"
			if action == "reject" {
				reviewState = "rejected"
			} else {
				accepted++
			}
			if _, e = tx.Exec(ctx, `UPDATE kickoff.candidate SET review_state=$2,decision_id=$3,revision=revision+1 WHERE candidate_id=$1`, v.ID, reviewState, decision); e != nil {
				return false, e
			}
			v.Revision++
		} else {
			next = "skipped"
			skipped++
		}
		if _, e = tx.Exec(ctx, `UPDATE kickoff.review_task_item SET state=$3,candidate_revision=$4,snapshot=CASE WHEN $3='done' AND $5='accept' THEN coalesce(snapshot,(SELECT jsonb_build_object('snapshot_version','1','candidate_revision',c.revision,'candidate_id',c.candidate_id,'import_id',c.import_id,'source_document_id',c.source_document_id,'source_checksum',(SELECT checksum FROM kickoff.source_document WHERE source_document_id=c.source_document_id),'content',c.content,'resolution',c.resolution,'diff',c.diff,'model_revision_id',c.model_revision_id,'target_ci_id',c.target_ci_id,'target_revision',c.target_revision,'model_enrichment',c.model_enrichment,'identity_plan',c.identity_plan,'domain_plan',c.domain_plan,'decision_id',c.decision_id) FROM kickoff.candidate c WHERE c.candidate_id=$2)) ELSE snapshot END WHERE task_id=$1 AND candidate_id=$2`, in.TaskID, v.ID, next, v.Revision, action); e != nil {
			return false, e
		}
	}
	if _, e = tx.Exec(ctx, `UPDATE kickoff.import_job SET review_revision=review_revision+1,revision=revision+1,updated_at=now() WHERE import_id=$1`, in.ImportID); e != nil {
		return false, e
	}
	if state == "preparing" {
		if action == "" {
			if e = addSourceConnectionDependencies(ctx, tx, in.ImportID, in.TaskID, ids); e != nil {
				return false, e
			}
		}
		_, e = tx.Exec(ctx, `UPDATE kickoff.review_task SET prepared=prepared+$2,processed=CASE WHEN action='match_models' THEN processed+$2 ELSE processed END,ready=ready+$3,model_matched=model_matched+$4,model_unmatched=model_unmatched+$5,skipped=skipped+$6,inference_count=inference_count+$7,updated_at=now() WHERE task_id=$1`, in.TaskID, len(ids), ready, matched, unmatched, skipped, inferenceCount)
	} else {
		_, e = tx.Exec(ctx, `UPDATE kickoff.review_task SET processed=processed+$2,accepted=accepted+$3,skipped=skipped+$4,ready=ready+$5,inference_count=greatest(0,inference_count-$6),updated_at=now() WHERE task_id=$1`, in.TaskID, len(ids), accepted, skipped, ready, confirmed)
	}
	if e != nil {
		return false, e
	}
	return false, tx.Commit(ctx)
}

func (s *Service) queueTaskCommit(r *http.Request, tx pgx.Tx, task, id, project uuid.UUID, dep *uuid.UUID, retry ...bool) (bool, error) {
	states := []string{"pending"}
	if len(retry) > 0 && retry[0] {
		states = append(states, "failed")
	}
	// 先对已冻结成员按依赖分组，再一次核对同窗口的未选候选。
	rows, e := tx.Query(r.Context(), `WITH frozen AS MATERIALIZED (
 SELECT candidate_id FROM kickoff.review_task_item WHERE task_id=$2 AND state='done'
), groups AS MATERIALIZED (
 SELECT k.chunk_id,k.row_start,min(`+commitCandidatePrioritySQL+`) AS priority,count(*) AS selected_count
 FROM frozen f JOIN kickoff.candidate c USING(candidate_id) JOIN kickoff.chunk_run k USING(chunk_id)
 WHERE c.import_id=$1 AND k.import_id=$1 AND k.commit_state=ANY($3::text[])
 AND c.review_state='accepted' AND c.committed_at IS NULL
 GROUP BY k.chunk_id
 ORDER BY priority,k.row_start,k.chunk_id LIMIT 200
), mixed AS (
 SELECT DISTINCT c.chunk_id FROM groups g JOIN kickoff.candidate c USING(chunk_id)
 WHERE c.import_id=$1 AND c.committed_at IS NULL AND c.review_state NOT IN('rejected','superseded')
 AND NOT EXISTS(SELECT 1 FROM frozen f WHERE f.candidate_id=c.candidate_id)
)
SELECT g.chunk_id,m.chunk_id IS NOT NULL,g.selected_count FROM groups g LEFT JOIN mixed m USING(chunk_id)
ORDER BY g.priority,g.row_start,g.chunk_id`, id, task, states)
	if e != nil {
		return false, e
	}
	ids := []uuid.UUID{}
	type chunkSplit struct {
		Origin   uuid.UUID `json:"origin"`
		Selected uuid.UUID `json:"selected"`
		RowCount int64     `json:"row_count"`
	}
	var split []chunkSplit
	for rows.Next() {
		var origin uuid.UUID
		var mixed bool
		var rowCount int64
		if e = rows.Scan(&origin, &mixed, &rowCount); e != nil {
			rows.Close()
			return false, e
		}
		selected := origin
		if mixed {
			selected = uuid.NewSHA1(task, []byte("commit-scope:"+origin.String()))
			split = append(split, chunkSplit{Origin: origin, Selected: selected, RowCount: rowCount})
		}
		ids = append(ids, selected)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return false, e
	}
	// 执行组只包含本次已冻结成员；拆组和排队同事务，未选记录留在原组继续采用。
	if len(split) > 0 {
		mapping := marsh(split)
		if _, e = tx.Exec(r.Context(), `INSERT INTO kickoff.chunk_run(chunk_id,import_id,source_document_id,section_id,stage,state,normalization_revision,row_start,row_count)
 SELECT x.selected,k.import_id,k.source_document_id,k.section_id,'commit','succeeded','task:'||$2::uuid::text||':'||k.chunk_id::text,k.row_start,x.row_count
 FROM jsonb_to_recordset($1::jsonb) x(origin uuid,selected uuid,row_count int) JOIN kickoff.chunk_run k ON k.chunk_id=x.origin`, mapping, task); e != nil {
			return false, e
		}
		if _, e = tx.Exec(r.Context(), `UPDATE kickoff.candidate c SET chunk_id=x.selected
 FROM jsonb_to_recordset($1::jsonb) x(origin uuid,selected uuid),kickoff.review_task_item i
 WHERE c.import_id=$3 AND c.chunk_id=x.origin AND c.review_state='accepted' AND c.committed_at IS NULL
 AND i.task_id=$2 AND i.candidate_id=c.candidate_id AND i.state='done'`, mapping, task, id); e != nil {
			return false, e
		}
		if _, e = tx.Exec(r.Context(), `WITH origins AS (
 SELECT origin FROM jsonb_to_recordset($1::jsonb) x(origin uuid)
), counts AS (
 SELECT c.chunk_id,count(*) AS remaining FROM kickoff.candidate c JOIN origins o ON o.origin=c.chunk_id
 WHERE c.import_id=$2 AND c.review_state<>'superseded' GROUP BY c.chunk_id
)
 UPDATE kickoff.chunk_run k SET row_count=coalesce(n.remaining,0)
 FROM origins o LEFT JOIN counts n ON n.chunk_id=o.origin WHERE k.chunk_id=o.origin`, mapping, id); e != nil {
			return false, e
		}
	}

	if len(ids) == 0 {
		var remaining int
		if e = tx.QueryRow(r.Context(), `SELECT count(*) FROM kickoff.review_task_item i JOIN kickoff.candidate c USING(candidate_id) WHERE i.task_id=$1 AND i.state='done' AND c.review_state='accepted' AND c.committed_at IS NULL`, task).Scan(&remaining); e != nil {
			return false, e
		}
		state := "succeeded"
		if remaining > 0 {
			state = "frozen"
		}
		_, e = tx.Exec(r.Context(), `UPDATE kickoff.review_task SET state=$2,updated_at=now() WHERE task_id=$1`, task, state)
		return false, e
	}
	var in c.KickoffCommit
	in.ChunkIds = ids
	if e = tx.QueryRow(r.Context(), `SELECT revision,review_revision,(versions->>'base_cmdb_revision_id')::uuid FROM kickoff.import_job WHERE import_id=$1`, id).Scan(&in.ExpectedRevision, &in.ReviewRevision, &in.BaseCmdbRevisionId); e != nil {
		return false, e
	}
	if r.Header.Get("Idempotency-Key") == "" {
		r.Header.Set("Idempotency-Key", task.String()+":"+uuid.NewString())
	}
	if _, _, e = s.queueCommit(r, tx, id, project, dep, in); e != nil {
		return false, e
	}
	_, e = tx.Exec(r.Context(), `UPDATE kickoff.review_task SET state='committing',worker_job_id=(SELECT worker_job_id FROM kickoff.import_job WHERE import_id=$2),updated_at=now() WHERE task_id=$1`, task, id)
	return true, e
}

func (s *Service) reviewIdle(r *http.Request, tx pgx.Tx, id uuid.UUID) error {
	var busy bool
	if e := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM kickoff.review_task t JOIN kickoff.job w ON w.job_id=t.worker_job_id WHERE t.import_id=$1 AND (`+reviewTaskStateSQL+`) IN('preparing','ready','running','frozen','committing'))`, id).Scan(&busy); e != nil {
		return e
	}
	if busy {
		return &iam.Failure{Status: 409, Code: "ADOPTION_IN_PROGRESS", Message: "当前导入正在采用，请等待完成或取消待确认的选择。"}
	}
	return nil
}

func adoptableCandidate(v reviewCandidate) bool {
	if v.State == "suggested" || v.State == "accepted" {
		return true
	}
	if planningDependency(v) {
		return true
	}
	if v.Generation == nil || textField(v.Content, "entity_type") != "physical_connection" || v.Issue != "CONNECTION_ENDPOINTS_REQUIRED" || len(candidateEvidence(v)) == 0 {
		return false
	}
	a := attributes(v)
	x, y := textField(a, "endpoint_a"), textField(a, "endpoint_b")
	if x == "" || y == "" || x == y {
		return false
	}
	for _, rule := range v.Rules {
		if rule["rule_id"] != "CONNECTION_ENDPOINTS_REQUIRED" {
			return false
		}
	}
	return true
}

// These are deterministic staged intents waiting for an earlier write wave,
// not unresolved source identities. A real ambiguity or extra rule still stays for review.
func planningDependency(v reviewCandidate) bool {
	if len(candidateEvidence(v)) == 0 || v.State != "needs_input" {
		return false
	}
	a := attributes(v)
	kind := textField(v.Content, "entity_type")
	sourceAssembly := kind == "asset_assembly" && a["source_nvl72_assembly"] == true
	face := textField(a, "mounting_face")
	sourcePlacement := kind == "rack_placement" && (face == "front" || face == "rear" || face == "both")
	if v.Generation == nil && !sourceAssembly && !sourcePlacement && (kind != "interface" || textField(a, "interface_kind") == "" || textField(a, "network_purpose") == "") {
		return false
	}
	expected := ""
	if kind == "asset_assembly" && textField(a, "display_name") != "" && textField(a, "parent_asset_name") != "" {
		expected = "ASSEMBLY_IDENTITIES_REQUIRED"
	}
	if textField(a, "display_name") != "" && (kind == "port" && textField(a, "port_name") != "" || kind == "interface" && textField(a, "interface_name") != "") {
		expected = "ENDPOINT_OWNER_REQUIRED"
	}
	if kind == "interface" && v.Issue == "INTERFACE_PORT_DEPENDENCY" && textField(a, "display_name") != "" && textField(a, "port_name") != "" && textField(a, "interface_name") != "" {
		expected = "INTERFACE_PORT_DEPENDENCY"
	}
	if kind == "rack_placement" && textField(a, "display_name") != "" && (textField(a, "rack_name") != "" || idField(a, "rack_id") != nil) && a["u_start"] != nil && a["u_height"] != nil {
		expected = "PLACEMENT_IDENTITIES_REQUIRED"
	}
	if expected == "" || v.Issue != expected {
		return false
	}
	for _, rule := range v.Rules {
		if rule["rule_id"] != expected {
			return false
		}
	}
	return true
}
