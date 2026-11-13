package kickoff

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
)

type topologyPreparationMemberReader interface {
	TopologyPreparationMemberIDs(context.Context, iam.Principal, uuid.UUID) (map[uuid.UUID]bool, error)
}

// 候选仍由原采用/入库流程处理。这里仅以正式回执CI与固定版本求差集，
// 不从端口数量、名称相似度或模板推断连接，不另建写入通道。
func (s *Service) topologySourceRecordGaps(r *http.Request, project uuid.UUID, dep *uuid.UUID, revision uuid.UUID, knownAt time.Time, views []string) ([]map[string]any, error) {
	reader, ok := s.CMDB.(topologyPreparationMemberReader)
	if !ok {
		return nil, iam.Unavailable
	}
	members, e := reader.TopologyPreparationMemberIDs(r.Context(), *iam.Current(r), revision)
	if e != nil {
		return nil, e
	}
	ids := make([]uuid.UUID, 0, len(members))
	for id := range members {
		ids = append(ids, id)
	}
	rows, e := s.IAM.Pool.Query(r.Context(), `WITH scoped AS MATERIALIZED (
 SELECT c.import_id,j.display_name,c.content->>'entity_type' entity_type,c.result_ci_id,c.target_ci_id,c.committed_at,
 c.domain_plan->>'action' action,c.domain_plan->>'end_connection_id' removed_connection,c.domain_plan->>'end_placement_id' removed_placement FROM kickoff.candidate c
 JOIN kickoff.import_job j USING(import_id) LEFT JOIN kickoff.review_decision d ON d.decision_id=c.decision_id
 WHERE j.tenant_id=$1 AND j.project_id=$2 AND ($3::uuid IS NULL OR j.deployment_id=$3)
 AND c.review_state='accepted' AND coalesce(d.created_at,c.created_at)<=$5
), removed AS (
 SELECT value::uuid id FROM scoped c CROSS JOIN LATERAL jsonb_each_text(jsonb_strip_nulls(jsonb_build_object(
 'connection',c.removed_connection,'placement',c.removed_placement))) v
 WHERE c.action='remove' AND c.committed_at<=$5
) SELECT c.import_id,c.display_name,
 count(*) FILTER(WHERE c.committed_at IS NULL AND c.entity_type='device'),
 count(*) FILTER(WHERE c.committed_at IS NULL AND c.entity_type<>'device'),
 count(*) FILTER(WHERE c.committed_at IS NOT NULL AND c.entity_type='device'),
 count(*) FILTER(WHERE c.committed_at IS NOT NULL AND c.entity_type<>'device')
 FROM scoped c
 WHERE NOT EXISTS(SELECT 1 FROM removed WHERE id=coalesce(c.result_ci_id,c.target_ci_id))
 AND (c.entity_type='device' OR (c.entity_type='rack_placement' AND $6) OR (c.entity_type IN('physical_connection','interface','port') AND $7))
 AND coalesce(c.action,'')<>'remove'
 AND (c.committed_at IS NULL OR NOT(coalesce(c.result_ci_id,c.target_ci_id)=ANY($4::uuid[])) OR coalesce(c.result_ci_id,c.target_ci_id) IS NULL)
 GROUP BY c.import_id,c.display_name ORDER BY c.import_id`, iam.Current(r).TenantID, project, dep, ids, knownAt, hasPreparationView(views, "global") || hasPreparationView(views, "rack_detail") || hasPreparationView(views, "network_architecture"), hasPreparationView(views, "network_architecture") || hasPreparationView(views, "physical_cabling") || hasPreparationView(views, "link_tracing") || hasPreparationView(views, "rack_detail"))
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id uuid.UUID
		var name string
		var pendingDevices, pendingRelations, absentDevices, absentRelations int
		if e = rows.Scan(&id, &name, &pendingDevices, &pendingRelations, &absentDevices, &absentRelations); e != nil {
			return nil, e
		}
		for _, gap := range []struct {
			code, message      string
			devices, relations int
		}{
			{"SOURCE_RECORDS_PENDING", fmt.Sprintf("%s：%d 台设备、%d 条关系已确认但尚未入库；继续原采用/入库任务，无需重新填写。", name, pendingDevices, pendingRelations), pendingDevices, pendingRelations},
			{"SOURCE_RECORDS_OUTSIDE_REVISION", fmt.Sprintf("%s：%d 台设备、%d 条关系的入库回执未包含在该固定版本中；先重新计算捕获新版本，若仍缺失，再核对原入库任务。", name, absentDevices, absentRelations), absentDevices, absentRelations},
		} {
			if gap.devices+gap.relations == 0 {
				continue
			}
			issue := preparationIssue(revision, id, gap.code, "source_records", gap.message)
			entry := map[string]any{}
			if e = json.Unmarshal(marsh(issue), &entry); e != nil {
				return nil, e
			}
			entry["preparation_context"] = map[string]any{"display_name": name, "asset_type": "", "input_state": "source_available", "affected_views": views, "requirement_ids": []string{"D02", "C03"}, "source_candidates": []any{}, "suggested_values": map[string]any{}}
			out = append(out, entry)
		}
	}
	return out, rows.Err()
}
