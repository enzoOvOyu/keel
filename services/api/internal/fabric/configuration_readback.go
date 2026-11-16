package fabric

import (
	"context"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	f "keel/services/api/internal/fabricclient"
	fl "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
	"net/http"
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
	v, e := s.changeSet(r.Context(), p, id)
	if e != nil {
		return e
	}
	if string(in.ExpectedState) != string(v.State) || (v.State != "preview" && v.State != "approved") {
		return iam.Conflict
	}
	batches, _, e := s.configurationBatches(r.Context(), p, id)
	if e != nil {
		return e
	}
	if len(batches) == 0 {
		return taskError("NO_APPLICABLE_TARGETS", "No applicable targets for this readback")
	}
	e = s.IAM.Transaction(r, "fabric.configuration.readback.request", id.String(), func(tx pgx.Tx) error {
		result, e := tx.Exec(r.Context(), `UPDATE fabric.configuration_changeset SET dry_run_actor_id=coalesce(dry_run_actor_id,$2),dry_run_next_poll_at=now()WHERE changeset_id=$1 AND state=$3`, id, p.UserID, in.ExpectedState)
		if e != nil {
			return e
		}
		if result.RowsAffected() != 1 {
			return iam.Conflict
		}
		for _, b := range batches {
			if _, e = tx.Exec(r.Context(), `INSERT INTO fabric.configuration_dry_run(changeset_id,batch_index)VALUES($1,$2)ON CONFLICT DO NOTHING`, id, b.Index); e != nil {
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
	rows, e := s.IAM.Pool.Query(ctx, `WITH due AS(SELECT c.changeset_id FROM fabric.configuration_changeset c WHERE c.dry_run_actor_id IS NOT NULL AND c.dry_run_next_poll_at<=now() AND EXISTS(SELECT 1 FROM fabric.configuration_dry_run b WHERE b.changeset_id=c.changeset_id AND b.state IN('queued','running')) ORDER BY c.dry_run_next_poll_at,c.changeset_id LIMIT 10 FOR UPDATE SKIP LOCKED)UPDATE fabric.configuration_changeset c SET dry_run_next_poll_at=now()+interval '5 seconds'FROM due WHERE c.changeset_id=due.changeset_id RETURNING c.changeset_id,c.tenant_id,c.project_id,c.deployment_id,c.dry_run_actor_id`)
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
	batches, release, e := s.configurationBatches(ctx, p, id)
	if e != nil {
		return e
	}
	for _, batch := range batches {
		var ex *uuid.UUID
		var state string
		e = s.IAM.Pool.QueryRow(ctx, `SELECT execution_id,state FROM fabric.configuration_dry_run WHERE changeset_id=$1 AND batch_index=$2`, id, batch.Index).Scan(&ex, &state)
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
				return e
			}
			if _, e = s.IAM.Pool.Exec(ctx, `UPDATE fabric.configuration_dry_run SET execution_id=$3,state='running',message=NULL WHERE changeset_id=$1 AND batch_index=$2`, id, batch.Index, execution.KeelExecutionId); e != nil {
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
				if _, e = s.IAM.Pool.Exec(ctx, `UPDATE fabric.configuration_dry_run SET state='failed',message=$3 WHERE changeset_id=$1 AND batch_index=$2`, id, batch.Index, string(execution.Status)); e != nil {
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
			if _, e = s.IAM.Pool.Exec(ctx, `UPDATE fabric.configuration_target SET diff=$3 WHERE changeset_id=$1 AND asset_id=$2`, id, result.AssetId, diff); e != nil {
				return e
			}
		}
		state = "success"
		message := ""
		if failed {
			state = "failed"
			message = "One or more devices failed read-only preflight; see execution results"
		}
		if _, e = s.IAM.Pool.Exec(ctx, `UPDATE fabric.configuration_dry_run SET state=$3,message=nullif($4,'')WHERE changeset_id=$1 AND batch_index=$2`, id, batch.Index, state, message); e != nil {
			return e
		}
	}
	return nil
}
