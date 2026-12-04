package fabric

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/cmdb"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
	fl "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
)

const collectTask = "fabric.switch_collect.v1"

type discoveryFacts interface {
	CheckNetworkDiscovery(context.Context, iam.Principal, uuid.UUID, string, string) error
	ApplyNetworkDiscovery(context.Context, iam.Principal, string, cmdb.NetworkDiscovery) (cmdb.NetworkDiscoveryResult, error)
}

func (s *Service) registerImplementation(m *http.ServeMux) {
	for path, h := range map[string]iam.Handler{"POST /fabric/tasks": s.previewTask, "GET /fabric/tasks": s.listTasks, "GET /fabric/tasks/{task_id}": s.getTask, "POST /fabric/tasks/{task_id}/launch": s.launchTask, "GET /fabric/plan/diff": s.diffPlan, "POST /fabric/plan/imports": s.importPlan, "POST /fabric/plan/imports/{import_id}/apply": s.applyPlanImport} {
		s.IAM.Route(m, strings.Replace(path, " /", " /api/v1/", 1), "", h)
	}
}
func jsonBytes(v any) []byte { b, _ := json.Marshal(v); return b }
func taskError(code, message string) error {
	return &iam.Failure{Status: 422, Code: code, Message: message}
}
func (s *Service) task(ctx context.Context, p iam.Principal, id uuid.UUID) (out f.FabricTask, err error) {
	if p.ProjectID == nil {
		return out, iam.Denied
	}
	var raw []byte
	err = s.IAM.Pool.QueryRow(ctx, `SELECT (to_jsonb(t)-ARRAY['tenant_id','deployment_id','actor_id','request_key','request_hash','next_poll_at'])||jsonb_build_object('batches',coalesce((SELECT jsonb_agg(to_jsonb(b)-'task_id' ORDER BY batch_id) FROM fabric.task_batch b WHERE b.task_id=t.task_id),'[]'::jsonb),'targets',coalesce((SELECT jsonb_agg(to_jsonb(x)-'task_id' ORDER BY asset_id) FROM fabric.task_target x WHERE x.task_id=t.task_id),'[]'::jsonb)) FROM fabric.implementation_task t WHERE task_id=$1 AND tenant_id=$2 AND project_id=$3 AND deployment_id IS NOT DISTINCT FROM $4::uuid`, id, p.TenantID, p.ProjectID, p.DeploymentID).Scan(&raw)
	if err == nil {
		err = json.Unmarshal(raw, &out)
	} else if err == pgx.ErrNoRows {
		err = iam.Missing
	}
	return
}
func (s *Service) previewTask(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.scope(r, "fabric.configure", true); err != nil {
		return err
	}
	if s.Jobs == nil {
		return iam.Unavailable
	}
	var in f.FabricTaskPreview
	if iam.Decode(r, &in) != nil || len(in.TargetAssets) == 0 {
		return iam.Invalid
	}
	if in.BatchSize == 0 {
		in.BatchSize = 20
	}
	if in.BatchSize < 1 || in.BatchSize > 200 {
		return iam.Invalid
	}
	if in.TaskKey != collectTask {
		return taskError("FABRIC_TASK_UNSUPPORTED", "This task has no implemented Fabric result adapter")
	}
	actor := *iam.Current(r)
	workspace, err := s.workspace(r.Context(), actor)
	if err != nil {
		return err
	}
	if in.WorkspaceRevision != workspace.Revision {
		return iam.Conflict
	}
	plan, err := s.plan(r.Context(), workspace)
	if err != nil {
		return err
	}
	if in.PlanRevision != 0 && in.PlanRevision != plan.Revision {
		return iam.Conflict
	}
	ids, err := s.CMDB.FabricDeviceIDs(r.Context(), actor, workspace.CmdbRevisionId, workspace.KickoffReleaseId, workspace.IpPlanRevisionId)
	if err != nil {
		return err
	}
	allowed := map[uuid.UUID]bool{}
	for _, id := range ids {
		allowed[id] = true
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range in.TargetAssets {
		if !allowed[id] || seen[id] {
			return taskError("TASK_TARGET_SCOPE_MISMATCH", "Targets must be distinct stable devices in the accepted Network Input")
		}
		seen[id] = true
	}
	definition, binding, err := s.Jobs.TaskBinding(r.Context(), actor, in.TaskKey, in.Parameters)
	if err != nil {
		return err
	}
	if definition.Domain != "fabric" || definition.InputSchemaVersion != in.InputSchemaVersion {
		return iam.Invalid
	}
	var parameters f.FabricCollectParameters
	if json.Unmarshal(jsonBytes(in.Parameters), &parameters) != nil {
		return iam.Invalid
	}
	mapped := map[uuid.UUID]bool{}
	for _, target := range parameters.Targets {
		if !seen[target.AssetId] || mapped[target.AssetId] {
			return taskError("TASK_PARAMETERS_SCOPE_MISMATCH", "Each connection target must match one selected CI exactly")
		}
		mapped[target.AssetId] = true
	}
	unsupported := map[uuid.UUID]string{}
	// Validate bounded canonical chunks; do not fetch ports/templates or a full project graph for preview.
	for start := 0; start < len(in.TargetAssets); start += 200 {
		devices, err := s.CMDB.FabricDevices(r.Context(), actor, workspace.CmdbRevisionId, workspace.KickoffReleaseId, workspace.IpPlanRevisionId, in.TargetAssets[start:min(start+200, len(in.TargetAssets))])
		if err != nil {
			return err
		}
		for _, device := range devices {
			supported := false
			for _, kind := range definition.TargetTypes {
				if kind == device.AssetType {
					supported = true
				}
			}
			if !supported {
				unsupported[device.CiId] = "Task does not support device type: " + device.AssetType
			}
		}
	}
	for id := range seen {
		if unsupported[id] == "" && !mapped[id] {
			return taskError("TASK_MANAGEMENT_ENDPOINT_REQUIRED", "Provide a management endpoint for each applicable device")
		}
	}
	if len(unsupported) == len(seen) {
		return taskError("TASK_TARGET_UNSUPPORTED", "The selected task has no applicable target; choose a supported device type")
	}
	key := r.Header.Get("Idempotency-Key")
	if key == "" || len(key) > 128 {
		return iam.Invalid
	}
	fingerprint := fmt.Sprintf("%x", iam.Digest(string(jsonBytes(in))))
	var id uuid.UUID
	err = s.IAM.Transaction(r, "fabric.task.preview", workspace.WorkspaceId.String(), func(tx pgx.Tx) error {
		if _, e := tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, workspace.ProjectId.String()+actor.UserID.String()+key); e != nil {
			return e
		}
		var old string
		e := tx.QueryRow(r.Context(), `SELECT task_id,request_hash FROM fabric.implementation_task WHERE project_id=$1 AND actor_id=$2 AND request_key=$3`, workspace.ProjectId, actor.UserID, key).Scan(&id, &old)
		if e == nil {
			if old != fingerprint {
				return iam.Conflict
			}
			return nil
		}
		if e != pgx.ErrNoRows {
			return e
		}
		id = uuid.New()
		_, e = tx.Exec(r.Context(), `INSERT INTO fabric.implementation_task(task_id,tenant_id,project_id,deployment_id,workspace_id,workspace_revision,plan_revision,task_key,input_schema_version,parameters,flow_id,flow_revision,binding_revision,actor_id,request_key,request_hash) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`, id, actor.TenantID, workspace.ProjectId, workspace.DeploymentId, workspace.WorkspaceId, workspace.Revision, in.PlanRevision, in.TaskKey, in.InputSchemaVersion, in.Parameters, binding.FlowId, binding.FlowRevision, binding.BindingRevision, actor.UserID, key, fingerprint)
		if e != nil {
			return e
		}
		targets := []uuid.UUID{}
		records := make([][]any, 0, len(parameters.Targets))
		for _, asset := range in.TargetAssets {
			status, message := "pending", ""
			if reason := unsupported[asset]; reason != "" {
				status, message = "unsupported", reason
			} else {
				targets = append(targets, asset)
			}
			records = append(records, []any{id, asset, status, message})
		}
		if _, e = tx.CopyFrom(r.Context(), pgx.Identifier{"fabric", "task_target"}, []string{"task_id", "asset_id", "status", "message"}, pgx.CopyFromRows(records)); e != nil {
			return e
		}

		sort.Slice(targets, func(i, j int) bool { return targets[i].String() < targets[j].String() })
		for start := 0; start < len(targets); start += in.BatchSize {
			if _, e = tx.Exec(r.Context(), `INSERT INTO fabric.task_batch(batch_id,task_id,target_assets) VALUES($1,$2,$3)`, uuid.New(), id, targets[start:min(start+in.BatchSize, len(targets))]); e != nil {
				return e
			}
		}
		iam.Audit(r, nil, map[string]any{"task_id": id, "target_count": len(targets), "flow_revision": binding.FlowRevision, "binding_revision": binding.BindingRevision})
		return nil
	})
	if err != nil {
		return err
	}
	out, err := s.task(r.Context(), actor, id)
	if err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) getTask(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.scope(r, "fabric.read", false); err != nil {
		return err
	}
	id, err := iam.ID(r, "task_id")
	if err != nil {
		return err
	}
	out, err := s.task(r.Context(), *iam.Current(r), id)
	if err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) launchTask(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.scope(r, "fabric.configure", true); err != nil {
		return err
	}
	id, err := iam.ID(r, "task_id")
	if err != nil {
		return err
	}
	var in f.FabricLaunchTask
	if iam.Decode(r, &in) != nil || in.ExpectedState != "preview" {
		return iam.Invalid
	}
	actor := *iam.Current(r)
	if _, err = s.task(r.Context(), actor, id); err != nil {
		return err
	}
	err = s.IAM.Transaction(r, "fabric.task.launch", id.String(), func(tx pgx.Tx) error {
		_, e := tx.Exec(r.Context(), `UPDATE fabric.implementation_task SET state='submitted',updated_at=now(),next_poll_at=now() WHERE task_id=$1 AND state='preview'`, id)
		iam.Audit(r, nil, map[string]any{"task_id": id})
		return e
	})
	if err != nil {
		return err
	}
	out, err := s.task(r.Context(), actor, id)
	if err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) listTasks(w http.ResponseWriter, r *http.Request) error {
	project, err := s.scope(r, "fabric.read", false)
	if err != nil {
		return err
	}
	p := iam.Current(r)
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		limit, err = strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > 200 {
			return iam.Invalid
		}
	}
	binding := base64.RawURLEncoding.EncodeToString(iam.Digest(project.String() + depString(p.DeploymentID) + p.UserID.String() + strconv.Itoa(limit)))
	after := uuid.Nil
	var before *time.Time
	if raw := r.URL.Query().Get("cursor"); raw != "" {
		bytes, e := base64.RawURLEncoding.DecodeString(raw)
		if e != nil {
			return iam.Invalid
		}
		parts := strings.SplitN(string(bytes), ":", 2)
		if len(parts) != 2 || parts[0] != binding {
			return iam.Conflict
		}
		position := strings.SplitN(parts[1], "|", 2)
		if len(position) != 2 {
			return iam.Invalid
		}
		at, e := time.Parse(time.RFC3339Nano, position[0])
		if e != nil {
			return iam.Invalid
		}
		before = &at
		after, e = uuid.Parse(position[1])
		if e != nil {
			return iam.Invalid
		}
	}
	rows, err := s.IAM.Pool.Query(r.Context(), `WITH page AS(SELECT task_id,task_key,state,created_at,updated_at FROM fabric.implementation_task WHERE project_id=$1 AND deployment_id IS NOT DISTINCT FROM $2::uuid AND ($3::timestamptz IS NULL OR (created_at,task_id)<($3,$4)) ORDER BY created_at DESC,task_id DESC LIMIT $5)
 SELECT t.task_id,t.task_key,t.state,c.total,c.collected,c.failed,t.created_at,t.updated_at FROM page t CROSS JOIN LATERAL(SELECT count(*) total,count(*) FILTER(WHERE status='collected') collected,count(*) FILTER(WHERE status IN('failed','identity_conflict','unsupported')) failed FROM fabric.task_target x WHERE x.task_id=t.task_id)c ORDER BY t.created_at DESC,t.task_id DESC`, project, p.DeploymentID, before, after, limit+1)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := f.FabricTaskPage{Items: []f.FabricTaskSummary{}}
	for rows.Next() {
		var v f.FabricTaskSummary
		if err = rows.Scan(&v.TaskId, &v.TaskKey, &v.State, &v.TargetCount, &v.CollectedCount, &v.FailedCount, &v.CreatedAt, &v.UpdatedAt); err != nil {
			return err
		}
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		out.Items = append(out.Items, v)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if out.HasMore {
		value := base64.RawURLEncoding.EncodeToString([]byte(binding + ":" + out.Items[len(out.Items)-1].CreatedAt.Format(time.RFC3339Nano) + "|" + out.Items[len(out.Items)-1].TaskId.String()))
		out.NextCursor = &value
	}
	iam.JSON(w, 200, out)
	return nil
}

