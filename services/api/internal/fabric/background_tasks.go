package fabric

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
)

func (s *Service) registerBackgroundTasks(m *http.ServeMux) {
	s.IAM.Route(m, "POST /api/v1/fabric/background-tasks", "", s.createBackgroundTask)
	s.IAM.Route(m, "GET /api/v1/fabric/background-tasks/{task_id}", "", s.getBackgroundTask)
	s.IAM.Route(m, "GET /api/v1/fabric/task-records", "", s.listTaskRecords)
}

const backgroundRecordSQL = `jsonb_build_object('task_id',task_id,'kind',kind,'title',CASE kind WHEN 'plan_generation' THEN '网络规划核查' WHEN 'device_review' THEN '实施设备工程核查' WHEN 'configuration_commands' THEN 'AI命令建议' ELSE '交换机配置生成' END,'state',state,'target_count',target_count,'workspace_revision',workspace_revision,'created_at',created_at,'updated_at',updated_at)||CASE WHEN message IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('message',message)END`

func (s *Service) backgroundTask(ctx context.Context, p iam.Principal, id uuid.UUID) (out f.FabricBackgroundTask, e error) {
	var raw, result, request []byte
	var job uuid.UUID
	e = s.IAM.Pool.QueryRow(ctx, `SELECT `+backgroundRecordSQL+`,result,job_id,request FROM fabric.background_task WHERE tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid AND task_id=$4`, p.TenantID, p.ProjectID, p.DeploymentID, id).Scan(&raw, &result, &job, &request)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, iam.Missing
	}
	if e != nil {
		return
	}
	if e = json.Unmarshal(raw, &out); e != nil {
		return
	}
	if (out.State == "queued" || out.State == "running") && s.Worker != nil {
		state, err := s.Worker.Status(ctx, job, *p.TenantID, *p.ProjectID)
		if err != nil {
			return out, err
		}
		if state == "failed" || state == "cancelled" {
			out.State = "failed"
			msg := "后台处理被中断，请重新发起核查"
			out.Message = &msg
			_, e = s.IAM.Pool.Exec(ctx, `UPDATE fabric.background_task SET state='failed',message=$2,updated_at=now()WHERE task_id=$1 AND state IN('queued','running')`, id, msg)
			if e != nil {
				return
			}
		}
	}
	var input f.FabricBackgroundTaskRequest
	if e = json.Unmarshal(request, &input); e != nil {
		return
	}
	out.Request = &input
	if len(result) > 0 && string(result) != "null" {
		switch string(out.Kind) {
		case "plan_generation":
			var v f.FabricPlanCandidate
			e = json.Unmarshal(result, &v)
			out.PlanningResult = &v
		case "device_review":
			var v f.FabricAssistantResponse
			e = json.Unmarshal(result, &v)
			out.PreparationResult = &v
		case "configuration_commands":
			var v f.FabricCommandSuggestion
			e = json.Unmarshal(result, &v)
			out.CommandSuggestion = &v
		case "configuration_preview":
			if input.ConfigurationPlan != nil {
				var v f.FabricConfigurationPlanResult
				e = json.Unmarshal(result, &v)
				out.ConfigurationResult = &v
				out.ChangesetId = v.ChangesetId
			} else {
				var v f.FabricChangeSet
				e = json.Unmarshal(result, &v)
				out.ChangesetId = &v.ChangesetId
			}
		}
	}
	return
}
func (s *Service) getBackgroundTask(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.read", false); e != nil {
		return e
	}
	id, e := iam.ID(r, "task_id")
	if e != nil {
		return e
	}
	out, e := s.backgroundTask(r.Context(), *iam.Current(r), id)
	if e != nil {
		return e
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) createBackgroundTask(w http.ResponseWriter, r *http.Request) error {
	var in f.FabricBackgroundTaskRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<20))
	decoder.DisallowUnknownFields()
	if e := decoder.Decode(&in); e != nil {
		return e
	}
	count := 0
	revision := int64(0)
	permission := "fabric.blueprint.write"
	n := 0
	if in.Planning != nil {
		n++
	}
	if in.Preparation != nil {
		n++
	}
	if in.Configuration != nil {
		n++
	}
	if in.ConfigurationPlan != nil {
		n++
	}
	if in.CommandAssistance != nil {
		n++
	}
	if n != 1 || in.RequestId == uuid.Nil {
		return iam.Invalid
	}
	switch string(in.Kind) {
	case "plan_generation":
		if in.Planning == nil || len(in.Planning.TargetAssetIds) == 0 {
			return iam.Invalid
		}
		count = len(in.Planning.TargetAssetIds)
		revision = in.Planning.WorkspaceRevision
	case "device_review":
		if in.Preparation == nil || in.Preparation.Mode != "preparation" || in.Preparation.ExpectedWorkspaceRevision == nil {
			return iam.Invalid
		}
		revision = *in.Preparation.ExpectedWorkspaceRevision
		count = len(in.Preparation.AssetIds)
	case "configuration_preview":
		permission = "fabric.configure"
		if in.ConfigurationPlan != nil {
			revision = in.ConfigurationPlan.WorkspaceRevision
			if len(in.ConfigurationPlan.Domains) == 0 || len(in.ConfigurationPlan.Domains) > 4 || in.ConfigurationPlan.PlanRevision < 1 {
				return iam.Invalid
			}
		} else if in.Configuration != nil {
			revision = int64(in.Configuration.WorkspaceRevision)
			count = len(in.Configuration.Targets)
		} else {
			return iam.Invalid
		}
	case "configuration_commands":
		if in.CommandAssistance == nil {
			return iam.Invalid
		}
		permission = "fabric.configure"
		count = 1
		change, e := s.changeSetSummary(r.Context(), *iam.Current(r), in.CommandAssistance.ChangesetId)
		if e != nil {
			return e
		}
		revision = int64(change.WorkspaceRevision)

	default:
		return iam.Invalid
	}
	if _, e := s.scope(r, permission, true); e != nil {
		return e
	}
	if s.Worker == nil {
		return iam.Unavailable
	}
	p := *iam.Current(r)
	var existing uuid.UUID
	var same bool
	e := s.IAM.Pool.QueryRow(r.Context(), `SELECT task_id,request=$4::jsonb FROM fabric.background_task WHERE project_id=$1 AND actor_id=$2 AND request_id=$3 AND deployment_id IS NOT DISTINCT FROM $5::uuid`, p.ProjectID, p.UserID, in.RequestId, jsonBytes(in), p.DeploymentID).Scan(&existing, &same)
	if e == nil {
		if !same {
			return iam.Conflict
		}
		v, e := s.backgroundTask(r.Context(), p, existing)
		if e != nil {
			return e
		}
		iam.JSON(w, 202, v)
		return nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	workspace, e := s.workspace(r.Context(), p)
	if e != nil {
		return e
	}
	if workspace.Revision != revision {
		return iam.Conflict
	}
	if in.ConfigurationPlan != nil {
		plan, err := s.plan(r.Context(), workspace)
		if err != nil {
			return err
		}
		if plan.Revision != in.ConfigurationPlan.PlanRevision {
			return iam.Conflict
		}
		if plan.Implementation == nil {
			return taskError("CONFIGURATION_PLAN_REQUIRED", "请先确认网络规划，再生成交换机配置")
		}
		targets, _, err := configurationPlanScope(plan, workspace.CmdbRevisionId, in.ConfigurationPlan.ScopeKey)
		if err != nil {
			return err
		}
		count = len(targets)
	}
	id := uuid.New()
	e = s.IAM.Transaction(r, "fabric.background_task.create", id.String(), func(tx pgx.Tx) error {
		job, e := s.Worker.EnqueueTx(r.Context(), tx, *p.TenantID, *p.ProjectID, "fabric", p.UserID.String()+":"+in.RequestId.String(), jsonBytes(map[string]any{"task_id": id}))
		if e != nil {
			return e
		}
		_, e = tx.Exec(r.Context(), `INSERT INTO fabric.background_task(task_id,job_id,tenant_id,project_id,deployment_id,actor_id,workspace_id,workspace_revision,kind,request_id,request,target_count)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, id, job, p.TenantID, p.ProjectID, p.DeploymentID, p.UserID, workspace.WorkspaceId, revision, in.Kind, in.RequestId, jsonBytes(in), count)
		iam.Audit(r, nil, map[string]any{"task_id": id, "kind": in.Kind, "target_count": count, "workspace_revision": revision})
		return e
	})
	if e != nil {
		return e
	}
	out, e := s.backgroundTask(r.Context(), p, id)
	if e != nil {
		return e
	}
	iam.JSON(w, 202, out)
	return nil
}

// HandleBackgroundTask uses the existing leased worker only for Go/AI calculations.
// Device commands remain exclusively in the original Flows execution path.
func (s *Service) HandleBackgroundTask(ctx context.Context, j jobs.Job, checkpoint func(json.RawMessage) error) error {
	var payload struct {
		TaskID uuid.UUID `json:"task_id"`
	}
	if e := json.Unmarshal(j.Payload, &payload); e != nil {
		return e
	}
	var in f.FabricBackgroundTaskRequest
	var raw []byte
	p := iam.Principal{TenantID: &j.TenantID, ProjectID: &j.ProjectID}
	var state string
	e := s.IAM.Pool.QueryRow(ctx, `SELECT request,actor_id,deployment_id,state FROM fabric.background_task WHERE task_id=$1 AND job_id=$2 AND tenant_id=$3 AND project_id=$4`, payload.TaskID, j.ID, j.TenantID, j.ProjectID).Scan(&raw, &p.UserID, &p.DeploymentID, &state)
	if e != nil {
		return e
	}
	if state == "succeeded" || state == "failed" {
		return nil
	}
	if e = json.Unmarshal(raw, &in); e != nil {
		return e
	}
	_, e = s.IAM.Pool.Exec(ctx, `UPDATE fabric.background_task SET state='running',attempt=$2,message=NULL,updated_at=now()WHERE task_id=$1`, payload.TaskID, j.Attempts)
	if e != nil {
		return e
	}
	r, _ := http.NewRequestWithContext(iam.WithPrincipal(ctx, &p), http.MethodPost, "http://internal/fabric", nil)
	var result any
	switch string(in.Kind) {
	case "plan_generation":
		result, e = s.buildNetworkPlan(r, *in.Planning)
	case "device_review":
		result, e = s.buildPreparationReview(r, *in.Preparation)
	case "configuration_commands":
		result, e = s.buildCommandSuggestion(r, *in.CommandAssistance)
	case "configuration_preview":
		if in.ConfigurationPlan != nil {
			result, e = s.buildPlanConfiguration(r, *in.ConfigurationPlan, payload.TaskID)
			break
		}
		// A crash after ChangeSet commit must reuse the same immutable preview, never create a duplicate.
		result, e = s.changeSet(ctx, p, payload.TaskID)
		if errors.Is(e, iam.Missing) {
			result, e = s.buildConfigurationPreview(r, *in.Configuration, payload.TaskID)
		}
	default:
		e = iam.Invalid
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if check := checkpoint(jsonBytes(map[string]any{"stage": "result_ready"})); check != nil {
		return check
	}
	final := "succeeded"
	var message *string
	var value []byte
	if e != nil {
		final = "failed"
		m := e.Error()
		var failure *iam.Failure
		if errors.As(e, &failure) {
			m = failure.Message
		}
		message = &m
	} else {
		value = jsonBytes(result)
	}
	_, err := s.IAM.Pool.Exec(ctx, `UPDATE fabric.background_task SET state=$2,result=$3,message=$4,target_count=CASE WHEN $5>0 THEN $5 ELSE target_count END,updated_at=now()WHERE task_id=$1 AND attempt=$6 AND state='running'`, payload.TaskID, final, value, message, backgroundTargetCount(result), j.Attempts)
	return err
}
func backgroundTargetCount(result any) int {
	switch v := result.(type) {
	case f.FabricPlanCandidate:
		return v.DeviceCount
	case f.FabricAssistantResponse:
		if v.PreparationReview != nil {
			return v.PreparationReview.DeviceCount
		}
	case f.FabricCommandSuggestion:
		return 1
	case f.FabricChangeSet:
		return len(v.Targets)
	case f.FabricConfigurationPlanResult:
		return v.TargetCount
	}
	return 0
}

// Each source is scoped and paged before target/event counts. History does not copy
// native execution logs or download every task target into the browser.
func (s *Service) listTaskRecords(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.read", false); e != nil {
		return e
	}
	p := *iam.Current(r)
	limit := 25
	var e error
	if q := r.URL.Query().Get("limit"); q != "" {
		limit, e = strconv.Atoi(q)
		if e != nil || limit < 1 || limit > 100 {
			return iam.Invalid
		}
	}
	kind := r.URL.Query().Get("kind")
	if kind != "" && !f.FabricTaskRecordKind(kind).Valid() {
		return iam.Invalid
	}
	var rev *int64
	if q := r.URL.Query().Get("workspace_revision"); q != "" {
		v, err := strconv.ParseInt(q, 10, 64)
		if err != nil || v < 1 {
			return iam.Invalid
		}
		rev = &v
	}
	scopeKey := r.URL.Query().Get("scope_key")
	if len(scopeKey) > 64 {
		return iam.Invalid
	}
	cursorKey := p.ProjectID.String() + p.UserID.String() + depString(p.DeploymentID) + kind + r.URL.Query().Get("workspace_revision") + strconv.Itoa(limit)
	if scopeKey != "" {
		cursorKey += "|" + scopeKey
	}
	binding := base64.RawURLEncoding.EncodeToString(iam.Digest(cursorKey))
	var before *time.Time
	afterID := uuid.Nil
	afterKind := ""
	if cursor := r.URL.Query().Get("cursor"); cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil {
			return iam.Invalid
		}
		parts := strings.Split(string(raw), "|")
		if len(parts) != 4 {
			return iam.Invalid
		}
		if parts[0] != binding {
			return iam.Conflict
		}
		at, err := time.Parse(time.RFC3339Nano, parts[1])
		if err != nil {
			return iam.Invalid
		}
		before = &at
		afterID, err = uuid.Parse(parts[2])
		if err != nil {
			return iam.Invalid
		}
		afterKind = parts[3]
	}
	query := historySQL
	args := []any{p.TenantID, p.ProjectID, p.DeploymentID, kind, rev, before, afterID, afterKind, limit + 1}
	if scopeKey != "" {
		query = scopedHistorySQL
		args = append(args, scopeKey)
	}
	rows, e := s.IAM.Pool.Query(r.Context(), query, args...)
	if e != nil {
		return e
	}
	defer rows.Close()
	out := f.FabricTaskRecordPage{Items: []f.FabricTaskRecord{}}
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return e
		}
		var item f.FabricTaskRecord
		if e = json.Unmarshal(raw, &item); e != nil {
			return e
		}
		out.Items = append(out.Items, item)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if len(out.Items) > limit {
		out.HasMore = true
		out.Items = out.Items[:limit]
	}
	if out.HasMore {
		last := out.Items[len(out.Items)-1]
		next := base64.RawURLEncoding.EncodeToString([]byte(binding + "|" + last.CreatedAt.Format(time.RFC3339Nano) + "|" + last.TaskId.String() + "|" + string(last.Kind)))
		out.NextCursor = &next
	}
	iam.JSON(w, 200, out)
	return nil
}

const scopedHistorySQL = `SELECT ` + backgroundRecordSQL + ` FROM fabric.background_task
 WHERE tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid
   AND ($4='' OR kind=$4) AND ($5::bigint IS NULL OR workspace_revision=$5)
   AND ($6::timestamptz IS NULL OR (created_at,task_id,kind::text)<($6,$7,$8))
   AND (request#>>'{planning,scope_key}'=$10 OR request#>>'{configuration_plan,scope_key}'=$10)
 ORDER BY created_at DESC,task_id DESC,kind::text DESC LIMIT $9`

const historySQL = `WITH sources AS((SELECT t.task_id task_id,t.kind::text kind,CASE t.kind WHEN 'plan_generation' THEN '网络规划核查' WHEN 'device_review' THEN '实施设备工程核查' WHEN 'configuration_commands' THEN 'AI命令建议' ELSE '交换机配置生成' END::text title,t.state::text state,t.created_at,t.updated_at updated_at,t.workspace_revision workspace_revision,t.message message,t.target_count target_count FROM fabric.background_task t WHERE t.tenant_id=$1 AND t.project_id=$2 AND t.deployment_id IS NOT DISTINCT FROM $3::uuid AND ($4='' OR t.kind=$4) AND ($5::bigint IS NULL OR t.workspace_revision=$5) AND ($6::timestamptz IS NULL OR (t.created_at,t.task_id,t.kind::text)<($6,$7,$8)) ORDER BY t.created_at DESC,t.task_id DESC,t.kind::text DESC LIMIT $9)
UNION ALL
(SELECT t.task_id task_id,'discovery'::text kind,'设备发现与回采'::text title,t.state::text state,t.created_at,t.updated_at updated_at,t.workspace_revision workspace_revision,t.message message,NULL::integer target_count FROM fabric.implementation_task t WHERE t.tenant_id=$1 AND t.project_id=$2 AND t.deployment_id IS NOT DISTINCT FROM $3::uuid AND ($4='' OR 'discovery'=$4) AND ($5::bigint IS NULL OR t.workspace_revision=$5) AND ($6::timestamptz IS NULL OR (t.created_at,t.task_id,'discovery'::text)<($6,$7,$8)) ORDER BY t.created_at DESC,t.task_id DESC,'discovery'::text DESC LIMIT $9)
UNION ALL
(SELECT t.batch_id task_id,'ztp'::text kind,'ZTP / 设备接入'::text title,CASE WHEN t.dhcp_published THEN 'published' ELSE 'preview' END::text state,t.created_at,t.created_at updated_at,t.workspace_revision workspace_revision,NULL::text message,NULL::integer target_count FROM fabric.ztp_batch t WHERE t.tenant_id=$1 AND t.project_id=$2 AND t.deployment_id IS NOT DISTINCT FROM $3::uuid AND ($4='' OR 'ztp'=$4) AND ($5::bigint IS NULL OR t.workspace_revision=$5) AND ($6::timestamptz IS NULL OR (t.created_at,t.batch_id,'ztp'::text)<($6,$7,$8)) ORDER BY t.created_at DESC,t.batch_id DESC,'ztp'::text DESC LIMIT $9)
UNION ALL
(SELECT t.changeset_id task_id,'configuration_execution'::text kind,'配置变更与执行'::text title,t.state::text state,t.created_at,t.created_at updated_at,t.workspace_revision workspace_revision,NULL::text message,NULL::integer target_count FROM fabric.configuration_changeset t WHERE t.tenant_id=$1 AND t.project_id=$2 AND t.deployment_id IS NOT DISTINCT FROM $3::uuid AND ($4='' OR 'configuration_execution'=$4) AND ($5::bigint IS NULL OR t.workspace_revision=$5) AND ($6::timestamptz IS NULL OR (t.created_at,t.changeset_id,'configuration_execution'::text)<($6,$7,$8)) ORDER BY t.created_at DESC,t.changeset_id DESC,'configuration_execution'::text DESC LIMIT $9)
UNION ALL
(SELECT t.changeset_id task_id,'configuration_readback'::text kind,'配置回采核查'::text title,'running'::text state,t.created_at,t.created_at updated_at,t.workspace_revision workspace_revision,NULL::text message,NULL::integer target_count FROM fabric.configuration_changeset t WHERE t.tenant_id=$1 AND t.project_id=$2 AND t.deployment_id IS NOT DISTINCT FROM $3::uuid AND t.dry_run_actor_id IS NOT NULL AND ($4='' OR 'configuration_readback'=$4) AND ($5::bigint IS NULL OR t.workspace_revision=$5) AND ($6::timestamptz IS NULL OR (t.created_at,t.changeset_id,'configuration_readback'::text)<($6,$7,$8)) ORDER BY t.created_at DESC,t.changeset_id DESC,'configuration_readback'::text DESC LIMIT $9)
UNION ALL
(SELECT t.import_id task_id,'plan_import'::text kind,'历史规划导入'::text title,'succeeded'::text state,t.created_at,t.created_at updated_at,t.workspace_revision workspace_revision,NULL::text message,t.row_count target_count FROM fabric.plan_import t JOIN fabric.workspace w ON w.workspace_id=t.workspace_id WHERE w.tenant_id=$1 AND w.project_id=$2 AND w.deployment_id IS NOT DISTINCT FROM $3::uuid AND ($4='' OR 'plan_import'=$4) AND ($5::bigint IS NULL OR t.workspace_revision=$5) AND ($6::timestamptz IS NULL OR (t.created_at,t.import_id,'plan_import'::text)<($6,$7,$8)) ORDER BY t.created_at DESC,t.import_id DESC,'plan_import'::text DESC LIMIT $9)),page AS(SELECT * FROM sources ORDER BY created_at DESC,task_id DESC,kind DESC LIMIT $9)
SELECT (to_jsonb(p)-'target_count'-'state')||jsonb_build_object('target_count',coalesce(p.target_count,n.total,0),'state',CASE WHEN p.kind='configuration_readback' THEN coalesce(d.state,p.state) ELSE coalesce(n.state,p.state)END) FROM page p LEFT JOIN LATERAL(
 SELECT count(*)::integer total,NULL::text state FROM fabric.task_target WHERE task_id=p.task_id AND p.kind='discovery' HAVING p.kind='discovery'
 UNION ALL
 SELECT count(*)::integer,CASE WHEN count(*)FILTER(WHERE status IN('failed','identity_conflict') OR management_check->>'state'='failed')>0 THEN 'needs_attention' WHEN count(*)>0 AND count(*)FILTER(WHERE managed_at IS NOT NULL)=count(*)THEN 'managed' WHEN count(*)FILTER(WHERE management_check_requested_at IS NOT NULL)>0 THEN 'running' WHEN count(*)>0 AND count(*)FILTER(WHERE status='reconciled')=count(*)THEN 'awaiting_management' WHEN count(*)FILTER(WHERE status IN('downloaded','script_succeeded'))>0 THEN 'running' ELSE p.state END FROM fabric.ztp_target WHERE batch_id=p.task_id AND p.kind='ztp' HAVING p.kind='ztp'
 UNION ALL
 SELECT count(*)::integer,NULL::text FROM fabric.configuration_target WHERE changeset_id=p.task_id AND p.kind IN('configuration_execution','configuration_readback') HAVING p.kind IN('configuration_execution','configuration_readback')
) n ON true LEFT JOIN LATERAL(
 SELECT CASE WHEN count(*)FILTER(WHERE state='failed')>0 THEN 'failed' WHEN count(*)>0 AND count(*)FILTER(WHERE state='success')=count(*)THEN 'succeeded' WHEN count(*)FILTER(WHERE state='running')>0 THEN 'running' ELSE 'queued' END state FROM fabric.configuration_dry_run WHERE changeset_id=p.task_id AND round=(SELECT readback_round FROM fabric.configuration_changeset WHERE changeset_id=p.task_id) AND p.kind='configuration_readback' HAVING p.kind='configuration_readback'
) d ON true ORDER BY p.created_at DESC,p.task_id DESC,p.kind DESC`
