package provision

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	f "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	h "keel/services/api/internal/platform/httpapi"
)

var implementationStages = []string{"os", "network", "disk", "post"}

type executionMember struct {
	Target    uuid.UUID  `json:"target"`
	Asset     uuid.UUID  `json:"asset"`
	Label     string     `json:"label"`
	Wave      int        `json:"wave"`
	Stage     int        `json:"stage"`
	Round     int        `json:"round"`
	Phase     string     `json:"phase"`
	Attempt   int        `json:"attempt"`
	State     string     `json:"state"`
	Paused    bool       `json:"paused,omitempty"`
	Boot      string     `json:"boot,omitempty"`
	Deadline  *time.Time `json:"deadline,omitempty"`
	NextProbe *time.Time `json:"next_probe,omitempty"`
	Message   string     `json:"message,omitempty"`
	Pending   *uuid.UUID `json:"pending,omitempty"`
}

type executionRuntime struct {
	Credential             string `json:"credential"`
	Through                int    `json:"through"`
	WindowStart, WindowEnd *time.Time
	Members                []executionMember `json:"members"`
	Ended                  *time.Time        `json:"ended,omitempty"`
}

type implementationJob struct {
	Actor      uuid.UUID  `json:"actor"`
	Deployment *uuid.UUID `json:"deployment"`
	Run        uuid.UUID  `json:"run"`
	Request    string     `json:"request,omitempty"`
}

func (s *Service) queueImplementation(ctx context.Context, tx pgx.Tx, p *iam.Principal, run uuid.UUID, key, request string) error {
	work := implementationJob{p.UserID, p.DeploymentID, run, request}
	payload, err := json.Marshal(work)
	if err != nil {
		return err
	}
	_, err = s.Worker.EnqueueTx(ctx, tx, *p.TenantID, *p.ProjectID, jobs.KindProvisionImplementation, run.String()+"/"+key, payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return iam.Conflict
	}
	return err
}

