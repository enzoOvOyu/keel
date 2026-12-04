package fabric

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/cmdb"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
	fl "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
	"net/http"
	"reflect"
	"strings"
)

type configurationBatch struct {
	Index      int
	Parameters f.FabricConfigJobParameters
	Assets     []uuid.UUID
	Execution  *uuid.UUID
	TaskKey    string
	Round      int
	Binding    int
}

func (s *Service) configurationBatches(ctx context.Context, p iam.Principal, id uuid.UUID, dry bool) (batches []configurationBatch, release uuid.UUID, e error) {
	var secret string
	var round, binding int
	var task string
	var submitted *int
	var selected []uuid.UUID
	e = s.IAM.Pool.QueryRow(ctx, `SELECT c.ssh_private_key_secret,i.kickoff_release_id,c.execution_task_key,c.submitted_command_revision,c.submitted_asset_ids,c.readback_round,c.readback_binding_revision FROM fabric.configuration_changeset c JOIN fabric.input_snapshot i ON i.workspace_id=c.workspace_id AND i.revision=c.workspace_revision WHERE c.changeset_id=$1 AND c.tenant_id=$2 AND c.project_id=$3 AND c.deployment_id IS NOT DISTINCT FROM $4::uuid`, id, p.TenantID, p.ProjectID, p.DeploymentID).Scan(&secret, &release, &task, &submitted, &selected, &round, &binding)
	if e != nil {
		return
	}
	commandSQL, predicate := "t.commands", "t.eligible"
	if dry {
		task = configurationTask
		predicate = "t.status<>'unsupported' AND t.host<>'' AND t.username<>''"
	} else if submitted != nil {
		commandSQL = "m.commands"
		predicate = "t.asset_id=ANY($3::uuid[])"
	}
	query := `SELECT t.asset_id,t.host,t.port,t.username,t.configuration,` + commandSQL + `,t.port_names,t.expected_serial,t.expected_management_mac,t.execution_id,p.adapter,p.nos_version_prefix FROM fabric.configuration_target t JOIN fabric.configuration_changeset c ON c.changeset_id=t.changeset_id` + configurationTargetProfileJoin + ` LEFT JOIN fabric.configuration_command_target m ON m.changeset_id=t.changeset_id AND m.revision=$2 AND m.asset_id=t.asset_id WHERE t.changeset_id=$1 AND ` + predicate + ` ORDER BY t.asset_id`
	if dry || submitted == nil {
		query += ` /* bounded configuration artifact */`
		predicate = ""
	}
	args := []any{id, submitted}
	if !dry && submitted != nil {
		args = append(args, selected)
	}
	rows, e := s.IAM.Pool.Query(ctx, query, args...)
	if e != nil {
		return nil, release, e
	}
	defer rows.Close()
	for rows.Next() {
		var target f.FabricConfigJobTarget
		var config, commands, names []byte
		var execution *uuid.UUID
		if e = rows.Scan(&target.AssetId, &target.Host, &target.Port, &target.Username, &config, &commands, &names, &target.ExpectedSerial, &target.ExpectedManagementMac, &execution, &target.Adapter, &target.NosVersionPrefix); e != nil {
			return nil, release, e
		}
		if dry {
			execution = nil
		}
		if e = json.Unmarshal(config, &target.ExpectedConfiguration); e != nil {
			return nil, release, e
		}
		if e = json.Unmarshal(commands, &target.Commands); e != nil {
			return nil, release, e
		}
		if e = json.Unmarshal(names, &target.PortNames); e != nil {
			return nil, release, e
		}
		if len(batches) == 0 || len(batches[len(batches)-1].Assets) == 200 {
			batches = append(batches, configurationBatch{Index: len(batches), TaskKey: task, Round: round, Binding: binding, Parameters: f.FabricConfigJobParameters{SshPrivateKeySecret: secret, Targets: []f.FabricConfigJobTarget{}}, Assets: []uuid.UUID{}, Execution: execution})
		}
		b := &batches[len(batches)-1]
		if !reflect.DeepEqual(b.Execution, execution) {
			return nil, release, iam.Conflict
		}
		b.Assets = append(b.Assets, target.AssetId)
		b.Parameters.Targets = append(b.Parameters.Targets, target)
	}
	return batches, release, rows.Err()
}
func configBatchRequest(id uuid.UUID, b configurationBatch, release uuid.UUID, binding int, dry bool) (string, fl.AutoJobLaunch) {
	mode := "apply"
	if dry {
		mode = "dry-run"
	}
	if dry && b.Round > 0 {
		mode = fmt.Sprintf("readback-%d", b.Round)
	}
	request := uuid.NewSHA1(id, []byte(fmt.Sprintf("%s:%d", mode, b.Index)))
	if dry && b.Binding > 0 {
		binding = b.Binding
	}
	task := b.TaskKey
	if task == "" {
		task = configurationTask
	}
	parameters := map[string]any{}
	_ = json.Unmarshal(jsonBytes(b.Parameters), &parameters)
	return "fabric-config:" + request.String(), fl.AutoJobLaunch{RequestId: request, TaskKey: task, InputSchemaVersion: "fabric.configuration.input.v1", Parameters: parameters, TargetAssets: b.Assets, SourceReleaseId: &release, ConfigArtifactId: &id, ExpectedBindingRevision: &binding, DryRun: &dry}
}

