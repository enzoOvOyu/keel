package fabric

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
)

// The fixed input must still contain the original device in the authenticated
// scope. Project task authorization alone does not establish device membership.
func (s *Service) deviceHistory(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.scope(r, "fabric.read", false); err != nil {
		return err
	}
	asset, err := iam.ID(r, "asset_id")
	if err != nil {
		return err
	}
	p := *iam.Current(r)
	ctx := r.Context()
	workspace, err := s.workspace(ctx, p)
	if err != nil {
		return err
	}
	facts, ok := s.CMDB.(devicePageReader)
	if !ok {
		return iam.Unavailable
	}
	devices, err := facts.ReadFabricDevicePage(ctx, p, workspace.ProjectId, workspace.DeploymentId,
		workspace.CmdbRevisionId, workspace.KickoffReleaseId, workspace.IpPlanRevisionId, []uuid.UUID{asset}, "", "", 1)
	if err != nil {
		return err
	}
	if len(devices.Items) != 1 {
		return iam.Missing
	}
	plan, err := s.plan(ctx, workspace)
	if err != nil {
		return err
	}

	q := r.URL.Query()
	kind := q.Get("kind")
	switch kind {
	case "", "discovery", "ztp", "configuration", "readback":
	default:
		return iam.Invalid
	}
	limit := 25
	if raw := q.Get("limit"); raw != "" {
		limit, err = strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > 100 {
			return iam.Invalid
		}
	}
	from, err := deviceHistoryTime(q.Get("from"))
	if err != nil {
		return err
	}
	to, err := deviceHistoryTime(q.Get("to"))
	if err != nil || from != nil && to != nil && !from.Before(*to) {
		return iam.Invalid
	}
	binding := base64.RawURLEncoding.EncodeToString(iam.Digest(string(jsonBytes([]any{
		p.UserID, p.TenantID, p.ProjectID, p.DeploymentID, workspace.Revision, asset, kind, from, to, limit,
	}))))
	var before *time.Time
	var key string
	if raw := q.Get("cursor"); raw != "" {
		b, e := base64.RawURLEncoding.DecodeString(raw)
		fields := strings.Split(string(b), "|")
		if e != nil || len(fields) != 3 {
			return iam.Invalid
		}
		if fields[0] != binding {
			return iam.Conflict
		}
		before, err = deviceHistoryTime(fields[1])
		if err != nil || before == nil || fields[2] == "" {
			return iam.Invalid
		}
		key = fields[2]
	}

	out := f.FabricDeviceHistoryPage{Items: []f.FabricDeviceHistoryRecord{}}
	var readback f.FabricDeviceConfigurationReadback
	var readbackID *uuid.UUID
	// 当前目标和最近实际回采分别选取。新预览不能盖掉已经记录的现场配置。
	err = s.IAM.Pool.QueryRow(ctx, `WITH scoped AS NOT MATERIALIZED (
		SELECT c.changeset_id,c.workspace_revision,c.plan_revision,c.command_revision,c.created_at,t.raw_result
		FROM fabric.configuration_changeset c JOIN fabric.configuration_target t USING(changeset_id)
		WHERE c.tenant_id=$1 AND c.project_id=$2 AND c.deployment_id IS NOT DISTINCT FROM $3::uuid AND t.asset_id=$4
	)
	SELECT (SELECT changeset_id FROM scoped WHERE workspace_revision=$5 AND plan_revision=$6
	        ORDER BY (command_revision>0) DESC,created_at DESC,changeset_id DESC LIMIT 1),
	       r.changeset_id,coalesce(r.workspace_revision,0),coalesce(r.plan_revision,0),r.observed_at
	FROM (SELECT 1) seed LEFT JOIN LATERAL (
		SELECT changeset_id,workspace_revision,plan_revision,(raw_result->>'observed_at')::timestamptz observed_at
		FROM scoped WHERE raw_result->>'status'='success' AND jsonb_typeof(raw_result->'configuration')='object'
		ORDER BY coalesce((raw_result->>'observed_at')::timestamptz,created_at) DESC,created_at DESC,changeset_id DESC LIMIT 1
	) r ON true`, p.TenantID, p.ProjectID, p.DeploymentID, asset, workspace.Revision, plan.Revision).
		Scan(&out.LatestChangesetId, &readbackID, &readback.WorkspaceRevision, &readback.PlanRevision, &readback.ObservedAt)
	if err != nil {
		return err
	}
	if readbackID != nil {
		readback.ChangesetId = *readbackID
		out.LatestConfigurationReadback = &readback
	}

	rows, err := s.IAM.Pool.Query(ctx, deviceHistorySQL, p.TenantID, p.ProjectID, p.DeploymentID, asset, kind, from, to, before, key, limit+1)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if len(out.Items) == limit {
			out.HasMore = true
			last := out.Items[limit-1]
			next := base64.RawURLEncoding.EncodeToString([]byte(binding + "|" +
				last.CreatedAt.Format(time.RFC3339Nano) + "|" + last.RecordKey))
			out.NextCursor = &next
			break
		}
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return err
		}
		var record f.FabricDeviceHistoryRecord
		if err := json.Unmarshal(raw, &record); err != nil {
			return err
		}
		out.Items = append(out.Items, record)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	iam.JSON(w, http.StatusOK, out)
	return nil
}

