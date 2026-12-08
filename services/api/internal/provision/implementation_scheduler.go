package provision

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	f "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	h "keel/services/api/internal/platform/httpapi"
)

type frozenExecutionNode struct {
	Asset uuid.UUID `json:"asset_id"`
	Label *string   `json:"display_name"`
	Host  string    `json:"host"`
	User  string    `json:"username"`
	Input struct {
		Baseline baselineCommand                 `json:"baseline"`
		Target   uuid.UUID                       `json:"target_id"`
		Serial   string                          `json:"serial"`
		Steps    []h.ProvisionImplementationStep `json:"steps"`
		Issues   map[string][]string             `json:"stage_issues"`
	} `json:"input"`
}

type executionRound struct {
	ID      uuid.UUID
	Stage   string
	Round   int
	Phase   string
	Attempt int
	Targets []uuid.UUID
	Flow    *uuid.UUID
}

type roundReceipt struct {
	Target         uuid.UUID                          `json:"target_id"`
	Run            uuid.UUID                          `json:"run_id"`
	CommandSet     string                             `json:"command_set,omitempty"`
	VerifiedCount  int                                `json:"verified_count,omitempty"`
	Token          uuid.UUID                          `json:"dispatch_id"`
	Candidate      string                             `json:"candidate,omitempty"`
	State          string                             `json:"state"`
	Boot           string                             `json:"boot_id,omitempty"`
	RebootRequired *bool                              `json:"reboot_required,omitempty"`
	Changed        bool                               `json:"changed,omitempty"`
	Message        string                             `json:"message,omitempty"`
	Steps          []h.ProvisionImplementationOutcome `json:"steps,omitempty"`
	Started        *time.Time                         `json:"started_at,omitempty"`
	Ended          *time.Time                         `json:"ended_at,omitempty"`
}

func stepRound(s h.ProvisionImplementationStep) int {
	if s.Round != nil {
		return *s.Round
	}
	return 1
}
func stepStage(s h.ProvisionImplementationStep) string {
	if s.Stage != nil {
		return *s.Stage
	}
	switch s.Kind {
	case "host_network", "host_roce", "host_roce_version", "address":
		return "network"
	case "service", "timezone", "service_state":
		return "post"
	default:
		return "os"
	}
}

func currentSteps(host frozenExecutionNode, stage string, round int) []h.ProvisionImplementationStep {
	var steps []h.ProvisionImplementationStep
	for _, s := range host.Input.Steps {
		if stepStage(s) == stage && stepRound(s) == round {
			steps = append(steps, s)
		}
	}
	return steps
}
func advanceMember(m *executionMember, rt *executionRuntime, node frozenExecutionNode) {
	m.Attempt = 0
	m.Boot = ""
	m.Deadline = nil
	m.NextProbe = nil
	m.Message = ""
	m.Phase = "apply"
	m.State = "queued"
	if slices.ContainsFunc(node.Input.Steps, func(s h.ProvisionImplementationStep) bool {
		return stepStage(s) == implementationStages[m.Stage] && stepRound(s) > m.Round
	}) {
		m.Round++
		return
	}
	if m.Stage == rt.Through {
		m.State = "completed"
		return
	}
	m.Stage++
	m.Round = 1
}

const reconnectTimeout = 25 * time.Minute
const reconnectInterval = 30 * time.Second