// ValidateConfigurationArtifact is the only approval/artifact boundary exposed to
// Flows. Exact target parameters and a fixed idempotency key prevent replay under
// a different key or arbitrary commands through the public common Auto Jobs API.
func (s *Service) ValidateConfigurationArtifact(ctx context.Context, p iam.Principal, domain string, id uuid.UUID, key string, in fl.AutoJobLaunch) error {
	if domain != "fabric" {
		return taskError("ARTIFACT_OWNER_UNSUPPORTED", "This artifact is not owned by the requested module")
	}
	v, e := s.changeSet(ctx, p, id)
	if e != nil {
		return e
	}
	dry := in.DryRun != nil && *in.DryRun
	if !dry && v.State != "submitted" && v.State != "verified" && v.State != "needs_attention" {
		return taskError("CONFIGURATION_NOT_APPROVED", "An approved submitted configuration artifact is required")
	}
	if !dry {
		var direct bool
		if e = s.IAM.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM fabric.engineering_dispatch d WHERE changeset_id=$1
			AND NOT EXISTS(SELECT 1 FROM fabric.configuration_dry_run r WHERE r.engineering_dispatch_id=d.dispatch_id))`, id).Scan(&direct); e != nil {
			return e
		}
		if direct {
			return taskError("CONFIGURATION_ARTIFACT_MISMATCH", "This configuration is already assigned to an engineering task")
		}
	}
	batches, release, e := s.configurationBatches(ctx, p, id, dry)
	if e != nil {
		return e
	}
	for _, b := range batches {
		expectedKey, want := configBatchRequest(id, b, release, v.BindingRevision, dry)
		if key == expectedKey && string(jsonBytes(in)) == string(jsonBytes(want)) {
			return nil
		}
	}
	return taskError("CONFIGURATION_ARTIFACT_MISMATCH", "Execution must use the artifact's exact original targets, approved parameters, binding and idempotency key")
}
func (s *Service) reconcileConfigurations(ctx context.Context) error {
	rows, e := s.IAM.Pool.Query(ctx, `WITH due AS(SELECT changeset_id FROM fabric.configuration_changeset WHERE state='submitted' AND next_poll_at<=now() ORDER BY next_poll_at,changeset_id LIMIT 10 FOR UPDATE SKIP LOCKED) UPDATE fabric.configuration_changeset c SET next_poll_at=now()+interval '10 seconds' FROM due WHERE c.changeset_id=due.changeset_id RETURNING c.changeset_id,c.tenant_id,c.project_id,c.deployment_id,c.launched_by`)
	if e != nil {
		return e
	}
	type pending struct {
		id uuid.UUID
		p  iam.Principal
	}
	queue := []pending{}
	for rows.Next() {
		var v pending
		var tenant, project uuid.UUID
		if e = rows.Scan(&v.id, &tenant, &project, &v.p.DeploymentID, &v.p.UserID); e != nil {
			rows.Close()
			return e
		}
		v.p.TenantID = &tenant
		v.p.ProjectID = &project
		queue = append(queue, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	for _, v := range queue {
		if e = s.ReconcileConfiguration(ctx, v.p, v.id); e != nil {
			// Device execution IDs are durable. A storage/CMDB retry does not resubmit commands.
			_, _ = s.IAM.Pool.Exec(ctx, `UPDATE fabric.configuration_target SET message=$2 WHERE changeset_id=$1 AND status IN('ready','unchanged','pending')`, v.id, e.Error())
		}
	}
	return nil
}
func (s *Service) ReconcileConfiguration(ctx context.Context, p iam.Principal, id uuid.UUID) error {
	change, e := s.changeSet(ctx, p, id)
	if e != nil {
		return e
	}
	if change.State != "submitted" {
		return nil
	}
	bindings, e := s.configurationBindings(ctx, p, id, nil)
	if e != nil {
		return e
	}

	dispatches, e := s.configurationDispatches(ctx, id)
	if e != nil {
		return e
	}
	targetByID := map[uuid.UUID]f.FabricConfigTarget{}
	for _, t := range change.Targets {
		targetByID[t.AssetId] = t
	}
	pending := false
	var receipts []configurationReceipt
	if len(dispatches) == 0 {
		receipts, pending, e = s.legacyConfigurationResults(ctx, p, change)
		if e != nil {
			return e
		}
	}
	for _, dispatch := range dispatches {
		hasPending := false
		for _, target := range dispatch.request.Targets {
			switch targetByID[target.AssetId].Status {
			case "ready", "unchanged", "pending":
				hasPending = true
			}
		}
		if !hasPending {
			continue
		}
		nodes, ready, message, err := s.engineeringResults(ctx, p, &dispatch)
		if err != nil {
			return err
		}
		if err = s.recordConfigurationExecution(ctx, id, dispatch, nodes, ready, message); err != nil {
			return err
		}
		if !ready {
			if dispatch.flow != nil {
				assets := make([]uuid.UUID, 0, len(dispatch.request.Targets))
				for _, node := range dispatch.request.Targets {
					assets = append(assets, node.AssetId)
				}
				if _, e = s.IAM.Pool.Exec(ctx, `UPDATE fabric.configuration_target SET status='pending',message=NULL WHERE changeset_id=$1 AND asset_id=ANY($2) AND status IN('ready','unchanged')`, id, assets); e != nil {
					return e
				}
			}
			pending = true
			continue
		}
		results, issues := configurationDispatchResults(dispatch, nodes, message)
		var flowID uuid.UUID
		if dispatch.flow != nil {
			flowID = *dispatch.flow
		}
		receipts = append(receipts, configurationReceipt{flowID, "keel://flows/script-batches/" + flowID.String(), reviewedConfigurationTask, results, issues})
	}
	for _, receipt := range receipts {
		results, issues := receipt.results, receipt.issues
		for asset, message := range issues {
			if _, e = s.IAM.Pool.Exec(ctx, `UPDATE fabric.configuration_target SET status=CASE WHEN $3 LIKE 'IDENTITY_CONFLICT:%' THEN 'conflict' ELSE 'failed' END,message=$3 WHERE changeset_id=$1 AND asset_id=$2 AND status IN('ready','unchanged','pending')`, id, asset, message); e != nil {
				return e
			}
		}

		for _, result := range results {
			target := targetByID[result.AssetId]
			binding := bindings[result.AssetId]
			collector, train := binding.adapter, binding.train
			if target.Status == "applied" || target.Status == "failed" || target.Status == "conflict" || target.Status == "unsupported" {
				continue
			}
			status, message := "applied", ""
			var switchports []byte
			if result.Status != "success" {
				status = "failed"
				if result.Error != nil {
					message = *result.Error
					if strings.Contains(message, "IDENTITY_CONFLICT:") {
						status = "conflict"
					}
				}
				if result.Status == "unsupported" {
					status = "unsupported"
				}
			}
			if status == "applied" && (collector == "" || !cliVersionMatches(collector, train, result.NosVersion)) {
				status, message = "unsupported", "Collected NOS does not match the pinned adapter"
			}
			if status == "applied" {
				switchportEvidence := observedSwitchports(result, target.Configuration)
				actual, e := cmdbObservedConfiguration(result, switchportEvidence)
				if e != nil {
					return e
				}
				facts, ok := s.CMDB.(discoveryFacts)
				if !ok {
					return iam.Unavailable
				}
				var applied cmdb.NetworkDiscoveryResult
				applied, e = facts.ApplyNetworkDiscovery(ctx, p, "config:"+id.String()+":"+result.AssetId.String(), cmdb.NetworkDiscovery{AssetID: result.AssetId, ExecutionID: receipt.id, ObservedAt: result.ObservedAt, CollectorVersion: collector, ConfigurationPlanningRevision: binding.planningRevision, NOSVersion: result.NosVersion, Manufacturer: configurationString(result.Manufacturer), Serial: configurationString(result.SerialNumber), Configuration: &actual, Source: &cm.CmdbProvenanceRef{SourceSystem: "fabric", SourceRevisionId: receipt.id.String(), CollectorId: networkString(receipt.task), CollectorVersion: networkString(collector), EvidenceRef: receipt.evidence + "/devices/" + result.AssetId.String(), ObservedAt: result.ObservedAt}})
				if e != nil {
					var fail *iam.Failure
					if errors.As(e, &fail) && (fail.Status == 403 || fail.Status == 409 || fail.Status == 422) {
						status = "conflict"
						message = fail.Message
					} else {
						pending = true
						_, _ = s.IAM.Pool.Exec(ctx, `UPDATE fabric.configuration_target SET
							raw_result=$3::jsonb||`+commandExecutionEvidenceJSON+`||jsonb_strip_nulls(jsonb_build_object('switchport_readback',raw_result->'switchport_readback','operational_configuration',raw_result->'operational_configuration')),
							message=$4 WHERE changeset_id=$1 AND asset_id=$2`, id, result.AssetId, result, e.Error())
						continue
					}
				} else if applied.Historical {
					status = "conflict"
					message = "A newer canonical network observation exists; prepare a fresh readback before confirming this target"
				} else {
					if switchportEvidence != nil {
						switchports = jsonBytes(switchportEvidence)
					}
					if !configurationMatches(result.Configuration, target.Configuration) || !switchportsVerified(result, target.Configuration) {
						status = "failed"
						message = "Actual readback does not match the approved target; inspect field differences"
					}
				}
			}
			diff := configurationDiff(result.Configuration, target.Configuration)
			if _, e = s.IAM.Pool.Exec(ctx, `UPDATE fabric.configuration_target SET status=$3,message=nullif($4,''),
				raw_result=$5::jsonb||`+commandExecutionEvidenceJSON+`||jsonb_strip_nulls(jsonb_build_object('operational_configuration',raw_result->'operational_configuration'))||CASE
					WHEN raw_result->'switchport_readback' IS NOT NULL AND ($7::jsonb IS NULL OR
						(raw_result->'switchport_readback'->>'observed_at')::timestamptz > $8::timestamptz)
					THEN jsonb_build_object('switchport_readback',raw_result->'switchport_readback')
					WHEN $7::jsonb IS NOT NULL THEN jsonb_build_object('switchport_readback',$7::jsonb)
					ELSE '{}'::jsonb END,diff=$6 WHERE changeset_id=$1 AND asset_id=$2`,
				id, result.AssetId, status, message, result, diff, switchports, result.ObservedAt); e != nil {
				return e
			}
		}
	}
	if !pending {
		_, e = s.IAM.Pool.Exec(ctx, `UPDATE fabric.configuration_changeset SET state=CASE WHEN EXISTS(SELECT 1 FROM fabric.configuration_target WHERE changeset_id=$1 AND (submitted_asset_ids IS NULL OR asset_id=ANY(submitted_asset_ids)) AND status<>'applied')THEN 'needs_attention' ELSE 'verified' END WHERE changeset_id=$1 AND NOT EXISTS(SELECT 1 FROM fabric.configuration_target WHERE changeset_id=$1 AND (submitted_asset_ids IS NULL OR asset_id=ANY(submitted_asset_ids)) AND status IN('ready','unchanged','pending'))`, id)
	}
	return e
}

type configurationReceipt struct {
	id             uuid.UUID
	evidence, task string
	results        map[uuid.UUID]f.FabricConfiguredTarget
	issues         map[uuid.UUID]string
}

func (s *Service) legacyConfigurationResults(ctx context.Context, p iam.Principal, change f.FabricChangeSet) ([]configurationReceipt, bool, error) {
	if s.Jobs == nil {
		return nil, false, iam.Unavailable
	}
	id := change.ChangesetId
	batches, release, e := s.configurationBatches(ctx, p, id, false)
	if e != nil {
		return nil, false, e
	}
	var resultBatches []configurationReceipt
	pending := false
	for _, batch := range batches {
		var execution fl.KeelExecution
		if batch.Execution == nil {
			key, in := configBatchRequest(id, batch, release, change.BindingRevision, false)
			execution, e = s.Jobs.LaunchAutoJob(ctx, p, key, in)
			if e != nil {
				var fail *iam.Failure
				if errors.As(e, &fail) && (fail.Status == 403 || fail.Status == 409 || fail.Status == 422) {
					if _, e = s.IAM.Pool.Exec(ctx, `UPDATE fabric.configuration_target SET status='failed',message=$3 WHERE changeset_id=$1 AND asset_id=ANY($2::uuid[])AND execution_id IS NULL`, id, batch.Assets, fail.Message); e != nil {
						return nil, false, e
					}
					continue
				}
				return nil, false, e
			}
			if _, e = s.IAM.Pool.Exec(ctx, `UPDATE fabric.configuration_target SET execution_id=$3,status='pending',message=NULL WHERE changeset_id=$1 AND asset_id=ANY($2::uuid[])AND execution_id IS NULL`, id, batch.Assets, execution.KeelExecutionId); e != nil {
				return nil, false, e
			}
		} else {
			execution, e = s.Jobs.ReadExecution(ctx, p, *batch.Execution)
			if e != nil {
				return nil, false, e
			}
		}
		if execution.Status != "success" && execution.Status != "warning" {
			if execution.Status == "failed" || execution.Status == "cancelled" {
				if e = s.failConfigurationBatch(ctx, id, batch.Assets, "Execution "+string(execution.Status)+": "+execution.NativeState); e != nil {
					return nil, false, e
				}
			} else {
				pending = true
			}
			continue
		}
		results, issues := decodeDeviceResults[f.FabricConfiguredTarget](execution.Outputs, "fabric.configuration.output.v1", "result", batch.Assets)
		resultBatches = append(resultBatches, configurationReceipt{execution.KeelExecutionId, "keel://flows/executions/" + execution.KeelExecutionId.String(), batch.TaskKey, results, issues})
	}
	return resultBatches, pending, nil
}

func (s *Service) failConfigurationBatch(ctx context.Context, id uuid.UUID, assets []uuid.UUID, message string) error {
	_, e := s.IAM.Pool.Exec(ctx, `UPDATE fabric.configuration_target SET status='failed',message=$3 WHERE changeset_id=$1 AND asset_id=ANY($2::uuid[]) AND status<>'applied'`, id, assets, message)
	return e
}
func configurationString(v *string) string {
	if v != nil {
		return *v
	}
	return ""
}

// Recovery consumes the original immutable execution; it is not a switch retry.
func (s *Service) retryConfigurationResults(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.deploy", true); e != nil {
		return e
	}
	id, e := iam.ID(r, "changeset_id")
	if e != nil {
		return e
	}
	var in f.FabricChangeSetTransition
	if iam.Decode(r, &in) != nil {
		return iam.Invalid
	}
	v, e := s.changeSet(r.Context(), *iam.Current(r), id)
	if e != nil {
		return e
	}
	if v.State != "needs_attention" || string(in.ExpectedState) != string(v.State) {
		return iam.Conflict
	}
	e = s.IAM.Transaction(r, "fabric.configuration.results.retry", id.String(), func(tx pgx.Tx) error {
		result, e := tx.Exec(r.Context(), `UPDATE fabric.configuration_changeset SET state='submitted',next_poll_at=now()WHERE changeset_id=$1 AND state='needs_attention'`, id)
		if e != nil {
			return e
		}
		if result.RowsAffected() != 1 {
			return iam.Conflict
		}
		_, e = tx.Exec(r.Context(), `UPDATE fabric.configuration_target SET status='pending',message=NULL WHERE changeset_id=$1 AND eligible AND (execution_id IS NOT NULL OR flows_batch_id IS NOT NULL) AND status IN('failed','conflict')`, id)
		return e
	})
	if e != nil {
		return e
	}
	out, e := s.changeSet(r.Context(), *iam.Current(r), id)
	if e != nil {
		return e
	}
	iam.JSON(w, 200, out)
	return nil
}