func deviceHistoryTime(value string) (*time.Time, error) {
	if value == "" {
		return nil, nil
	}
	at, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return nil, iam.Invalid
	}
	at = at.UTC()
	return &at, nil
}

// 历史只组合 Fabric 已保存的业务回执。旧版只读批次缺少逐设备目标证据时仍可从对应变更打开。
const deviceHistorySQL = `WITH changes AS (
 SELECT c.changeset_id,c.workspace_revision,c.plan_revision,c.created_at,c.created_by,c.approved_by,c.launched_by,
   t.status target_status,t.message target_message,t.execution_id,t.flows_batch_id,t.raw_result
 FROM fabric.configuration_changeset c JOIN fabric.configuration_target t USING(changeset_id)
 WHERE c.tenant_id=$1 AND c.project_id=$2 AND c.deployment_id IS NOT DISTINCT FROM $3::uuid AND t.asset_id=$4
), history AS (
 SELECT 'discovery:'||j.task_id record_key,'discovery' kind,j.task_id reference_id,t.status,
   j.created_at,t.observed_at,j.workspace_revision,j.plan_revision,j.actor_id created_by,NULL::uuid approved_by,
   b.execution_id,NULL::uuid flows_batch_id,t.evidence_ref,t.message
 FROM fabric.implementation_task j JOIN fabric.task_target t USING(task_id)
 LEFT JOIN LATERAL (SELECT execution_id FROM fabric.task_batch b WHERE b.task_id=j.task_id AND $4=ANY(b.target_assets)
   ORDER BY b.batch_id LIMIT 1) b ON true
 WHERE ($5='' OR $5='discovery') AND j.tenant_id=$1 AND j.project_id=$2 AND j.deployment_id IS NOT DISTINCT FROM $3::uuid
   AND t.asset_id=$4 AND j.state<>'preview'
 UNION ALL
 SELECT 'ztp:'||j.batch_id,'ztp',j.batch_id,CASE
   WHEN t.managed_at IS NOT NULL THEN 'managed'
   WHEN t.management_check->>'state'='failed' THEN 'management_failed'
   ELSE t.status END,j.created_at,
   (t.callback_payload->>'observed_at')::timestamptz,j.workspace_revision,NULL::bigint,j.actor_id,NULL,NULL,NULL,NULL,t.message
 FROM fabric.ztp_batch j JOIN fabric.ztp_target t USING(batch_id)
 WHERE ($5='' OR $5='ztp') AND j.tenant_id=$1 AND j.project_id=$2 AND j.deployment_id IS NOT DISTINCT FROM $3::uuid
   AND t.asset_id=$4
 UNION ALL
 SELECT 'configuration:'||c.changeset_id,'configuration',c.changeset_id,c.target_status,c.created_at,
   (c.raw_result->>'observed_at')::timestamptz,c.workspace_revision,c.plan_revision,coalesce(c.launched_by,c.created_by),
   c.approved_by,c.execution_id,c.flows_batch_id,c.raw_result->>'raw_evidence_ref',c.target_message
 FROM changes c WHERE ($5='' OR $5='configuration')
 UNION ALL
 SELECT 'readback:'||d.dispatch_id,'readback',c.changeset_id,b.state,c.created_at,
   NULL,c.workspace_revision,c.plan_revision,d.actor_id,NULL,b.execution_id,d.flows_batch_id,NULL,b.message
 FROM changes c JOIN fabric.configuration_dry_run b USING(changeset_id)
 JOIN fabric.engineering_dispatch d ON d.dispatch_id=b.engineering_dispatch_id
 WHERE ($5='' OR $5='readback') AND (d.payload->'targets') @> jsonb_build_array(jsonb_build_object('asset_id',$4::uuid))
)
SELECT jsonb_strip_nulls(to_jsonb(history)) FROM history
WHERE ($6::timestamptz IS NULL OR created_at>=$6) AND ($7::timestamptz IS NULL OR created_at<$7)
  AND ($8::timestamptz IS NULL OR (created_at,record_key)<($8,$9))
ORDER BY created_at DESC,record_key DESC LIMIT $10`
