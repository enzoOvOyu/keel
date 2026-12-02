package provision

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	h "keel/services/api/internal/platform/httpapi"
)

// 首启和只读回采在同一事务落盘。一起开机的同批目标合并进尚未派发的 Flows 任务。
func (s *Service) enqueueFirstBootDiscovery(ctx context.Context, tx pgx.Tx, row targetRecord, report h.ProvisionInstallerReport) (uuid.UUID, error) {
	b := row.Config.Bootstrap
	if s.Worker == nil || s.Flows == nil {
		return uuid.Nil, iam.Unavailable
	}
	var tenant, project uuid.UUID
	var group baselineCollection
	if err := tx.QueryRow(ctx, `SELECT m.tenant_id,m.project_id,m.deployment_id,b.created_by,b.batch_id`+targetJoins+` WHERE t.target_id=$1`, row.Target.TargetId).Scan(&tenant, &project, &group.Deployment, &group.Actor, &group.Batch); err != nil {
		return uuid.Nil, err
	}
	access := h.ProvisionBaselineStart{CredentialRef: b.Access.CredentialRef, Username: b.Access.Username}
	group.Hash = fingerprintJSON(access)
	baseline := uuid.NewSHA1(row.Target.TargetId, []byte("firstboot/"+strconv.Itoa(row.Target.Attempt)))
	group.Baselines = []uuid.UUID{baseline}
	scope := "firstboot/" + group.Batch.String() + "/" + group.Hash + "/"
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", scope); err != nil {
		return uuid.Nil, err
	}
	var job uuid.UUID
	err := tx.QueryRow(ctx, `SELECT job_id FROM kickoff.job WHERE tenant_id=$1 AND project_id=$2 AND kind=$3 AND idempotency_key LIKE $4
		AND status='queued' AND attempts=0 AND NOT cancel_requested AND jsonb_array_length(payload->'baselines')<100
		ORDER BY created_at DESC LIMIT 1 FOR UPDATE`, tenant, project, jobs.KindProvisionBaseline, scope+"%").Scan(&job)
	if errors.Is(err, pgx.ErrNoRows) {
		payload, e := json.Marshal(group)
		if e != nil {
			return uuid.Nil, e
		}
		job, err = s.Worker.EnqueueTx(ctx, tx, tenant, project, jobs.KindProvisionBaseline, scope+baseline.String(), payload)
		if err == nil {
			_, err = tx.Exec(ctx, "UPDATE kickoff.job SET available_at=now()+interval '6 seconds' WHERE job_id=$1", job)
		}
	} else if err == nil {
		_, err = tx.Exec(ctx, `UPDATE kickoff.job SET payload=jsonb_set(payload,'{baselines}',(payload->'baselines') || jsonb_build_array($2::text)) WHERE job_id=$1`, job, baseline)
	}
	if err != nil {
		return uuid.Nil, err
	}
	record := freshBaseline(baseline)
	record.CollectionId = &job
	command := baselineCommand{Host: value(report.ManagementIp), HostKey: value(report.SshHostKey), Serial: value(report.SerialNumber), Options: access}
	_, err = tx.Exec(ctx, `INSERT INTO provision.baseline_run(baseline_id,target_id,created_by,request_hash,dispatch,result) VALUES($1,$2,$3,$4,$5,$6)`, baseline, row.Target.TargetId, group.Actor, group.Hash, command, record)
	return job, err
}