func (s *Service) implementationRun(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.execute")
	if err != nil {
		return err
	}
	key, err := requestKey(r)
	if err != nil {
		return err
	}
	plan, batch, err := s.implementationPlan(r, p)
	if err != nil {
		return err
	}
	var in h.ProvisionImplementationStart
	if err = iam.Decode(r, &in); err != nil {
		return err
	}
	if !sortedIDs(in.TargetIds) || len(in.TargetIds) > 100 || !implementationUser.MatchString(in.Username) || strings.TrimSpace(in.CredentialRef) == "" {
		return iam.Invalid
	}
	if s.Worker == nil || s.Flows == nil {
		return iam.Unavailable
	}
	runtime := executionRuntime{Credential: in.CredentialRef, Through: 3, WindowStart: in.WindowStart, WindowEnd: in.WindowEnd}
	if in.ThroughStage != nil {
		runtime.Through = slices.Index(implementationStages, string(*in.ThroughStage))
	}
	size := len(in.TargetIds)
	if in.BatchSize != nil {
		size = *in.BatchSize
	}
	if runtime.Through < 0 || size < 1 || size > 100 || in.WindowStart != nil && in.WindowEnd != nil && !in.WindowEnd.After(*in.WindowStart) {
		return iam.Invalid
	}
	pilot := map[uuid.UUID]bool{}
	if in.PilotTargetIds != nil {
		for _, id := range *in.PilotTargetIds {
			if !slices.Contains(in.TargetIds, id) || pilot[id] {
				return iam.Invalid
			}
			pilot[id] = true
		}
	}
	hash := fingerprintJSON(in)
	run := uuid.NewSHA1(plan.PlanId, []byte(p.UserID.String()+"/"+key))
	var saved string
	err = s.IAM.Pool.QueryRow(r.Context(), `SELECT request_hash FROM provision.implementation_run WHERE run_id=$1`, run).Scan(&saved)
	if err == nil {
		if saved != hash {
			return iam.Conflict
		}
		return s.writeImplementationRun(w, r, p, run, http.StatusAccepted)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	var sources map[uuid.UUID]implementationSource
	if err = s.IAM.Pool.QueryRow(r.Context(), `SELECT source_revisions FROM provision.implementation_plan WHERE plan_id=$1`, plan.PlanId).Scan(&sources); err != nil {
		return err
	}
	targets, err := s.implementationTargets(r, p, batch)
	if err != nil {
		return err
	}
	compiled, err := s.effectiveImplementationNodes(r, plan, targets)
	if err != nil {
		return err
	}
	script, err := s.frozenImplementationScript(r, plan.PlanId)
	if err != nil {
		return err
	}
	if in.ScriptSha256 != implementationFingerprint(script, compiled, targets) {
		return businessFailure(409, "IMPLEMENTATION_PREVIEW_CHANGED", "命令预览已变化，请重新读取")
	}
	byTarget := map[uuid.UUID]h.ProvisionImplementationNode{}
	for _, n := range compiled {
		byTarget[n.TargetId] = n
	}
	nodes := make([]f.ScriptBatchNode, 0, len(in.TargetIds))
	next := 0
	for _, id := range in.TargetIds {
		node, ok := byTarget[id]
		t := targets[id]
		if !ok || node.AssetId != t.asset {
			return iam.Invalid
		}
		release, params := t.release, t.parameters
		if source, ok := sources[id]; ok {
			release, params = source.Release, source.Parameters
			if source.AdoptedRelease != nil {
				release = *source.AdoptedRelease
			}
			if t.release != release || t.revision != source.CMDB || (t.parameters != nil) != (source.Parameters != nil) || t.parameters != nil && *t.parameters != *source.Parameters {
				return businessFailure(409, "IMPLEMENTATION_SOURCE_CHANGED", node.Label+" 的交接方案已经更新，请重新编制")
			}
		}
		if len(node.Blocked) > 0 || t.host == nil || t.serial == nil {
			return businessFailure(422, "IMPLEMENTATION_TARGET_UNAVAILABLE", node.Label+"："+strings.Join(node.Blocked, "；"))
		}
		applicable := slices.ContainsFunc(node.Steps, func(step h.ProvisionImplementationStep) bool {
			index := slices.Index(implementationStages, stepStage(step))
			return index >= 0 && index <= runtime.Through
		})
		if !applicable {
			return businessFailure(422, "IMPLEMENTATION_NO_ACTIONS", node.Label+" 在所选阶段没有已批准操作")
		}
		wave := 0
		if !pilot[id] {
			wave = next / size
			next++
			if len(pilot) > 0 {
				wave++
			}
		}
		runtime.Members = append(runtime.Members, executionMember{Target: id, Asset: t.asset, Label: t.label, Wave: wave, Round: 1, Phase: "apply", State: "queued"})
		baseline := baselineCommand{Host: *t.host, HostKey: t.hostKey, Serial: *t.serial, Options: h.ProvisionBaselineStart{CredentialRef: in.CredentialRef, Username: in.Username}, AlignmentRelease: &release, ParameterRevision: params, Baseline: map[string]string{}}
		// 采集实际硬件/软件；最终对照采用本轮已冻结的目标版本。地址、Bond 与阶段核验取本轮同一工件的读回。
		for _, step := range node.Steps {
			if step.Kind == "host_network_batch" && runtime.Through >= 1 && len(step.Arguments) >= 1 {
				if err := json.Unmarshal([]byte(step.Arguments[0]), &baseline.Network); err != nil {
					return err
				}
			}
			if step.Kind == "runtime_version" && len(step.Arguments) == 2 {
				baseline.Baseline[step.Arguments[0]] = step.Arguments[1]
			}
			if step.Kind == "kernel" && len(step.Arguments) == 1 {
				baseline.Baseline["kernel"] = step.Arguments[0]
			}
		}
		data := map[string]any{"baseline": baseline, "target_id": id, "serial": *t.serial, "steps": node.Steps, "stage_issues": node.StageIssues}
		nodes = append(nodes, f.ScriptBatchNode{AssetId: t.asset, DisplayName: nonempty(t.label), Host: *t.host, Username: in.Username, Input: &data})
	}
	err = s.IAM.Transaction(r, "provision.implementation.run", run.String(), func(tx pgx.Tx) error {
		var current uuid.UUID
		if e := tx.QueryRow(r.Context(), `SELECT plan_id FROM provision.implementation_plan WHERE batch_id=$1 AND status='confirmed' ORDER BY created_at DESC,plan_id DESC LIMIT 1`, batch).Scan(&current); e != nil {
			return e
		}
		if current != plan.PlanId {
			return businessFailure(409, "IMPLEMENTATION_PLAN_SUPERSEDED", "请使用当前方案重新预览")
		}
		tag, e := tx.Exec(r.Context(), `INSERT INTO provision.implementation_run(run_id,plan_id,request_hash,script,nodes,runtime) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`, run, plan.PlanId, hash, script, nodes, runtime)
		if e != nil {
			return e
		}
		if tag.RowsAffected() == 0 {
			if e = tx.QueryRow(r.Context(), `SELECT request_hash FROM provision.implementation_run WHERE run_id=$1`, run).Scan(&saved); e != nil {
				return e
			}
			if saved != hash {
				return iam.Conflict
			}
			return nil
		}
		ids := make([]uuid.UUID, 0, len(nodes))
		for _, n := range nodes {
			ids = append(ids, n.AssetId)
		}
		if e = lockImplementationHosts(r.Context(), tx, run, ids); e != nil {
			return e
		}
		return s.queueImplementation(r.Context(), tx, p, run, "start", hash)
	})
	if err != nil {
		return err
	}
	return s.writeImplementationRun(w, r, p, run, http.StatusAccepted)
}

func lockImplementationHosts(ctx context.Context, tx pgx.Tx, run uuid.UUID, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	// 以 CI 串行化同一主机的写操作；同一实施的重试可重用原占用。
	tag, err := tx.Exec(ctx, `INSERT INTO provision.implementation_active_host(asset_id,run_id)
       SELECT id,$1 FROM unnest($2::uuid[]) id ORDER BY id
       ON CONFLICT(asset_id) DO UPDATE SET run_id=excluded.run_id WHERE provision.implementation_active_host.run_id=excluded.run_id`, run, ids)
	if err == nil && tag.RowsAffected() != int64(len(ids)) {
		return businessFailure(409, "IMPLEMENTATION_HOST_BUSY", "所选主机有尚未结束的实施任务")
	}
	return err
}

func (s *Service) implementationRunDetail(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.read")
	if err != nil {
		return err
	}
	id, err := iam.ID(r, "run_id")
	if err != nil {
		return err
	}
	return s.writeImplementationRun(w, r, p, id, http.StatusOK)
}

var implementationRunScope = strings.Replace(implementationPlanScope, " WHERE ", " JOIN provision.implementation_run x ON x.plan_id=p.plan_id WHERE ", 1)

func runtimeState(rt *executionRuntime) string {
	if rt == nil {
		return "legacy"
	}
	success, failed, active, paused := 0, 0, 0, 0
	for _, m := range rt.Members {
		switch {
		case m.State == "completed":
			success++
		case m.State == "failed":
			failed++
		case m.Paused:
			paused++
		case m.Pending != nil || m.State != "queued":
			active++
		}
	}
	switch {
	case success == len(rt.Members):
		return "completed"
	case failed > 0 && active == 0:
		return "needs_attention"
	case paused > 0 && active == 0:
		return "paused"
	case success+active+failed > 0:
		return "running"
	default:
		return "queued"
	}
}

func (s *Service) writeImplementationRun(w http.ResponseWriter, r *http.Request, p *iam.Principal, id uuid.UUID, status int) error {
	var out h.ProvisionImplementationRun
	var rt *executionRuntime
	err := s.IAM.Pool.QueryRow(r.Context(), `SELECT x.run_id,x.plan_id,b.batch_id,x.flow_id,x.created_at,ARRAY(SELECT (n->'input'->>'target_id')::uuid FROM jsonb_array_elements(x.nodes) n),x.runtime`+implementationRunScope+` AND x.run_id=$4`, p.TenantID, p.ProjectID, p.DeploymentID, id).Scan(&out.RunId, &out.PlanId, &out.BatchId, &out.FlowId, &out.CreatedAt, &out.TargetIds, &rt)
	if err != nil {
		return visibleRowError(err)
	}
	state := runtimeState(rt)
	out.State = &state
	if rt == nil {
		iam.JSON(w, status, out)
		return nil
	}
	out.EndedAt = rt.Ended
	history := map[uuid.UUID][]h.ProvisionImplementationRound{}
	rows, err := s.IAM.Pool.Query(r.Context(), `SELECT stage,round_number,phase,attempt,flow_id,created_at,ended_at,targets,results FROM provision.implementation_round WHERE run_id=$1 ORDER BY created_at,round_id`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var stage, phase string
		var number, attempt int
		var flow *uuid.UUID
		var start time.Time
		var end *time.Time
		var ids []uuid.UUID
		var results map[uuid.UUID]roundReceipt
		if err = rows.Scan(&stage, &number, &phase, &attempt, &flow, &start, &end, &ids, &results); err != nil {
			return err
		}
		for _, t := range ids {
			receipt := results[t]
			row := h.ProvisionImplementationRound{Stage: stage, Round: &number, Phase: phase, Attempt: attempt, FlowId: flow, StartedAt: &start, EndedAt: end, State: "running"}
			if receipt.State != "" {
				row.State = receipt.State
				row.Message = nonempty(receipt.Message)
				row.BootId = nonempty(receipt.Boot)
				row.Steps = &receipt.Steps
			}
			if receipt.Started != nil {
				row.StartedAt = receipt.Started
			}
			if receipt.Ended != nil {
				row.EndedAt = receipt.Ended
			}
			history[t] = append(history[t], row)
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	registrations, err := s.implementationRegistrations(r.Context(), id)
	if err != nil {
		return err
	}
	targets := make([]h.ProvisionImplementationRunTarget, 0, len(rt.Members))
	for _, m := range rt.Members {
		memberState := m.State
		if m.Paused && m.Pending == nil && memberState != "completed" && memberState != "failed" {
			memberState = "paused"
		}
		if memberState == "queued" && state == "needs_attention" {
			memberState = "waiting_prior_wave"
		}
		rounds := history[m.Target]
		if rounds == nil {
			rounds = []h.ProvisionImplementationRound{}
		}
		registration := registrations[m.Target]
		if registration.state == "" && m.State == "completed" {
			registration.state = "pending"
		}
		targets = append(targets, h.ProvisionImplementationRunTarget{BaselineId: registration.baseline, RegistrationState: nonempty(registration.state), RegistrationMessage: nonempty(registration.message), TargetId: m.Target, AssetId: m.Asset, Label: m.Label, Stage: implementationStages[m.Stage], State: memberState, Message: nonempty(m.Message), Rounds: rounds})
	}
	out.Targets = &targets
	iam.JSON(w, status, out)
	return nil
}

func (s *Service) implementationControl(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.execute")
	if err != nil {
		return err
	}
	run, err := iam.ID(r, "run_id")
	if err != nil {
		return err
	}
	pause := strings.HasSuffix(r.URL.Path, "/pause")
	var ids []uuid.UUID
	var selection h.ProvisionImplementationResume
	var key string
	if !pause {
		if s.Worker == nil {
			return iam.Unavailable
		}
		key, err = requestKey(r)
		if err != nil {
			return err
		}
		if err = iam.Decode(r, &selection); err != nil {
			return err
		}
		ids = selection.TargetIds
		if !sortedIDs(ids) {
			return iam.Invalid
		}
	}
	err = s.IAM.Transaction(r, "provision.implementation.control", run.String(), func(tx pgx.Tx) error {
		ctx := r.Context()
		var rt *executionRuntime
		if e := tx.QueryRow(ctx, `SELECT x.runtime`+implementationRunScope+` AND x.run_id=$4 FOR UPDATE OF x`, p.TenantID, p.ProjectID, p.DeploymentID, run).Scan(&rt); e != nil {
			return visibleRowError(e)
		}
		if rt == nil {
			return businessFailure(409, "HISTORICAL_IMPLEMENTATION", "历史运行沿原工程任务读取")
		}
		var reacquire []uuid.UUID
		if !pause {
			var seen string
			e := tx.QueryRow(ctx, `SELECT coalesce(payload->>'request','') FROM kickoff.job WHERE tenant_id=$1 AND project_id=$2 AND kind=$3 AND idempotency_key=$4`, p.TenantID, p.ProjectID, jobs.KindProvisionImplementation, run.String()+"/resume/"+key).Scan(&seen)
			if e == nil {
				if seen != fingerprintJSON(selection) {
					return iam.Conflict
				}
				return nil
			}
			if !errors.Is(e, pgx.ErrNoRows) {
				return e
			}
		}
		if !pause {
			if selection.WindowStart != nil {
				rt.WindowStart = selection.WindowStart
			}
			if selection.WindowEnd != nil {
				rt.WindowEnd = selection.WindowEnd
			}
			if rt.WindowEnd != nil && (!rt.WindowEnd.After(time.Now()) || rt.WindowStart != nil && !rt.WindowEnd.After(*rt.WindowStart)) {
				return businessFailure(422, "IMPLEMENTATION_WINDOW_EXPIRED", "请为续跑指定新的有效维护窗口")
			}
		}
		matched := 0
		for i := range rt.Members {
			m := &rt.Members[i]
			if !pause && !slices.Contains(ids, m.Target) {
				continue
			}
			matched++
			if m.State == "completed" {
				if !pause {
					var recollect bool
					if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM provision.implementation_registration g
					LEFT JOIN provision.baseline_run b USING(baseline_id) WHERE g.run_id=$1 AND g.target_id=$2 AND g.state='failed'
					AND (g.baseline_id IS NULL OR b.result->>'state'='failed'))`, run, m.Target).Scan(&recollect); e != nil {
						return e
					}
					if recollect {
						reacquire = append(reacquire, m.Asset)
					}
				}
				continue
			}
			m.Paused = pause
			if !pause {
				if m.State == "failed" {
					m.State = "queued"
					m.Message = ""
					m.NextProbe = nil
					m.Deadline = nil
				}
				reacquire = append(reacquire, m.Asset)
			}
		}
		if !pause && len(ids) != matched {
			return iam.Invalid
		}
		if !pause {
			if e := lockImplementationHosts(ctx, tx, run, reacquire); e != nil {
				return e
			}
			var superseded bool
			if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM provision.implementation_run other
				JOIN provision.implementation_run original ON original.run_id=$1 AND other.created_at>original.created_at
				WHERE EXISTS(SELECT 1 FROM jsonb_array_elements(other.nodes) n WHERE (n->>'asset_id')::uuid=ANY($2)))`, run, reacquire).Scan(&superseded); e != nil {
				return e
			}
			if superseded {
				return businessFailure(409, "IMPLEMENTATION_RUN_SUPERSEDED", "所选主机已开始更新的实施，请在对应运行中继续")
			}
			if _, e := tx.Exec(ctx, `UPDATE provision.implementation_registration g SET baseline_id=NULL,attempt=attempt+1,state='pending',message=''
				WHERE g.run_id=$1 AND target_id=ANY($2) AND state='failed' AND
				(baseline_id IS NULL OR EXISTS (SELECT 1 FROM provision.baseline_run b WHERE b.baseline_id=g.baseline_id AND b.result->>'state'='failed'))`, run, ids); e != nil {
				return e
			}
			if e := s.queueImplementation(ctx, tx, p, run, "resume/"+key, fingerprintJSON(selection)); e != nil {
				return e
			}
			rt.Ended = nil
		}
		_, e := tx.Exec(ctx, `UPDATE provision.implementation_run SET runtime=$2,generation=generation+1 WHERE run_id=$1`, run, rt)
		return e
	})
	if err != nil {
		return err
	}
	return s.writeImplementationRun(w, r, p, run, 200)
}

// 检查点的版本更新和轮次写入在同一事务中，旧 worker 不会覆盖新运行或用户刚发出的暂停。
func writeExecutionState(ctx context.Context, tx pgx.Tx, id uuid.UUID, version int64, rt *executionRuntime) error {
	tag, err := tx.Exec(ctx, `UPDATE provision.implementation_run SET runtime=$2,generation=generation+1 WHERE run_id=$1 AND generation=$3`, id, rt, version)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return jobs.ErrYield
	}
	var release []uuid.UUID
	for _, m := range rt.Members {
		if m.State == "failed" {
			release = append(release, m.Asset)
		}
	}
	if len(release) > 0 {
		_, err = tx.Exec(ctx, `DELETE FROM provision.implementation_active_host WHERE run_id=$1 AND asset_id=ANY($2)`, id, release)
	}
	return err
}

func executionTx(ctx context.Context, s *Service, apply func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.IAM.Pool, apply)
}

func failMember(m *executionMember, msg string) {
	m.Pending = nil
	m.State = "failed"
	m.Message = msg
	m.NextProbe = nil
}
func jobError(err error) string {
	var fail *iam.Failure
	if errors.As(err, &fail) {
		return fail.Message
	}
	return fmt.Sprint(err)
}
