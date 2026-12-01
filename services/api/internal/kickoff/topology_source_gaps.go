package kickoff

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
)

type topologyPreparationMemberReader interface {
	TopologyPreparationMemberIDs(context.Context, iam.Principal, uuid.UUID) (map[uuid.UUID]bool, error)
}

const topologyAssemblyCandidateSQL = `c.content->>'entity_type'='asset_assembly'
 AND c.content->'attributes' @> '{"source_nvl72_assembly":true}'
 AND c.committed_at IS NULL AND c.review_state NOT IN('superseded','rejected')`

const topologyUnresolvedEndpointSQL = `c.content->>'entity_type'='physical_connection'
 AND c.issue_type='CONNECTION_ENDPOINTS_REQUIRED' AND c.committed_at IS NULL
 AND c.review_state='needs_input' AND (
  EXISTS (SELECT 1 FROM jsonb_array_elements(c.domain_plan->'source_endpoints') WITH ORDINALITY ep(value,side)
   WHERE ep.value->>'asset_id'='00000000-0000-0000-0000-000000000000' AND ep.value->>'asset_candidate_id' IS NULL
    AND NULLIF(c.content#>'{attributes,engineering}'->>CASE WHEN ep.side=1 THEN 'endpoint_a.device_candidate_id' ELSE 'endpoint_b.device_candidate_id' END,'') IS NULL)
  OR (c.domain_plan->'source_endpoints' IS NULL AND (
   coalesce(nullif(c.content#>>'{attributes,endpoint_a}',''),nullif(c.content#>>'{attributes,endpoint_a_port}','')) IS NULL
   OR coalesce(nullif(c.content#>>'{attributes,endpoint_b}',''),nullif(c.content#>>'{attributes,endpoint_b_port}','')) IS NULL)))`

func (s *Service) topologySourceFollowups(r *http.Request, project uuid.UUID, dep *uuid.UUID, revision uuid.UUID, knownAt time.Time, views []string, imports []uuid.UUID) ([]map[string]any, map[uuid.UUID]bool, error) {
	rackDetail := hasPreparationView(views, "rack_detail")
	connections := hasPreparationView(views, "physical_cabling") || hasPreparationView(views, "link_tracing") || hasPreparationView(views, "network_architecture")
	if !rackDetail && !connections {
		return nil, nil, nil
	}
	query := `WITH review_imports AS MATERIALIZED (
 SELECT import_id,display_name FROM kickoff.import_job
 WHERE tenant_id=$1 AND project_id=$2 AND ($3::uuid IS NULL OR deployment_id=$3) AND origin_mode='source_import' AND ($7::uuid[] IS NULL OR import_id=ANY($7))
), pending_assembly AS MATERIALIZED (
 SELECT c.import_id,c.candidate_id,c.source_document_id,c.content#>>'{attributes,assembly_template_path}' path,
  c.content#>>'{attributes,parent_asset_name}' parent_name
 FROM kickoff.candidate c JOIN review_imports USING(import_id)
 WHERE $5 AND c.created_at<=$4 AND ` + topologyAssemblyCandidateSQL + `
), committed_members AS MATERIALIZED (
 SELECT c.import_id,c.source_document_id,c.result_ci_id,c.content#>>'{attributes,assembly_template_path}' path,
  c.content#>>'{attributes,parent_asset_name}' parent_name
 FROM kickoff.candidate c JOIN review_imports USING(import_id)
 WHERE $5 AND c.content->>'entity_type'='device' AND c.committed_at<=$4 AND c.result_ci_id IS NOT NULL
  AND c.content->'attributes' @> '{"source_nvl72_member":true}'
) SELECT j.import_id,j.display_name,'SOURCE_ASSEMBLY_PENDING',count(DISTINCT a.candidate_id),
 coalesce(array_agg(DISTINCT c.result_ci_id) FILTER(WHERE c.result_ci_id IS NOT NULL),'{}')
 FROM pending_assembly a JOIN review_imports j USING(import_id)
 LEFT JOIN committed_members c USING(import_id,source_document_id,path,parent_name)
 GROUP BY j.import_id,j.display_name
 UNION ALL
 SELECT j.import_id,j.display_name,'SOURCE_ENDPOINTS_UNRESOLVED',count(DISTINCT c.candidate_id),'{}'::uuid[]
 FROM kickoff.candidate c JOIN review_imports j USING(import_id)
 WHERE $6 AND c.created_at<=$4 AND ` + topologyUnresolvedEndpointSQL + `
 GROUP BY j.import_id,j.display_name ORDER BY 1,3`
	ctx := r.Context()
	tx, err := s.IAM.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback(ctx)
	// These are narrow candidate groups and compiled query plans dominate their read cost.
	if _, err = tx.Exec(ctx, "SET LOCAL jit=off"); err != nil {
		return nil, nil, err
	}
	rows, err := tx.Query(ctx, query, iam.Current(r).TenantID, project, dep, knownAt, rackDetail, connections, imports)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	entries := []map[string]any{}
	members := map[uuid.UUID]bool{}
	for rows.Next() {
		var id uuid.UUID
		var name, code string
		var count int
		var memberIDs []uuid.UUID
		if err = rows.Scan(&id, &name, &code, &count, &memberIDs); err != nil {
			return nil, nil, err
		}
		for _, member := range memberIDs {
			members[member] = true
		}
		field := "connections.endpoints"
		message := fmt.Sprintf("%d 条端接等待确认对端设备或端口。", count)
		applicable := []string{}
		for _, view := range views {
			if view == "physical_cabling" || view == "link_tracing" || view == "network_architecture" {
				applicable = append(applicable, view)
			}
		}
		if code == "SOURCE_ASSEMBLY_PENDING" {
			field = "asset_assembly"
			message = fmt.Sprintf("已识别 %d 条整柜装配关系，打开原批次继续采用或入库。", count)
			applicable = []string{"rack_detail"}
		}
		var entry map[string]any
		if err = json.Unmarshal(marsh(preparationIssue(revision, id, code, field, message)), &entry); err != nil {
			return nil, nil, err
		}
		state := "source_available"
		if code == "SOURCE_ENDPOINTS_UNRESOLVED" {
			state = "missing"
		}
		entry["preparation_context"] = map[string]any{"display_name": name, "asset_type": "", "input_state": state, "affected_views": applicable, "requirement_ids": []string{}, "source_candidates": []any{}}
		entries = append(entries, entry)
	}
	return entries, members, rows.Err()
}

// 候选仍由原采用/入库流程处理。这里仅以正式回执CI与固定版本求差集，
// 不从端口数量、名称相似度或模板推断连接，不另建写入通道。
func (s *Service) topologySourceRecordGaps(r *http.Request, project uuid.UUID, dep *uuid.UUID, revision uuid.UUID, knownAt time.Time, views []string, imports []uuid.UUID) ([]map[string]any, error) {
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
 -- 交互式方案完整入库后才能交接，未入库的其他方案不属于固定规划。
 AND (j.origin_mode='source_import' OR c.committed_at IS NOT NULL) AND ($8::uuid[] IS NULL OR j.import_id=ANY($8))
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
 GROUP BY c.import_id,c.display_name ORDER BY c.import_id`, iam.Current(r).TenantID, project, dep, ids, knownAt, hasPreparationView(views, "global") || hasPreparationView(views, "rack_detail") || hasPreparationView(views, "network_architecture"), hasPreparationView(views, "network_architecture") || hasPreparationView(views, "physical_cabling") || hasPreparationView(views, "link_tracing") || hasPreparationView(views, "rack_detail"), imports)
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
