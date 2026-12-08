package provision

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	h "keel/services/api/internal/platform/httpapi"
)

type baselineCollection struct {
	Actor      uuid.UUID   `json:"actor"`
	Deployment *uuid.UUID  `json:"deployment"`
	Batch      uuid.UUID   `json:"batch"`
	Baselines  []uuid.UUID `json:"baselines"`
	Hash       string      `json:"request_hash"`
}

const activeBaselineCollection = `EXISTS (SELECT 1 FROM kickoff.job work
 WHERE work.job_id=(x.result->>'collection_id')::uuid AND work.status IN ('queued','running'))`

func (s *Service) startBatchBaseline(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.execute")
	if err != nil {
		return err
	}
	if s.Flows == nil || s.Worker == nil {
		return iam.Unavailable
	}
	batch, err := iam.ID(r, "batch_id")
	if err != nil {
		return err
	}
	key, err := requestKey(r)
	if err != nil {
		return err
	}
	var in h.ProvisionBaselineBatchStart
	if err := iam.Decode(r, &in); err != nil {
		return err
	}
	var out h.ProvisionBaselineBatchReceipt
	if err = s.enqueueBatchBaseline(r, p, batch, key, in, nil, &out); err != nil {
		return err
	}
	iam.JSON(w, http.StatusAccepted, out)
	return nil
}

