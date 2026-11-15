package kickoff

import (
	"context"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"net/http"
)

type planningConfirmationKey struct{}

// 确认的是整个已选方案；内部复用原准备、采用与Commit，不让浏览器维持写入链路。
func (s *Service) confirmPlanningImport(parent *http.Request, id uuid.UUID) error {
	r := parent.Clone(context.WithValue(parent.Context(), planningConfirmationKey{}, true))
	r.SetPathValue("importId", id.String())
	var project uuid.UUID
	var dep *uuid.UUID
	var origin, state string
	if e := s.IAM.Pool.QueryRow(r.Context(), `SELECT project_id,deployment_id,origin_mode,state FROM kickoff.import_job WHERE import_id=$1 AND tenant_id=$2`, id, iam.Current(r).TenantID).Scan(&project, &dep, &origin, &state); e != nil {
		return e
	}
	if origin != "interactive_engineering" {
		return iam.Invalid
	}
	if e := s.Projects.CheckEngineeringScope(r.Context(), s.IAM.Pool, iam.Current(r), project, dep, "cmdb.assets.update", true); e != nil {
		return e
	}
	if state == "completed" {
		return nil
	}
	start := func() error {
		r.Header.Set("Idempotency-Key", "planning-confirm:"+id.String()+":"+parent.Header.Get("Idempotency-Key"))
		r.Body = ioBody(marsh(map[string]any{"filters": map[string]any{}}))
		return s.createReviewTask(&planningCapture{}, r)
	}
	var task, worker uuid.UUID
	var taskState string
	var wholeSolution bool
	e := s.IAM.Pool.QueryRow(r.Context(), `SELECT t.task_id,t.worker_job_id,`+reviewTaskStateSQL+`,coalesce((w.payload->>'confirm_commit')::boolean,false) FROM kickoff.review_task t JOIN kickoff.job w ON w.job_id=t.worker_job_id WHERE t.import_id=$1 AND (`+reviewTaskStateSQL+`) IN('preparing','ready','running','frozen','committing') ORDER BY t.created_at DESC LIMIT 1`, id).Scan(&task, &worker, &taskState, &wholeSolution)
	if e == pgx.ErrNoRows {
		return start()
	}
	if e != nil {
		return e
	}
	if !wholeSolution && taskState != "committing" {
		// 旧界面的局部候选选择不代表本次整份方案确认；取消待执行选择，再按全方案准备。
		r.SetPathValue("taskId", task.String())
		r.Header.Set("Idempotency-Key", "planning-confirm:"+task.String()+":replace:"+parent.Header.Get("Idempotency-Key"))
		r.Body = ioBody(marsh(map[string]any{"action": "cancel", "reason": "Replace legacy candidate selection with user-confirmed complete engineering solution"}))
		if e = s.runReviewTask(&planningCapture{}, r); e != nil {
			return e
		}
		return start()
	}
	switch taskState {
	case "ready", "frozen":
		action := "accept"
		if taskState == "frozen" {
			action = "commit"
		}
		r.SetPathValue("taskId", task.String())
		r.Header.Set("Idempotency-Key", "planning-confirm:"+task.String()+":"+action+":"+parent.Header.Get("Idempotency-Key"))
		r.Body = ioBody(marsh(map[string]any{"action": action, "reason": "User confirmed the complete interactive engineering solution"}))
		return s.runReviewTask(&planningCapture{}, r)
	case "preparing", "running":
		_, e = s.IAM.Pool.Exec(r.Context(), `UPDATE kickoff.job SET payload=jsonb_set(payload,'{confirm_commit}','true'::jsonb) WHERE job_id=$1`, worker)
	}
	return e
}
