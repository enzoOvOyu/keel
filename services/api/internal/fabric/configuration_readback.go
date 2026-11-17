package fabric

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/cmdb"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
	fl "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
	"net/http"
	"strings"
)

func (s *Service) readbackChangeSet(w http.ResponseWriter, r *http.Request) error {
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
	p := *iam.Current(r)
	v, e := s.changeSetSummary(r.Context(), p, id)
	if e != nil {
		return e
	}
	if string(in.ExpectedState) != string(v.State) || (v.State != "preview" && v.State != "approved" && v.State != "verified" && v.State != "needs_attention") {
		return iam.Conflict
	}
	binding, e := s.resolveConfigurationBinding(r, id, configurationTask)
	if e != nil {
		return e
	}
	round := 0
	if v.ReadbackRound != nil {
		round = *v.ReadbackRound
	}
	batches, _, e := s.configurationBatches(r.Context(), p, id, true)
	if e != nil {
		return e
	}
	if len(batches) == 0 {
		return taskError("NO_APPLICABLE_TARGETS", "No applicable targets for this readback")
	}
	e = s.IAM.Transaction(r, "fabric.configuration.readback.request", id.String(), func(tx pgx.Tx) error {
		result, e := tx.Exec(r.Context(), `UPDATE fabric.configuration_changeset SET dry_run_actor_id=$2,dry_run_next_poll_at=now(),readback_round=readback_round+1,readback_binding_revision=$5 WHERE changeset_id=$1 AND state=$3 AND readback_round=$4 AND NOT EXISTS(SELECT 1 FROM fabric.configuration_dry_run d WHERE d.changeset_id=$1 AND d.round=$4 AND d.state IN('queued','running'))`, id, p.UserID, in.ExpectedState, round, binding.BindingRevision)
		if e != nil {
			return e
		}
		if result.RowsAffected() != 1 {
			return iam.Conflict
		}
		for _, b := range batches {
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
			if result.Status != "success" {
				failed = true
				continue
			}
			// This is a read-only preflight. Keep the original command artifact fixed;
			// update presentation differences only, never mark configuration as applied.
			diff := configurationDiff(result.Configuration, expected[result.AssetId])
			// Actual read-only evidence is accepted by the existing CMDB owner.
			// A failed readback does not pretend the device matches the target.
			var actual cm.CmdbNetworkConfiguration
			if e = json.Unmarshal(jsonBytes(result.Configuration), &actual); e != nil {
				return e
			}
			if facts, ok := s.CMDB.(discoveryFacts); ok {
				_, e = facts.ApplyNetworkDiscovery(ctx, p, "preflight:"+id.String()+":"+execution.KeelExecutionId.String()+":"+result.AssetId.String(), cmdb.NetworkDiscovery{AssetID: result.AssetId, ExecutionID: execution.KeelExecutionId, ObservedAt: result.ObservedAt, CollectorVersion: "cumulus-nvue-5.16.v1", NOSVersion: result.NosVersion, Manufacturer: configurationString(result.Manufacturer), Serial: configurationString(result.SerialNumber), Configuration: &actual, Source: &cm.CmdbProvenanceRef{SourceSystem: "fabric", SourceRevisionId: execution.KeelExecutionId.String(), CollectorId: networkString(configurationTask), CollectorVersion: networkString("cumulus-nvue-5.16.v1"), EvidenceRef: "keel://flows/executions/" + execution.KeelExecutionId.String() + "/devices/" + result.AssetId.String(), ObservedAt: result.ObservedAt}})
				if e != nil {
					failed = true
					_, _ = s.IAM.Pool.Exec(ctx, `UPDATE fabric.configuration_target SET message=$3 WHERE changeset_id=$1 AND asset_id=$2`, id, result.AssetId, e.Error())
					continue
				}
			}
			status := "ready"
			if configurationMatches(result.Configuration, expected[result.AssetId]) {
				status = "unchanged"
			}
			eligible := strings.HasPrefix(result.NosVersion, "5.16") && (configurationString(result.SerialNumber) != "" || configurationString(result.ManagementMac) != "")
			if _, e = s.IAM.Pool.Exec(ctx, `UPDATE fabric.configuration_target SET diff=$3,expected_serial=coalesce(nullif($4,''),expected_serial),expected_management_mac=coalesce(nullif($5,''),expected_management_mac),eligible=CASE WHEN status='unsupported' THEN eligible ELSE $6 END,status=CASE WHEN status IN('ready','unchanged','missing_information')AND $6 THEN $7 ELSE status END,message=CASE WHEN $6 THEN NULL ELSE message END WHERE changeset_id=$1 AND asset_id=$2`, id, result.AssetId, diff, configurationString(result.SerialNumber), configurationString(result.ManagementMac), eligible, status); e != nil {
				return e
			}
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