func (s *Service) enqueueBatchBaseline(r *http.Request, p *iam.Principal, batch uuid.UUID, key string, in h.ProvisionBaselineBatchStart, workbench *registrationBatch, out *h.ProvisionBaselineBatchReceipt) error {
	access := h.ProvisionBaselineStart{CredentialRef: in.CredentialRef, Username: in.Username, Port: in.Port}
	if !sortedIDs(in.TargetIds) || !normalizeBaselineAccess(&access) {
		return iam.Invalid
	}
	mode := ""
	if in.PreviewConfig != nil && *in.PreviewConfig {
		mode = "preview"
	}
	if in.ApplyPreviewId != nil {
		if mode != "" {
			return iam.Invalid
		}
		mode = "apply"
	}
	if in.SelectedChanges != nil && (mode != "apply" || len(*in.SelectedChanges) != len(in.TargetIds)) {
		return iam.Invalid
	}
	requestID := uuid.NewSHA1(batch, []byte(p.UserID.String()+":"+key))
	collection := baselineCollection{
		Actor: p.UserID, Deployment: p.DeploymentID, Batch: batch, Baselines: make([]uuid.UUID, len(in.TargetIds)), Hash: fingerprintJSON(in),
	}
	if mode == "" {
		collection.Hash = fingerprintJSON(access)
	}
	for i, target := range in.TargetIds {
		collection.Baselines[i] = uuid.NewSHA1(requestID, target[:])
	}
	payload, _ := json.Marshal(collection)
	out.Items = make([]h.ProvisionBaselineBatchItem, 0, len(in.TargetIds))
	return s.IAM.Transaction(r, "provision.baseline.batch", batch.String(), func(tx pgx.Tx) error {
		ctx := r.Context()
		if err := s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, "provision.execute", true); err != nil {
			return err
		}
		if _, err := scanBatch(tx.QueryRow(ctx, `SELECT `+batchColumns+batchJoins+` WHERE `+scopedManifest+` AND b.batch_id=$4`,
			p.TenantID, p.ProjectID, p.DeploymentID, batch)); err != nil {
			return err
		}
		job, err := s.Worker.EnqueueTx(ctx, tx, *p.TenantID, *p.ProjectID, jobs.KindProvisionBaseline, requestID.String(), payload)
		if errors.Is(err, pgx.ErrNoRows) {
			return iam.Conflict
		}
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT t.target_id,t.state,coalesce(t.config->>'implementation_management_address',host(t.report_address)),t.installed_serial,t.installed_at IS NOT NULL,t.display_name,coalesce(t.config#>'{alignment_plan,approved_settings}',t.config->'approved_settings'),(t.config->'alignment_plan')-'host_links'-'approved_settings',coalesce(t.config#>>'{bootstrap,host_key}','')
 FROM provision.install_target t WHERE t.batch_id=$1 AND t.target_id=ANY($2) ORDER BY t.target_id FOR UPDATE`, batch, in.TargetIds)
		if err != nil {
			return err
		}
		type target struct {
			id       uuid.UUID
			state    string
			host     *string
			serial   *string
			reported bool
			label    string
			settings []h.ProvisionAlignmentSetting
			plan     *alignmentPlan
			hostKey  string
		}
		targets, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (target, error) {
			var t target
			err := row.Scan(&t.id, &t.state, &t.host, &t.serial, &t.reported, &t.label, &t.settings, &t.plan, &t.hostKey)
			return t, err
		})
		if err != nil {
			return err
		}
		if len(targets) != len(in.TargetIds) {
			return iam.Missing
		}
		// 锁住目标后再查活动回采，确保不同幂等键不会为同一目标重复派发。
		existingRows, err := tx.Query(ctx, `SELECT t.target_id,x.result,x.baseline_id=ANY($3) FROM provision.baseline_run x
 JOIN provision.install_target t USING(target_id)
 WHERE t.batch_id=$1 AND x.target_id=ANY($2) AND
 (x.baseline_id=ANY($3) OR (x.result->>'state'='pending' AND `+activeBaselineCollection+`))`, batch, in.TargetIds, collection.Baselines)
		if err != nil {
			return err
		}
		type savedBaseline struct {
			target uuid.UUID
			record h.ProvisionBaselineRecord
			replay bool
		}
		existing, err := pgx.CollectRows(existingRows, func(row pgx.CollectableRow) (savedBaseline, error) {
			var saved savedBaseline
			var raw json.RawMessage
			if err := row.Scan(&saved.target, &raw, &saved.replay); err != nil {
				return saved, err
			}
			err := json.Unmarshal(raw, &saved.record)
			return saved, err
		})
		if err != nil {
			return err
		}
		byID := make(map[uuid.UUID]h.ProvisionBaselineRecord, len(existing))
		busy := make(map[uuid.UUID]bool)
		for _, saved := range existing {
			if saved.replay {
				byID[saved.record.BaselineId] = saved.record
			} else {
				busy[saved.target] = true
			}
		}
		writes := &pgx.Batch{}
		for i, t := range targets {
			record, found := byID[collection.Baselines[i]]
			if !found {
				if busy[t.id] {
					return businessFailure(409, "BASELINE_COLLECTION_ACTIVE", fmt.Sprintf("A baseline collection is already running for %s", t.label))
				}
				if t.state != "installed" || t.host == nil || t.serial == nil || !t.reported {
					return businessFailure(409, "INSTALL_FIRST_BOOT_REQUIRED", "Collect the baseline after an authenticated first-boot report")
				}
				record = freshBaseline(collection.Baselines[i])
				record.CollectionId = &job
				settings := t.settings
				var apply []h.ProvisionAlignmentSetting
				if mode == "preview" && len(settings) == 0 {
					return businessFailure(422, "NO_RELEASED_SETTINGS", "当前设备没有已发布的可实施配置项："+t.label)
				}
				if mode == "apply" {
					var release *string
					if t.plan != nil {
						x := t.plan.Release.String()
						release = &x
					}
					var raw json.RawMessage
					err := tx.QueryRow(ctx, `SELECT result->'alignment_results' FROM provision.baseline_run
 WHERE target_id=$1 AND result->>'collection_id'=$2 AND result->>'alignment_mode'='preview' AND (dispatch->>'alignment_release_id') IS NOT DISTINCT FROM $3::text
 AND result->>'state' IN ('passed','mismatch','recorded') AND jsonb_array_length(result->'alignment_results')>0`, t.id, in.ApplyPreviewId.String(), release).Scan(&raw)
					if errors.Is(err, pgx.ErrNoRows) {
						return businessFailure(409, "ALIGNMENT_PREVIEW_REQUIRED", "This device has no completed configuration preview in the selected run")
					}
					if err != nil {
						return err
					}
					if len(raw) == 0 {
						return businessFailure(422, "NO_PREVIEWED_CHANGES", "该设备无已预览的可实施差异")
					}
					var preview []h.ProvisionAlignmentResult
					if err = json.Unmarshal(raw, &preview); err != nil {
						return err
					}
					if in.SelectedChanges == nil {
						for _, r := range preview {
							if r.Status == "drift" {
								apply = append(apply, r.Setting)
							}
						}
					} else {
						indices := (*in.SelectedChanges)[t.id.String()]
						used := map[int]bool{}
						for _, idx := range indices {
							if idx < 0 || idx >= len(preview) || used[idx] || preview[idx].Status != "drift" {
								return iam.Invalid
							}
							used[idx] = true
							apply = append(apply, preview[idx].Setting)
						}
					}
					if len(apply) == 0 {
						return iam.Invalid
					}
				}
				if mode != "" {
					m := h.ProvisionBaselineRecordAlignmentMode(mode)
					record.AlignmentMode = &m
				}
				command := baselineCommand{Host: *t.host, HostKey: t.hostKey, Options: access, Mode: mode, Settings: settings, Apply: apply}
				if t.plan != nil {
					command.AlignmentRelease = &t.plan.Release
					command.Baseline = t.plan.Baseline
					command.ParameterRevision = t.plan.Revision
				}
				if workbench != nil {
					command = workbench.commands[t.id]
					if t.serial == nil || *t.serial != command.Serial || t.host == nil || *t.host != command.Host {
						writes.Queue(`INSERT INTO provision.implementation_registration(run_id,target_id,state,message) VALUES($1,$2,'failed',$3)
							ON CONFLICT(run_id,target_id) DO UPDATE SET state='failed',message=excluded.message`, workbench.run, t.id, t.label+" 首启身份或管理地址已变化，请重新确认主机")
						writes.Queue(`DELETE FROM provision.implementation_active_host l USING provision.install_target it WHERE it.target_id=$2 AND l.run_id=$1 AND l.asset_id=it.asset_id`, workbench.run, t.id)
						continue
					}
				}
				dispatch, _ := json.Marshal(command)
				result, _ := json.Marshal(record)
				writes.Queue(`INSERT INTO provision.baseline_run(baseline_id,target_id,created_by,request_hash,dispatch,result)
 VALUES($1,$2,$3,$4,$5,$6)`, record.BaselineId, t.id, p.UserID, collection.Hash, dispatch, result)
				if workbench == nil && mode == "" {
					writes.Queue(`UPDATE provision.install_target SET config=jsonb_set(config,'{discovery_task_id}',to_jsonb($2::uuid)) WHERE target_id=$1`, t.id, job)
				}
			}
			if workbench != nil {
				writes.Queue(`INSERT INTO provision.implementation_registration(run_id,target_id,baseline_id,state) VALUES($1,$2,$3,'collecting')
				   ON CONFLICT(run_id,target_id) DO UPDATE SET baseline_id=excluded.baseline_id,state='collecting',message=''
				   WHERE provision.implementation_registration.baseline_id IS NULL`, workbench.run, t.id, record.BaselineId)
			}
			out.Items = append(out.Items, h.ProvisionBaselineBatchItem{TargetId: t.id, Baseline: record})
		}
		return tx.SendBatch(ctx, writes).Close()
	})
}

func (s *Service) HandleBaselineCollection(ctx context.Context, job jobs.Job, checkpoint func(json.RawMessage) error) error {
	var input baselineCollection
	if err := json.Unmarshal(job.Payload, &input); err != nil {
		return err
	}
	actor := iam.Principal{UserID: input.Actor, TenantID: &job.TenantID, ProjectID: &job.ProjectID, DeploymentID: input.Deployment}
	rows, err := s.IAM.Pool.Query(ctx, baselineSelection+` WHERE `+scopedManifest+`
 AND t.batch_id=$4 AND x.baseline_id=ANY($5) ORDER BY t.target_id`,
		actor.TenantID, actor.ProjectID, actor.DeploymentID, input.Batch, input.Baselines)
	if err != nil {
		return err
	}
	runs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (baselineState, error) { return scanBaseline(row) })
	if err != nil || len(runs) == 0 {
		return err
	}
	pending := make([]baselineState, 0, len(runs))
	for _, run := range runs {
		if run.Record.State == "pending" {
			pending = append(pending, run)
		}
	}
	if len(pending) == 0 {
		return nil
	}
	if err := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &actor, job.ProjectID, input.Deployment, "provision.execute", true); err != nil {
		return s.finishBaselineCollectionError(ctx, checkpoint, pending, job, err)
	}
	if s.Flows == nil {
		return s.finishBaselineCollectionError(ctx, checkpoint, pending, job, iam.Unavailable)
	}
	flow := pending[0].Record.FlowBatchId
	if flow == nil {
		nodes := make([]f.ScriptBatchNode, 0, len(runs))
		for _, run := range runs {
			options := run.Command.Options
			node := f.ScriptBatchNode{AssetId: run.AssetID, DisplayName: nonempty(run.DisplayName), Host: run.Command.Host, Username: options.Username, Port: options.Port}
			node.Input = run.Command.nodeInput(run.InstalledSerial)
			nodes = append(nodes, node)
		}
		if err := checkpoint(json.RawMessage(`{"stage":"dispatch"}`)); err != nil {
			return err
		}
		ref := "provision/batches/" + input.Batch.String() + "/baseline/" + job.ID.String()
		summary, err := s.submitBaseline(ctx, actor, job.ID, ref, runs[0].Command.Options.CredentialRef, nodes)
		if err != nil {
			return s.finishBaselineCollectionError(ctx, checkpoint, pending, job, err)
		}
		flow = &summary.BatchId
		if err := checkpoint(json.RawMessage(`{"stage":"collect"}`)); err != nil {
			return err
		}
		_, err = s.IAM.Pool.Exec(ctx, `UPDATE provision.baseline_run SET result=jsonb_set(result,'{flow_batch_id}',to_jsonb($2::text))
 WHERE baseline_id=ANY($1) AND result->>'flow_batch_id' IS NULL`, input.Baselines, flow.String())
		if err != nil {
			return err
		}
		for i := range pending {
			pending[i].Record.FlowBatchId = flow
		}
	}
	results, done, err := readBaselineBatchOutput(ctx, s.Flows, actor, *flow)
	if err != nil {
		return s.finishBaselineCollectionError(ctx, checkpoint, pending, job, err)
	}
	if err := s.recordBaselineCollection(ctx, checkpoint, actor, pending, results, done); err != nil {
		return s.finishBaselineCollectionError(ctx, checkpoint, pending, job, err)
	}
	if !done {
		return jobs.ErrYield
	}
	return nil
}

// 分页按稳定资产 ID 归并。设备结束即可保存，父任务完成时补记缺少回执的设备。
func readBaselineBatchOutput(ctx context.Context, flows executionFlows, actor iam.Principal, id uuid.UUID) (map[string]f.WorkbenchBatchTarget, bool, error) {
	results := map[string]f.WorkbenchBatchTarget{}
	var cursor string
	for {
		detail, err := flows.ReadScriptBatch(ctx, actor, id, cursor, 200)
		if err != nil {
			return nil, false, err
		}
		if detail.Summary.DispatchState == "failed" {
			message := "Flows was unable to start baseline collection"
			if detail.Summary.Message != nil && *detail.Summary.Message != "" {
				message = *detail.Summary.Message
			}
			return nil, false, businessFailure(409, "BASELINE_DISPATCH_FAILED", message)
		}
		runtime := detail.Summary.Runtime
		done := (detail.Execution != nil && detail.Execution.EndedAt != nil) ||
			(runtime != nil && (runtime.Status == "success" || runtime.Status == "warning" || runtime.Status == "failed" || runtime.Status == "cancelled"))
		if detail.Progress == nil {
			return results, done, nil
		}
		for _, item := range detail.Progress.Items {
			if item.Completed {
				results[item.TargetId] = item
			}
		}
		next := detail.Progress.NextCursor
		if !detail.Progress.HasMore {
			return results, done, nil
		}
		if next == nil || *next == "" || *next == cursor {
			return nil, false, errors.New("Flows baseline results omitted their next page cursor")
		}
		cursor = *next
	}
}

type baselineCollectionResult struct {
	record    h.ProvisionBaselineRecord
	discovery *DiscoveryResult
}

func (s *Service) recordBaselineCollection(ctx context.Context, checkpoint func(json.RawMessage) error, actor iam.Principal, pending []baselineState, results map[string]f.WorkbenchBatchTarget, done bool) error {
	ids := make([]uuid.UUID, 0, len(pending))
	for _, run := range pending {
		if item, ok := results[run.AssetID.String()]; ok && item.Status == "success" {
			ids = append(ids, run.AssetID)
		}
	}
	assets := map[uuid.UUID]c.CmdbAsset{}
	if len(ids) > 0 {
		rows, err := s.Targets(ctx, actor, pending[0].PlanningRevision, ids)
		if err != nil {
			return err
		}
		for _, asset := range rows {
			assets[asset.AssetId] = asset
		}
	}
	updates := make([]baselineCollectionResult, 0, len(pending))
	for _, run := range pending {
		item, found := results[run.AssetID.String()]
		asset, known := assets[run.AssetID]
		switch {
		case found && (known || item.Status != "success"):
			record, discovery, err := compareBaselineOutput(run, item, asset)
			if err != nil {
				record = failedBaseline(run.Record, baselineErrorMessage(err))
				discovery = nil
			}
			updates = append(updates, baselineCollectionResult{record, discovery})
		case found:
			updates = append(updates, baselineCollectionResult{record: failedBaseline(run.Record, "The device is missing from the pinned planning revision")})
		case done:
			updates = append(updates, baselineCollectionResult{record: failedBaseline(run.Record, "The Flows execution ended without a device result")})
		}
	}
	return s.saveBaselineCollection(ctx, checkpoint, updates)
}

func (s *Service) finishBaselineCollectionError(ctx context.Context, checkpoint func(json.RawMessage) error, pending []baselineState, job jobs.Job, err error) error {
	var failure *iam.Failure
	if (!errors.As(err, &failure) || failure.Status >= 500) && job.Attempts < job.MaxAttempts {
		return err
	}
	updates := make([]baselineCollectionResult, 0, len(pending))
	for _, run := range pending {
		updates = append(updates, baselineCollectionResult{record: failedBaseline(run.Record, baselineErrorMessage(err))})
	}
	return s.saveBaselineCollection(ctx, checkpoint, updates)
}

func (s *Service) saveBaselineCollection(ctx context.Context, checkpoint func(json.RawMessage) error, updates []baselineCollectionResult) error {
	if len(updates) == 0 {
		return nil
	}
	if err := checkpoint(json.RawMessage(`{"stage":"reconcile"}`)); err != nil {
		return err
	}
	batch := &pgx.Batch{}
	for _, update := range updates {
		record, _ := json.Marshal(update.record)
		var discovery json.RawMessage
		if update.discovery != nil {
			discovery, _ = json.Marshal(update.discovery)
		}
		batch.Queue(`UPDATE provision.baseline_run SET result=$2,discovery=$3,collected_at=$4
 WHERE baseline_id=$1 AND result->>'state'='pending'`, update.record.BaselineId, record, discovery, update.record.CollectedAt)
	}
	return s.IAM.Pool.SendBatch(ctx, batch).Close()
}

func failedBaseline(record h.ProvisionBaselineRecord, message string) h.ProvisionBaselineRecord {
	record.State, record.Message = "failed", &message
	return record
}

func baselineErrorMessage(err error) string {
	var failure *iam.Failure
	if errors.As(err, &failure) {
		return failure.Message
	}
	return "Unable to reconcile baseline collection. Review the linked Flows task or retry collection."
}