func (s *Service) HandleImplementationRun(ctx context.Context, job jobs.Job, checkpoint func(json.RawMessage) error) error {
	var in implementationJob
	if err := json.Unmarshal(job.Payload, &in); err != nil {
		return err
	}
	actor := iam.Principal{UserID: in.Actor, TenantID: &job.TenantID, ProjectID: &job.ProjectID, DeploymentID: in.Deployment}
	var runtime *executionRuntime
	var version int64
	var script string
	var hosts []frozenExecutionNode
	if err := s.IAM.Pool.QueryRow(ctx, `SELECT x.runtime,x.generation,x.script,x.nodes`+implementationRunScope+` AND x.run_id=$4`, job.TenantID, job.ProjectID, in.Deployment, in.Run).Scan(&runtime, &version, &script, &hosts); err != nil {
		return err
	}
	if runtime == nil {
		return nil
	}
	byTarget := make(map[uuid.UUID]frozenExecutionNode, len(hosts))
	for _, host := range hosts {
		byTarget[host.Input.Target] = host
	}
	if err := checkpoint(json.RawMessage(`{"stage":"implementation"}`)); err != nil {
		return err
	}
	if err := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &actor, job.ProjectID, in.Deployment, "provision.execute", true); err != nil {
		var denied *iam.Failure
		if !errors.As(err, &denied) || denied.Status >= 500 {
			return err
		}
		// 停止派发；保留已派发的引用，权限恢复后先回收结果。
		for i := range runtime.Members {
			m := &runtime.Members[i]
			if m.State == "completed" {
				continue
			}
			m.Paused = true
			m.Message = denied.Message
		}
		return executionTx(ctx, s, func(tx pgx.Tx) error { return writeExecutionState(ctx, tx, in.Run, version, runtime) })
	}
	// 一个 job 每次推进一个持久边界，已登录用户和浏览器不参与恢复。
	for _, m := range runtime.Members {
		if m.Pending != nil {
			return s.reconcileImplementationRound(ctx, actor, in.Run, version, runtime, byTarget, script, *m.Pending, job.Attempts >= job.MaxAttempts)
		}
	}
	now := time.Now().UTC()
	dirty := false
	firstWaves := firstImplementationWaves(runtime.Members)
	if runtime.WindowStart != nil && now.Before(*runtime.WindowStart) {
		return jobs.ErrYield
	}
	type skippedRound struct {
		stage  string
		number int
	}
	skipped := map[skippedRound][]uuid.UUID{}
	var next executionRound
	nextWave := -1
	eligible := make([]int, 0)
	for i := range runtime.Members {
		m := &runtime.Members[i]
		if m.State == "failed" || m.State == "completed" || m.Wave != firstWaves[m.Group] {
			continue
		}
		if m.Paused && m.Phase != "verify" && m.Phase != "recover" && m.Phase != "cutover" && m.Phase != "cutover_rollback" {
			continue
		}
		if m.NextProbe != nil && now.Before(*m.NextProbe) {
			continue
		}
		if runtime.WindowEnd != nil && now.After(*runtime.WindowEnd) && (m.Phase == "apply" || m.Phase == "reboot") {
			if !m.Paused {
				m.Paused = true
				m.Message = "维护窗口已结束"
				dirty = true
			}
			continue
		}
		stage := implementationStages[m.Stage]
		host := byTarget[m.Target]
		if issues := host.Input.Issues[stage]; len(issues) > 0 {
			failMember(m, strings.Join(issues, "；"))
			dirty = true
			continue
		}
		if m.Phase == "apply" && len(currentSteps(host, stage, m.Round)) == 0 {
			key := skippedRound{stage, m.Round}
			skipped[key] = append(skipped[key], m.Target)
			advanceMember(m, runtime, host)
			dirty = true
			continue
		}
		if next.Stage == "" {
			next = executionRound{ID: uuid.New(), Stage: stage, Round: m.Round, Phase: m.Phase, Attempt: m.Attempt + 1}
			nextWave = m.Wave
		}
		if nextWave == m.Wave && next.Stage == stage && next.Round == m.Round && next.Phase == m.Phase && next.Attempt == m.Attempt+1 {
			eligible = append(eligible, i)
		}
	}
	requestBytes := len(flowsStageScript(script, next.Stage)) + 4096
	structured := strings.HasPrefix(script, stageSourceV1)
	for _, index := range eligible {
		m := &runtime.Members[index]
		params, err := roundNode(in.Run, next, implementationRoundHost(byTarget[m.Target], m), m.Boot, structured)
		if err != nil {
			failMember(m, err.Error())
			dirty = true
			continue
		}
		b, _ := json.Marshal(params)
		if len(next.Targets) > 0 && requestBytes+len(b) > 900*1024 {
			break
		}
		requestBytes += len(b)
		next.Targets = append(next.Targets, m.Target)
		m.Pending = &next.ID
		m.Attempt = next.Attempt
		m.State = "running"
		if m.Phase == "verify" || m.Phase == "reboot" {
			m.State = "waiting_reconnect"
		}
		dirty = true
	}
	if len(next.Targets) > 0 || dirty {
		err := executionTx(ctx, s, func(tx pgx.Tx) error {
			if err := writeExecutionState(ctx, tx, in.Run, version, runtime); err != nil {
				return err
			}
			for key, ids := range skipped {
				receipts := map[uuid.UUID]roundReceipt{}
				for _, id := range ids {
					receipts[id] = roundReceipt{Target: id, State: "skipped", Message: "本组未配置该轮操作"}
				}
				if _, err := tx.Exec(ctx, `INSERT INTO provision.implementation_round(round_id,run_id,stage,round_number,phase,attempt,targets,results,ended_at)
					VALUES($1,$2,$3,$4,'apply',0,$5,$6,now())`, uuid.New(), in.Run, key.stage, key.number, ids, receipts); err != nil {
					return err
				}
			}
			if len(next.Targets) == 0 {
				return nil
			}
			_, err := tx.Exec(ctx, `INSERT INTO provision.implementation_round(round_id,run_id,stage,round_number,phase,attempt,targets) VALUES($1,$2,$3,$4,$5,$6,$7)`, next.ID, in.Run, next.Stage, next.Round, next.Phase, next.Attempt, next.Targets)
			return err
		})
		if err != nil {
			return err
		}
		return jobs.ErrYield
	}
	hasRunnable := false
	for _, m := range runtime.Members {
		if m.Wave == firstWaves[m.Group] && m.State != "completed" && m.State != "failed" && (!m.Paused || m.Phase == "verify" || m.Phase == "recover" || m.Phase == "cutover" || m.Phase == "cutover_rollback") {
			hasRunnable = true
		}
	}
	if hasRunnable {
		return jobs.ErrYield
	}
	if runtime.Ended == nil && !slices.ContainsFunc(runtime.Members, func(m executionMember) bool { return m.State != "completed" && m.State != "failed" }) {
		runtime.Ended = &now
		if err := executionTx(ctx, s, func(tx pgx.Tx) error { return writeExecutionState(ctx, tx, in.Run, version, runtime) }); err != nil {
			return err
		}
	}
	return s.registerImplementationEvidence(ctx, actor, in.Run, job.Attempts >= job.MaxAttempts)
}