// Run reconciles Fabric business results only. Kestra remains the sole device/task
// executor. Persisted tasks are resumed after navigation or process restart.
func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.reconcileConfigurationReadbacks(ctx); err != nil {
				slog.Error("fabric_configuration_readback", "error", err)
			}
			if err := s.reconcileConfigurations(ctx); err != nil {
				slog.Error("fabric_configuration_reconcile", "error", err)
			}
			if err := s.reconcileZTPWorkflow(ctx); err != nil {
				slog.Error("fabric_ztp_workflow", "error", err)
			}
			if err := s.reconcileZTPPending(ctx); err != nil {
				slog.Error("fabric_ztp_reconcile", "error", err)
			}
			rows, err := s.IAM.Pool.Query(ctx, `WITH due AS(SELECT task_id FROM fabric.implementation_task WHERE state='submitted' AND next_poll_at<=now() ORDER BY next_poll_at,task_id LIMIT 20 FOR UPDATE SKIP LOCKED) UPDATE fabric.implementation_task t SET next_poll_at=now()+interval '10 seconds' FROM due WHERE due.task_id=t.task_id RETURNING t.task_id,t.tenant_id,t.project_id,t.deployment_id,t.actor_id`)
			if err != nil {
				slog.Error("fabric_result_reconcile", "error", err)
				continue
			}
			type pending struct {
				id uuid.UUID
				p  iam.Principal
			}
			queue := []pending{}
			for rows.Next() {
				var item pending
				var tenant, project uuid.UUID
				if rows.Scan(&item.id, &tenant, &project, &item.p.DeploymentID, &item.p.UserID) == nil {
					item.p.TenantID = &tenant
					item.p.ProjectID = &project
					queue = append(queue, item)
				}
			}
			rows.Close()
			for _, item := range queue {
				if ctx.Err() != nil {
					return
				}
				if err = s.ReconcileTask(ctx, item.p, item.id); err != nil {
					_, _ = s.IAM.Pool.Exec(ctx, `UPDATE fabric.implementation_task SET message=$2,updated_at=now() WHERE task_id=$1`, item.id, err.Error())
					slog.Warn("fabric_result_pending", "task_id", item.id, "error", err)
				}
			}
		}
	}
}
func (s *Service) ReconcileTask(ctx context.Context, p iam.Principal, id uuid.UUID) error {
	if s.Jobs == nil {
		return iam.Unavailable
	}
	task, err := s.task(ctx, p, id)
	if err != nil {
		return err
	}
	if task.State != "submitted" {
		return nil
	}
	var release uuid.UUID
	err = s.IAM.Pool.QueryRow(ctx, `SELECT kickoff_release_id FROM fabric.input_snapshot WHERE workspace_id=$1 AND revision=$2`, task.WorkspaceId, task.WorkspaceRevision).Scan(&release)
	if err != nil {
		return err
	}
	var parameters f.FabricCollectParameters
	if err = json.Unmarshal(jsonBytes(task.Parameters), &parameters); err != nil {
		return err
	}
	pending := false
	type neighbors struct {
		device    f.FabricCollectedDevice
		execution uuid.UUID
	}
	collected := []neighbors{}
	for _, batch := range task.Batches {
		var ex fl.KeelExecution
		if batch.ExecutionId == nil {
			targets := []f.FabricTaskTargetInput{}
			selected := map[uuid.UUID]bool{}
			for _, id := range batch.TargetAssets {
				selected[id] = true
			}
			for _, v := range parameters.Targets {
				if selected[v.AssetId] {
					targets = append(targets, v)
				}
			}
			var input map[string]any
			_ = json.Unmarshal(jsonBytes(f.FabricCollectParameters{SshPrivateKeySecret: parameters.SshPrivateKeySecret, Targets: targets}), &input)
			binding := task.BindingRevision
			ex, err = s.Jobs.LaunchAutoJob(ctx, p, "fabric:"+batch.BatchId.String(), fl.AutoJobLaunch{RequestId: batch.BatchId, TaskKey: task.TaskKey, InputSchemaVersion: task.InputSchemaVersion, Parameters: input, TargetAssets: batch.TargetAssets, SourceReleaseId: &release, ExpectedBindingRevision: &binding})
			if err != nil {
				if failure, ok := err.(*iam.Failure); ok && (failure.Status == 403 || failure.Status == 409 || failure.Status == 422) {
					_, e := s.IAM.Pool.Exec(ctx, `UPDATE fabric.implementation_task SET state='needs_attention',message=$2,updated_at=now() WHERE task_id=$1`, id, failure.Message)
					return e
				}
				return err
			}
			batch.ExecutionId = &ex.KeelExecutionId
			if _, err = s.IAM.Pool.Exec(ctx, `UPDATE fabric.task_batch SET execution_id=$2 WHERE batch_id=$1 AND execution_id IS NULL`, batch.BatchId, ex.KeelExecutionId); err != nil {
				return err
			}
		} else {
			ex, err = s.Jobs.ReadExecution(ctx, p, *batch.ExecutionId)
			if err != nil {
				return err
			}
		}
		switch ex.Status {
		case "success", "warning":
			results, issues := decodeDeviceResults[f.FabricCollectedDevice](ex.Outputs, "fabric.collection.output.v1", "collection-result", batch.TargetAssets)
			for asset, message := range issues {
				if _, e := s.IAM.Pool.Exec(ctx, `UPDATE fabric.task_target SET status='failed',message=$3 WHERE task_id=$1 AND asset_id=$2 AND status='pending'`, id, asset, message); e != nil {
					return e
				}
			}
			for _, device := range results {
				if device.Status == "success" {
					collected = append(collected, neighbors{device, ex.KeelExecutionId})
				}
				if err = s.applyCollectedDevice(ctx, p, task, ex, device); err != nil {
					if failure, ok := err.(*iam.Failure); ok && (failure.Status == 400 || failure.Status == 403 || failure.Status == 404 || failure.Status == 409 || failure.Status == 422) {
						_, updateErr := s.IAM.Pool.Exec(ctx, `UPDATE fabric.task_target SET status='failed',message=$3 WHERE task_id=$1 AND asset_id=$2`, id, device.AssetId, failure.Message)
						if updateErr != nil {
							return updateErr
						}
					} else {
						pending = true
						_, _ = s.IAM.Pool.Exec(ctx, `UPDATE fabric.task_target SET message=$3 WHERE task_id=$1 AND asset_id=$2`, id, device.AssetId, err.Error())
					}
				}
			}
		case "failed", "cancelled":
			if err = s.failBatch(ctx, id, batch, string(ex.Status)+": "+ex.NativeState); err != nil {
				return err
			}
		default:
			pending = true
		}
	}
	if !pending {
		// Materialize every target endpoint first, then resolve exact adjacency identities.
		// This avoids depending on target/batch iteration order and never creates Cables.
		facts, ok := s.CMDB.(discoveryFacts)
		if !ok {
			return iam.Unavailable
		}
		for _, entry := range collected {
			if len(entry.device.Neighbors) == 0 {
				continue
			}
			var status string
			if err = s.IAM.Pool.QueryRow(ctx, `SELECT status FROM fabric.task_target WHERE task_id=$1 AND asset_id=$2`, id, entry.device.AssetId).Scan(&status); err != nil {
				return err
			}
			if status != "collected" {
				continue
			}
			input := cmdb.NetworkDiscovery{AssetID: entry.device.AssetId, ExecutionID: entry.execution, ObservedAt: entry.device.ObservedAt, CollectorVersion: "cumulus-readonly.v1"}
			for _, n := range entry.device.Neighbors {
				input.Neighbors = append(input.Neighbors, cmdb.NetworkDiscoveredNeighbor{LocalName: n.LocalInterface, RemoteChassis: n.RemoteChassisId, RemotePort: n.RemotePortName, Protocol: string(n.Protocol)})
			}
			result, e := facts.ApplyNetworkDiscovery(ctx, p, "fabric:"+entry.execution.String()+":"+entry.device.AssetId.String()+":neighbors", input)
			if e != nil {
				return e
			}
			if len(result.Warnings) > 0 {
				_, err = s.IAM.Pool.Exec(ctx, `UPDATE fabric.task_target SET message=$3 WHERE task_id=$1 AND asset_id=$2`, id, entry.device.AssetId, strings.Join(result.Warnings, "; "))
				if err != nil {
					return err
				}
			}
		}
		_, err = s.IAM.Pool.Exec(ctx, `UPDATE fabric.implementation_task SET state=CASE WHEN EXISTS(SELECT 1 FROM fabric.task_target WHERE task_id=$1 AND status IN('failed','identity_conflict','unsupported')) THEN 'needs_attention' ELSE 'reconciled' END,message=NULL,updated_at=now() WHERE task_id=$1 AND NOT EXISTS(SELECT 1 FROM fabric.task_target WHERE task_id=$1 AND status='pending')`, id)
	}
	return err
}
func validateCollectionMembers(ids []uuid.UUID, devices []f.FabricCollectedDevice) error {
	allowed := map[uuid.UUID]bool{}
	for _, id := range ids {
		allowed[id] = true
	}
	seen := map[uuid.UUID]bool{}
	for _, d := range devices {
		if !allowed[d.AssetId] || seen[d.AssetId] {
			return taskError("COLLECTION_TARGET_MISMATCH", "Collector output does not match the submitted stable CI targets")
		}
		seen[d.AssetId] = true
	}
	if len(seen) != len(allowed) {
		return taskError("COLLECTION_TARGET_INCOMPLETE", "Collector output omitted one or more submitted targets")
	}
	return nil
}
func (s *Service) failBatch(ctx context.Context, id uuid.UUID, batch f.FabricTaskBatch, message string) error {
	_, err := s.IAM.Pool.Exec(ctx, `UPDATE fabric.task_target SET status='failed',message=$3 WHERE task_id=$1 AND asset_id=ANY($2) AND status='pending'`, id, batch.TargetAssets, message)
	return err
}
func (s *Service) applyCollectedDevice(ctx context.Context, p iam.Principal, task f.FabricTask, ex fl.KeelExecution, device f.FabricCollectedDevice) error {
	var status string
	if err := s.IAM.Pool.QueryRow(ctx, `SELECT status FROM fabric.task_target WHERE task_id=$1 AND asset_id=$2`, task.TaskId, device.AssetId).Scan(&status); err != nil {
		return err
	}
	if status != "pending" {
		return nil
	}
	if device.Status != "success" {
		message := "Device collection failed"
		if device.Error != nil {
			message = *device.Error
		}
		state := "failed"
		if device.Status == "unsupported" {
			state = "unsupported"
		}
		_, err := s.IAM.Pool.Exec(ctx, `UPDATE fabric.task_target SET status=$3,message=$4 WHERE task_id=$1 AND asset_id=$2`, task.TaskId, device.AssetId, state, message)
		return err
	}
	facts, ok := s.CMDB.(discoveryFacts)
	if !ok {
		return iam.Unavailable
	}
	text := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	if device.SerialNumber == nil && device.Hostname == nil && device.NosVersion == nil && len(device.Interfaces) == 0 {
		return taskError("EMPTY_DISCOVERY_RESULT", "Successful execution returned no readable device information")
	}
	if err := facts.CheckNetworkDiscovery(ctx, p, device.AssetId, text(device.Manufacturer), text(device.SerialNumber)); err != nil {
		if f, ok := err.(*iam.Failure); ok && f.Code == "DISCOVERY_IDENTITY_CONFLICT" {
			_, e := s.IAM.Pool.Exec(ctx, `UPDATE fabric.task_target SET status='identity_conflict',message=$3 WHERE task_id=$1 AND asset_id=$2`, task.TaskId, device.AssetId, f.Message)
			return e
		}
		return err
	}
	// Discovery + stable CI association is sufficient for implementation-in-progress.
	// Fact reconciliation can retry independently without rerunning commands or undoing onboarding.
	record, e := s.recordOnboarding(ctx, p, task, ex.KeelExecutionId, device.AssetId)
	if e != nil {
		return e
	}
	input := cmdb.NetworkDiscovery{AssetID: device.AssetId, ExecutionID: ex.KeelExecutionId, ObservedAt: device.ObservedAt, CollectorVersion: "cumulus-readonly.v1", Manufacturer: text(device.Manufacturer), Serial: text(device.SerialNumber), NOSVersion: text(device.NosVersion)}
	input.CumulusPanelPorts = strings.EqualFold(text(device.NosName), "Cumulus Linux")
	for _, iface := range device.Interfaces {
		rec := cm.CmdbInterfaceRecord{Name: iface.Name, InterfaceKind: string(iface.Kind), NetworkPurpose: "unknown", MacAddress: iface.MacAddress}
		endpoint := cmdb.NetworkDiscoveredEndpoint{Interface: rec, OperState: string(iface.OperState), OperSpeedBPS: int64Pointer(iface.OperSpeedBps)}
		if iface.PhysicalPort && (iface.Kind == "ethernet" || iface.Kind == "infiniband") {
			endpoint.PhysicalPort = &cm.CmdbPortRecord{Name: iface.Name, PortKind: string(iface.Kind), SupportedSpeedBps: iface.SupportedSpeedBps}
		}
		input.Endpoints = append(input.Endpoints, endpoint)
	}
	result, err := facts.ApplyNetworkDiscovery(ctx, p, "fabric:"+ex.KeelExecutionId.String()+":"+device.AssetId.String(), input)
	if err != nil {
		return err
	}
	warnings := append(append([]string{}, device.Warnings...), result.Warnings...)
	var message *string
	if len(warnings) > 0 {
		v := strings.Join(warnings, "; ")
		message = &v
	}
	evidence := "keel://flows/executions/" + ex.KeelExecutionId.String() + "/devices/" + device.AssetId.String()
	_, err = s.IAM.Pool.Exec(ctx, `UPDATE fabric.task_target SET status='collected',message=$3,observed_at=$4,evidence_ref=$5,fact_count=$6,onboarding_record_id=$7,engineering_result=$8 WHERE task_id=$1 AND asset_id=$2`, task.TaskId, device.AssetId, message, device.ObservedAt, evidence, result.FactCount, record, jsonBytes(device))
	return err
}
func (s *Service) recordOnboarding(ctx context.Context, p iam.Principal, task f.FabricTask, execution, asset uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := s.IAM.Pool.QueryRow(ctx, `SELECT record_id FROM fabric.device_progress_record WHERE tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid AND asset_id=$4 ORDER BY source_version DESC LIMIT 1`, p.TenantID, p.ProjectID, p.DeploymentID, asset).Scan(&id)
	if err == nil {
		return id, nil
	}
	if err != pgx.ErrNoRows {
		return id, err
	}
	id = uuid.New()
	evidence := "keel://flows/executions/" + execution.String() + "/devices/" + asset.String()
	_, err = s.IAM.Pool.Exec(ctx, `INSERT INTO fabric.device_progress_record(record_id,tenant_id,project_id,deployment_id,asset_id,workspace_id,workspace_revision,plan_revision,task_id,execution_id,state,evidence_ref) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,'network_implementing',$11) ON CONFLICT(task_id,asset_id,state) DO NOTHING`, id, p.TenantID, p.ProjectID, p.DeploymentID, asset, task.WorkspaceId, task.WorkspaceRevision, task.PlanRevision, task.TaskId, execution, evidence)
	if err != nil {
		return id, err
	}
	err = s.IAM.Pool.QueryRow(ctx, `SELECT record_id FROM fabric.device_progress_record WHERE task_id=$1 AND asset_id=$2 AND state='network_implementing'`, task.TaskId, asset).Scan(&id)
	return id, err
}
func (s *Service) DeliveryProgress(ctx context.Context, p iam.Principal, project uuid.UUID, dep *uuid.UUID, ids []uuid.UUID) ([]cm.CmdbProjectDeliveryProgress, error) {
	if err := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, project, dep, "cmdb.assets.read", false); err != nil {
		return nil, err
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT DISTINCT ON(asset_id) asset_id,state,record_id,source_version,occurred_at,task_id FROM fabric.device_progress_record WHERE tenant_id=$1 AND project_id=$2 AND ($3::uuid IS NULL OR deployment_id=$3) AND asset_id=ANY($4) ORDER BY asset_id,source_version DESC`, p.TenantID, project, dep, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	known := map[uuid.UUID]cm.CmdbProjectDeliveryProgress{}
	for rows.Next() {
		var v cm.CmdbProjectDeliveryProgress
		v.ProjectId = project
		if err = rows.Scan(&v.AssetId, &v.State, &v.SourceRecordId, &v.SourceVersion, &v.UpdatedAt, &v.TaskId); err != nil {
			return nil, err
		}
		known[v.AssetId] = v
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	out := make([]cm.CmdbProjectDeliveryProgress, 0, len(ids))
	for _, id := range ids {
		v, ok := known[id]
		if !ok {
			v = cm.CmdbProjectDeliveryProgress{ProjectId: project, AssetId: id, State: "planning"}
		}
		out = append(out, v)
	}
	return out, nil
}

func int64Pointer(v *int) *int64 {
	if v == nil {
		return nil
	}
	n := int64(*v)
	return &n
}
