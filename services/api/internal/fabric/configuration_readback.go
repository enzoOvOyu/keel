package fabric

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/cmdb"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
	fl "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
)

func (s *Service) readbackChangeSet(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.configure", true); e != nil {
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
	p := *iam.Current(r)
	v, e := s.changeSetSummary(r.Context(), p, id)
	if e != nil {
		return e
	}
	if string(in.ExpectedState) != string(v.State) || (v.State != "preview" && v.State != "approved" && v.State != "verified" && v.State != "needs_attention") {
		return iam.Conflict
	}
	round := 0
	if v.ReadbackRound != nil {
		round = *v.ReadbackRound
	}
	var requests []fl.ScriptBatchSubmit
	var legacy []configurationBatch
	bindingRevision := 0
	if s.Engineering != nil {
		var selected []uuid.UUID
		if in.TargetAssetIds != nil {
			selected = *in.TargetAssetIds
		}
		requests, e = s.configurationEngineeringRequests(r.Context(), p, v, 0, selected, in.CredentialRef, true)
	} else {
		var binding fl.FlowBinding
		binding, e = s.resolveConfigurationBinding(r, id, configurationTask)
		if e == nil {
			bindingRevision = binding.BindingRevision
			legacy, _, e = s.configurationBatches(r.Context(), p, id, true)
		}
	}
	if e != nil {
		return e
	}
	if len(requests)+len(legacy) == 0 {
		return taskError("NO_APPLICABLE_TARGETS", "No applicable targets for this readback")
	}
	e = s.IAM.Transaction(r, "fabric.configuration.readback.request", id.String(), func(tx pgx.Tx) error {
		result, e := tx.Exec(r.Context(), `UPDATE fabric.configuration_changeset SET dry_run_actor_id=$2,dry_run_next_poll_at=now(),readback_round=readback_round+1,readback_binding_revision=$5 WHERE changeset_id=$1 AND state=$3 AND readback_round=$4 AND NOT EXISTS(SELECT 1 FROM fabric.configuration_dry_run d WHERE d.changeset_id=$1 AND d.round=$4 AND d.state IN('queued','running'))`, id, p.UserID, in.ExpectedState, round, bindingRevision)
		if e != nil {
			return e
		}
		if result.RowsAffected() != 1 {
			return iam.Conflict
		}
		for i, request := range requests {
			dispatch, e := storeEngineeringDispatch(r.Context(), tx, p.UserID, id, request)
			if e != nil {
				return e
			}
			if _, e = tx.Exec(r.Context(), `INSERT INTO fabric.configuration_dry_run(changeset_id,round,batch_index,engineering_dispatch_id) VALUES($1,$2,$3,$4)`, id, round+1, i, dispatch); e != nil {
				return e
			}
		}
		for _, b := range legacy {
			if _, e = tx.Exec(r.Context(), `INSERT INTO fabric.configuration_dry_run(changeset_id,round,batch_index)VALUES($1,$2,$3)`, id, round+1, b.Index); e != nil {
				return e
			}
		}
		return nil
	})
	if e != nil {
		return e
	}
	out, e := s.changeSet(r.Context(), p, id)
	if e != nil {
		return e
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) reconcileConfigurationReadbacks(ctx context.Context) error {
	rows, e := s.IAM.Pool.Query(ctx, `WITH due AS(SELECT c.changeset_id FROM fabric.configuration_changeset c WHERE c.dry_run_actor_id IS NOT NULL AND c.dry_run_next_poll_at<=now() AND EXISTS(SELECT 1 FROM fabric.configuration_dry_run b WHERE b.changeset_id=c.changeset_id AND b.round=c.readback_round AND b.state IN('queued','running')) ORDER BY c.dry_run_next_poll_at,c.changeset_id LIMIT 10 FOR UPDATE SKIP LOCKED)UPDATE fabric.configuration_changeset c SET dry_run_next_poll_at=now()+interval '5 seconds'FROM due WHERE c.changeset_id=due.changeset_id RETURNING c.changeset_id,c.tenant_id,c.project_id,c.deployment_id,c.dry_run_actor_id`)
	if e != nil {
		return e
	}
	type item struct {
		id uuid.UUID
		p  iam.Principal
	}
	queue := []item{}
	for rows.Next() {
		var v item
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
		if e = s.reconcileConfigurationReadback(ctx, v.p, v.id); e != nil {
			_, _ = s.IAM.Pool.Exec(ctx, `UPDATE fabric.configuration_dry_run SET message=$2 WHERE changeset_id=$1 AND state IN('queued','running')`, v.id, e.Error())
		}
	}
	return nil
}
func (s *Service) reconcileConfigurationReadback(ctx context.Context, p iam.Principal, id uuid.UUID) error {
	change, e := s.changeSet(ctx, p, id)
	if e != nil {
		return e
	}
	if handled, err := s.reconcileEngineeringReadback(ctx, p, change); handled || err != nil {
		return err
	}
	batches, release, e := s.configurationBatches(ctx, p, id, true)
	if e != nil {
		return e
	}
	for _, batch := range batches {
		var ex *uuid.UUID
		var state string
		e = s.IAM.Pool.QueryRow(ctx, `SELECT execution_id,state FROM fabric.configuration_dry_run WHERE changeset_id=$1 AND batch_index=$2 AND round=$3`, id, batch.Index, batch.Round).Scan(&ex, &state)
		if e != nil {
			return e
		}
		if state == "success" || state == "failed" {
			continue
		}
		var execution fl.KeelExecution
		if ex == nil {
			key, in := configBatchRequest(id, batch, release, change.BindingRevision, true)
			execution, e = s.Jobs.LaunchAutoJob(ctx, p, key, in)
			if e != nil {
				var failure *iam.Failure
				if errors.As(e, &failure) && (failure.Status == 403 || failure.Status == 409 || failure.Status == 422) {
					if _, e = s.IAM.Pool.Exec(ctx, `UPDATE fabric.configuration_dry_run SET state='failed',message=$3 WHERE changeset_id=$1 AND batch_index=$2 AND round=$4`, id, batch.Index, failure.Message, batch.Round); e != nil {
						return e
					}
					continue
				}
				return e
			}
			if _, e = s.IAM.Pool.Exec(ctx, `UPDATE fabric.configuration_dry_run SET execution_id=$3,state='running',message=NULL WHERE changeset_id=$1 AND batch_index=$2 AND round=$4`, id, batch.Index, execution.KeelExecutionId, batch.Round); e != nil {
				return e
			}
		} else {
			execution, e = s.Jobs.ReadExecution(ctx, p, *ex)
			if e != nil {
				return e
			}
		}
		if execution.Status != "success" && execution.Status != "warning" {
			if execution.Status == "failed" || execution.Status == "cancelled" {
				if _, e = s.IAM.Pool.Exec(ctx, `UPDATE fabric.configuration_dry_run SET state='failed',message=$3 WHERE changeset_id=$1 AND batch_index=$2 AND round=$4`, id, batch.Index, string(execution.Status), batch.Round); e != nil {
					return e
				}
			}
			continue
		}
		results, issues := decodeDeviceResults[f.FabricConfiguredTarget](execution.Outputs, "fabric.configuration.output.v1", "result", batch.Assets)

		expected := map[uuid.UUID]f.FabricNetworkConfiguration{}
		for _, v := range batch.Parameters.Targets {
			expected[v.AssetId] = v.ExpectedConfiguration
		}
		failed := len(issues) > 0
		for _, result := range results {
			receipt := configurationReceipt{id: execution.KeelExecutionId, task: configurationTask, evidence: "keel://flows/executions/" + execution.KeelExecutionId.String()}
			failed = !s.recordConfigurationReadback(ctx, p, id, receipt, result, expected[result.AssetId]) || failed
		}
		state = "success"
		message := ""
		if failed {
			state = "failed"
			message = "One or more devices failed read-only preflight; see execution results"
		}
		if _, e = s.IAM.Pool.Exec(ctx, `UPDATE fabric.configuration_dry_run SET state=$3,message=nullif($4,'')WHERE changeset_id=$1 AND batch_index=$2 AND round=$5`, id, batch.Index, state, message, batch.Round); e != nil {
			return e
		}
	}
	return nil
}

func (s *Service) reconcileEngineeringReadback(ctx context.Context, p iam.Principal, change f.FabricChangeSet) (bool, error) {
	if change.ReadbackRound == nil {
		return false, nil
	}
	round := *change.ReadbackRound
	rows, err := s.IAM.Pool.Query(ctx, `SELECT b.batch_index,b.state,d.dispatch_id,d.actor_id,d.flows_batch_id,d.payload
		FROM fabric.configuration_dry_run b JOIN fabric.engineering_dispatch d ON d.dispatch_id=b.engineering_dispatch_id
		WHERE b.changeset_id=$1 AND b.round=$2 ORDER BY b.batch_index`, change.ChangesetId, round)
	if err != nil {
		return false, err
	}
	type batch struct {
		index    int
		state    string
		dispatch engineeringDispatch
	}
	var batches []batch
	for rows.Next() {
		var b batch
		if err = rows.Scan(&b.index, &b.state, &b.dispatch.id, &b.dispatch.actor, &b.dispatch.flow, &b.dispatch.request); err != nil {
			rows.Close()
			return true, err
		}
		batches = append(batches, b)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return true, err
	}
	expected := map[uuid.UUID]f.FabricNetworkConfiguration{}
	for _, target := range change.Targets {
		expected[target.AssetId] = target.Configuration
	}
	for _, b := range batches {
		if b.state == "success" || b.state == "failed" {
			continue
		}
		d := b.dispatch
		nodes, ready, message, err := s.engineeringResults(ctx, p, &d)
		if err != nil {
			return true, err
		}
		state := "running"
		if ready {
			state = "success"
			results, issues := configurationDispatchResults(d, nodes, message)
			if len(issues) > 0 {
				state = "failed"
				for _, issue := range issues {
					message = issue
					break
				}
			}
			if d.flow != nil {
				receipt := configurationReceipt{id: *d.flow, task: reviewedConfigurationTask, evidence: "keel://flows/script-batches/" + d.flow.String()}
				for _, result := range results {
					if !s.recordConfigurationReadback(ctx, p, change.ChangesetId, receipt, result, expected[result.AssetId]) {
						state = "failed"
						message = "One or more devices failed read-only collection; inspect the target and execution"
					}
				}
			}
		}
		if _, err = s.IAM.Pool.Exec(ctx, `UPDATE fabric.configuration_dry_run SET state=$4,message=nullif($5,'')
			WHERE changeset_id=$1 AND round=$2 AND batch_index=$3 AND state IN('queued','running')`, change.ChangesetId, round, b.index, state, message); err != nil {
			return true, err
		}
	}
	return len(batches) > 0, nil
}

// 只读回采更新事实和差异，不改变冻结的命令，也不会将配置标记为已实施。
func (s *Service) recordConfigurationReadback(ctx context.Context, p iam.Principal, id uuid.UUID, receipt configurationReceipt, result f.FabricConfiguredTarget, expected f.FabricNetworkConfiguration) bool {
	if result.Status != "success" {
		return false
	}
	bindings, err := s.configurationBindings(ctx, p, id, []uuid.UUID{result.AssetId})
	binding, ok := bindings[result.AssetId]
	version := binding.adapter
	if err != nil || !ok || !cliVersionMatches(version, binding.train, result.NosVersion) {
		return false
	}
	switchportEvidence := observedSwitchports(result, expected)
	actual, err := cmdbObservedConfiguration(result, switchportEvidence)
	if err != nil {
		return false
	}
	if facts, ok := s.CMDB.(discoveryFacts); ok {
		_, err := facts.ApplyNetworkDiscovery(ctx, p, "preflight:"+id.String()+":"+receipt.id.String()+":"+result.AssetId.String(), cmdb.NetworkDiscovery{
			AssetID: result.AssetId, ExecutionID: receipt.id, ObservedAt: result.ObservedAt, CollectorVersion: version,
			ConfigurationPlanningRevision: binding.planningRevision, NOSVersion: result.NosVersion, Manufacturer: configurationString(result.Manufacturer), Serial: configurationString(result.SerialNumber), Configuration: &actual,
			Source: &cm.CmdbProvenanceRef{SourceSystem: "fabric", SourceRevisionId: receipt.id.String(), CollectorId: networkString(receipt.task),
				CollectorVersion: networkString(version), EvidenceRef: receipt.evidence + "/devices/" + result.AssetId.String(), ObservedAt: result.ObservedAt},
		})
		if err != nil {
			_, _ = s.IAM.Pool.Exec(ctx, `UPDATE fabric.configuration_target SET message=$3 WHERE changeset_id=$1 AND asset_id=$2`, id, result.AssetId, err.Error())
			return false
		}
	}
	status := "ready"
	if configurationMatches(result.Configuration, expected) && switchportsVerified(result, expected) {
		status = "unchanged"
	}
	eligible := configurationString(result.SerialNumber) != "" || (!nativeCLI(version) && configurationString(result.ManagementMac) != "")
	var operational []byte
	if result.OperationalChecks != nil {
		operational = jsonBytes(result.OperationalChecks)
	}
	var switchports []byte
	if switchportEvidence != nil {
		switchports = jsonBytes(switchportEvidence)
	}
	diff := configurationDiff(result.Configuration, expected)
	readback := configurationOperationalReadback{
		Diff: diff, ObservedAt: result.ObservedAt, ExecutionID: receipt.id,
		EvidenceRef: receipt.evidence + "/devices/" + result.AssetId.String(),
	}
	_, err = s.IAM.Pool.Exec(ctx, `UPDATE fabric.configuration_target SET diff=$3,expected_serial=coalesce(nullif($4,''),expected_serial),
		expected_management_mac=coalesce(nullif($5,''),expected_management_mac),eligible=CASE WHEN status='unsupported' THEN eligible ELSE $6 END,
		status=CASE WHEN status IN('ready','unchanged','missing_information') AND $6 THEN $7 ELSE status END,
		message=CASE WHEN $6 THEN NULL ELSE message END,
		module_issues=CASE WHEN $6 THEN (SELECT coalesce(jsonb_agg(issue ORDER BY ord),'[]'::jsonb)
			FROM jsonb_array_elements(coalesce(module_issues,'[]'::jsonb)) WITH ORDINALITY i(issue,ord)
			WHERE issue->>'code' NOT IN ('DEVICE_IDENTITY_DISCOVERY_REQUIRED','DEVICE_NOS_DISCOVERY_REQUIRED'))
			ELSE module_issues END,
		raw_result=nullif((CASE WHEN $8::jsonb IS NOT NULL AND (
			coalesce(raw_result->>'operational_observed_at',raw_result->>'observed_at') IS NULL OR
			coalesce(raw_result->>'operational_observed_at',raw_result->>'observed_at')::timestamptz <= $9::timestamptz)
			THEN coalesce(raw_result,'{}'::jsonb)||jsonb_build_object('operational_checks',$8::jsonb,'operational_observed_at',$9::timestamptz)
			ELSE coalesce(raw_result,'{}'::jsonb) END) ||
			CASE WHEN $10::jsonb IS NOT NULL AND (raw_result->'switchport_readback' IS NULL OR
				(raw_result->'switchport_readback'->>'observed_at')::timestamptz <= $9::timestamptz)
			THEN jsonb_build_object('switchport_readback',$10::jsonb) ELSE '{}'::jsonb END ||
			CASE WHEN raw_result->'operational_configuration' IS NULL OR
				(raw_result->'operational_configuration'->>'observed_at')::timestamptz <= $9::timestamptz
			THEN jsonb_build_object('operational_configuration',$11::jsonb) ELSE '{}'::jsonb END,'{}'::jsonb)
		WHERE changeset_id=$1 AND asset_id=$2`, id, result.AssetId, diff,
		configurationString(result.SerialNumber), configurationString(result.ManagementMac), eligible, status, operational, result.ObservedAt, switchports, jsonBytes(readback))
	return err == nil
}