func networkCandidate(n frozenExecutionNode, round int) string {
	for _, step := range currentSteps(n, "network", round) {
		if step.Kind == "host_network_batch" && len(step.Arguments) > 2 {
			return step.Arguments[2]
		}
	}
	return ""
}

func implementationRoundHost(n frozenExecutionNode, m *executionMember) frozenExecutionNode {
	if m.Phase == "cutover" {
		n.Host = m.Candidate
	} else if m.Host != "" {
		n.Host = m.Host
	}
	return n
}

func roundNode(run uuid.UUID, r executionRound, n frozenExecutionNode, boot string, structured bool) (f.ScriptBatchNode, error) {
	var steps []h.ProvisionImplementationStep
	if r.Phase == "apply" || r.Phase == "verify" || r.Phase == "cutover" {
		steps = currentSteps(n, r.Stage, r.Round)
	}
	args := roundEngineeringInput(n, r.Stage, r.Round, steps, structured)
	args["run_id"], args["dispatch_id"], args["phase"], args["boot_id"] = run, r.ID, r.Phase, boot
	data, err := json.Marshal(args)
	if err != nil {
		return f.ScriptBatchNode{}, err
	}
	if len(data) > 32768 {
		var packed bytes.Buffer
		wr := zlib.NewWriter(&packed)
		if _, err = wr.Write(data); err != nil {
			return f.ScriptBatchNode{}, err
		}
		if err = wr.Close(); err != nil {
			return f.ScriptBatchNode{}, err
		}
		args = map[string]any{"packed": base64.StdEncoding.EncodeToString(packed.Bytes())}
		if len(args["packed"].(string))+16 > 32768 {
			return f.ScriptBatchNode{}, fmt.Errorf("%s 单机本轮工件超过 Flows 输入预算，请拆分该组操作", n.Input.Target)
		}
	}
	if n.Input.Baseline.HostKey != "" {
		args["provision_host_key"] = n.Input.Baseline.HostKey
	}
	return f.ScriptBatchNode{AssetId: n.Asset, DisplayName: n.Label, Host: n.Host, Username: n.User, Input: &args}, nil
}

func (s *Service) reconcileImplementationRound(ctx context.Context, actor iam.Principal, run uuid.UUID, version int64, rt *executionRuntime, hosts map[uuid.UUID]frozenExecutionNode, script string, dispatch uuid.UUID, lastAttempt bool) error {
	var r executionRound
	r.ID = dispatch
	if err := s.IAM.Pool.QueryRow(ctx, `SELECT stage,round_number,phase,attempt,targets,flow_id FROM provision.implementation_round WHERE round_id=$1 AND run_id=$2`, dispatch, run).Scan(&r.Stage, &r.Round, &r.Phase, &r.Attempt, &r.Targets, &r.Flow); err != nil {
		return err
	}
	active := map[uuid.UUID]*executionMember{}
	for i := range rt.Members {
		m := &rt.Members[i]
		if m.Pending != nil && *m.Pending == r.ID {
			active[m.Target] = m
		}
	}
	var receipts = map[uuid.UUID]roundReceipt{}
	var roundErr error
	if r.Flow == nil {
		// 轮次已持久化授权。即使客户端未拿到第一次投递的回执，也必须以同键取回；
		// 暂停仅作用于下一道边界，不删除正在投递的轮次。
		structured := strings.HasPrefix(script, stageSourceV1)
		script = flowsStageScript(script, r.Stage)
		var targets []f.ScriptBatchNode
		for _, id := range r.Targets {
			m := active[id]
			if m == nil {
				return fmt.Errorf("missing member in frozen implementation dispatch %s", r.ID)
			}
			n, e := roundNode(run, r, implementationRoundHost(hosts[id], m), m.Boot, structured)
			if e != nil {
				return e
			}
			targets = append(targets, n)
		}
		ref := "provision/implementation/" + run.String() + "/" + r.ID.String()
		schema := implementationSchema
		timeout := 1200
		if r.Phase == "cutover" || r.Phase == "cutover_rollback" {
			timeout = 75
		}
		if r.Phase == "apply" && r.Stage == "os" {
			timeout = 5400
		}
		if s.Flows == nil {
			return iam.Unavailable
		}
		receipt, e := s.Flows.SubmitScriptBatch(ctx, actor, "provision", "provision-implementation:"+r.ID.String(), f.ScriptBatchSubmit{Name: "Provision · " + r.Stage + " / " + r.Phase + " · " + strconv.Itoa(r.Round), BusinessRef: &ref, CredentialRef: rt.Credential, Targets: targets, Script: f.ScriptBatchScript{Language: "python", Content: &script}, ResultSchemaVersion: &schema, TimeoutSeconds: &timeout})
		if e == nil {
			err := executionTx(ctx, s, func(tx pgx.Tx) error {
				if _, e := tx.Exec(ctx, `UPDATE provision.implementation_round SET flow_id=$2 WHERE round_id=$1`, r.ID, receipt.BatchId); e != nil {
					return e
				}
				_, e := tx.Exec(ctx, `UPDATE provision.implementation_run SET flow_id=coalesce(flow_id,$2) WHERE run_id=$1`, run, receipt.BatchId)
				return e
			})
			if err != nil {
				return err
			}
			return jobs.ErrYield
		}
		var failure *iam.Failure
		if !errors.As(e, &failure) || failure.Status >= 500 {
			// 同一个持久 dispatch 在 Flows 可重复查回，丢回执不另建工程任务。
			if lastAttempt {
				return jobs.ErrYield
			}
			return e
		}
		roundErr = e
	} else {
		results, done, e := readBaselineBatchOutput(ctx, s.Flows, actor, *r.Flow)
		if e != nil {
			var failed *iam.Failure
			if !errors.As(e, &failed) || failed.Code != "BASELINE_DISPATCH_FAILED" {
				if lastAttempt {
					return jobs.ErrYield
				}
				return e
			}
			roundErr = e
		} else {
			for _, id := range r.Targets {
				item, exists := results[hosts[id].Asset.String()]
				if !exists && !done {
					continue
				}
				receipt := receiptFromFlow(run, r.ID, id, item, exists)
				if receipt.State == "verified" && r.Phase != "reboot" {
					steps := currentSteps(hosts[id], r.Stage, r.Round)
					if len(steps) == 0 || receipt.VerifiedCount != len(steps) || receipt.CommandSet != fingerprintJSON(steps) {
						receipt.State = "failed"
						receipt.Message = "回执未覆盖本轮全部已确认操作"
					}
				}
				receipts[id] = receipt
			}
			if len(receipts) == 0 && !done {
				return jobs.ErrYield
			}
		}
	}
	if roundErr != nil {
		for id := range active {
			receipts[id] = roundReceipt{Target: id, State: "failed", Message: jobError(roundErr)}
		}
	}
	applied := map[uuid.UUID]roundReceipt{}
	now := time.Now().UTC()
	pending := 0
	for id, m := range active {
		receipt, ok := receipts[id]
		if !ok {
			pending++
			continue
		}
		if receipt.Ended == nil {
			receipt.Ended = &now
		}
		m.Pending = nil
		advanceReceipt(m, rt, hosts[id], r, receipt, now)
		applied[id] = receipt
	}
	if len(applied) == 0 {
		return jobs.ErrYield
	}
	err := executionTx(ctx, s, func(tx pgx.Tx) error {
		if e := writeExecutionState(ctx, tx, run, version, rt); e != nil {
			return e
		}
		if r.Phase == "cutover" {
			for id, receipt := range applied {
				if receipt.State == "verified" && active[id].Host != "" && active[id].Phase == "reboot" {
					if _, e := tx.Exec(ctx, `UPDATE provision.install_target
            SET config=config || jsonb_build_object('implementation_management_address',$2::text)
            WHERE target_id=$1`, id, active[id].Host); e != nil {
						return e
					}
				}
			}
		}
		_, e := tx.Exec(ctx, `UPDATE provision.implementation_round SET results=results||$2::jsonb,ended_at=CASE WHEN $3 THEN now() ELSE ended_at END WHERE round_id=$1`, r.ID, applied, pending == 0)
		return e
	})
	if err != nil {
		return err
	}
	return jobs.ErrYield
}

func receiptFromFlow(run, dispatch, target uuid.UUID, item f.WorkbenchBatchTarget, exists bool) roundReceipt {
	result := roundReceipt{Target: target, State: "unavailable", Message: "Flows 结束但未收到设备回执", Started: item.StartedAt, Ended: item.EndedAt}
	if !exists {
		return result
	}
	if item.ScriptOutput == nil || item.ScriptOutput.SchemaVersion != implementationSchema {
		if item.Error != nil {
			result.Message = *item.Error
		}
		return result
	}
	raw, _ := json.Marshal(item.ScriptOutput.Data)
	var decoded roundReceipt
	if err := json.Unmarshal(raw, &decoded); err != nil || decoded.Run != run || decoded.Token != dispatch || decoded.Target != target {
		result.State = "failed"
		result.Message = "设备回执未绑定本次运行和目标"
		return result
	}
	decoded.Started = item.StartedAt
	decoded.Ended = item.EndedAt
	if item.Status != "success" && decoded.State != "failed" {
		decoded.State = "failed"
		decoded.Message = "设备脚本执行失败"
	}
	return decoded
}

func advanceReceipt(m *executionMember, rt *executionRuntime, node frozenExecutionNode, r executionRound, receipt roundReceipt, now time.Time) {
	if r.Stage == "network" && receipt.State == "cutover_pending" && (r.Phase == "apply" || r.Phase == "recover") {
		if receipt.Candidate == "" || receipt.Candidate != networkCandidate(node, r.Round) || receipt.Boot == "" {
			failMember(m, "管理网络试切换回执缺少批准的新地址")
			return
		}
		m.Candidate, m.Boot = receipt.Candidate, receipt.Boot
		m.Phase, m.State, m.Attempt = "cutover", "waiting_reconnect", 0
		deadline := now.Add(5 * time.Minute)
		m.Deadline, m.NextProbe = &deadline, nil
		m.Message = "等待通过新管理地址核验同一台服务器"
		return
	}
	if r.Phase == "cutover" || r.Phase == "cutover_rollback" {
		if receipt.State == "verified" && r.Phase == "cutover" && receipt.Boot == m.Boot {
			m.Host, m.Candidate = m.Candidate, ""
		} else if r.Phase == "cutover_rollback" && receipt.State == "failed" {
			m.Phase, m.Candidate = "apply", ""
			failMember(m, receipt.Message)
			return
		} else if m.Deadline != nil && !now.Before(*m.Deadline) {
			if r.Phase == "cutover_rollback" {
				failMember(m, "试切换超时，尚未能复核原管理路径："+receipt.Message)
				return
			}
			deadline := now.Add(90 * time.Second)
			m.Deadline, m.NextProbe = &deadline, nil
			m.Phase, m.State, m.Attempt = "cutover_rollback", "waiting_reconnect", 0
			m.Message = "新地址未通过核验，等待原管理地址恢复"
			return
		} else {
			probe := now.Add(reconnectInterval)
			m.NextProbe = &probe
			m.Message = receipt.Message
			return
		}
	}

	switch {
	case receipt.State == "failed":
		if r.Phase == "recover" {
			m.Phase = "apply"
		}
		failMember(m, receipt.Message)
		return
	case receipt.State == "unavailable" && r.Phase == "apply":
		m.Phase = "recover"
		m.State = "waiting_reconnect"
		m.Message = receipt.Message
		m.Attempt = 0
		deadline := now.Add(reconnectTimeout)
		m.Deadline = &deadline
		return
	case receipt.State == "unavailable" && r.Phase == "reboot":
		// 发出 reboot 后可能在返回前断连。只读 boot ID，不能再派一次重启。
		m.Phase = "verify"
		m.State = "waiting_reconnect"
		m.Attempt = 0
		m.Message = receipt.Message
		return
	case (receipt.State == "unavailable" || receipt.State == "waiting") && (r.Phase == "verify" || r.Phase == "recover"):
		if m.Deadline == nil {
			t := now.Add(reconnectTimeout)
			m.Deadline = &t
		}
		if !now.Before(*m.Deadline) {
			failMember(m, "等待主机恢复或核验超时："+receipt.Message)
			return
		}
		t := now.Add(reconnectInterval)
		m.NextProbe = &t
		m.State = "waiting_reconnect"
		m.Message = receipt.Message
		return
	case receipt.State != "verified" || receipt.Boot == "":
		failMember(m, "本轮未取得完整核验回执："+receipt.Message)
		return
	}
	switch r.Phase {
	case "apply", "recover", "cutover":
		reboot := receipt.Changed && r.Stage != "post"
		if r.Stage == "os" && receipt.RebootRequired != nil {
			reboot = *receipt.RebootRequired
		}
		if reboot {
			m.Boot = receipt.Boot
			m.Phase = "reboot"
			m.State = "queued"
			m.Attempt = 0
			m.Message = ""
			m.NextProbe = nil
			t := now.Add(reconnectTimeout)
			m.Deadline = &t
		} else {
			advanceMember(m, rt, node)
		}
	case "reboot":
		m.Phase = "verify"
		m.State = "waiting_reconnect"
		m.Attempt = 0
		m.NextProbe = nil
	case "verify":
		if receipt.Boot == m.Boot {
			failMember(m, "主机 boot ID 未变化")
			return
		}
		advanceMember(m, rt, node)
	default:
		failMember(m, "未知实施轮次")
	}
}
