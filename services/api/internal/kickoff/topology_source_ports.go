package kickoff

import (
	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	"net/http"
	"strings"
	"time"
)

// 优先使用已解析的稳定Asset ID；旧来源只允许已解析目录中的唯一精确名称/别名。
// 仅同一known_at时间边界前已确认入库的来源提供建议，未确认候选不生成补录事实。
func (s *Service) topologySourcePorts(r *http.Request, project uuid.UUID, dep *uuid.UUID, aliases map[string][]uuid.UUID, knownAt time.Time, imports []uuid.UUID) (map[uuid.UUID][]map[string]any, error) {
	names := []string{}
	owners := map[uuid.UUID]bool{}
	for _, ids := range aliases {
		for _, id := range ids {
			owners[id] = true
		}
	}
	ownerIDs := []uuid.UUID{}
	for id := range owners {
		ownerIDs = append(ownerIDs, id)
	}
	for name, owners := range aliases {
		if len(owners) == 1 {
			names = append(names, name)
		}
	}
	out := map[uuid.UUID][]map[string]any{}
	if len(names) == 0 {
		return out, nil
	}
	rows, e := s.IAM.Pool.Query(r.Context(), `WITH sources AS (
 SELECT c.candidate_id,c.import_id,c.content->'attributes' a,c.content->'field_evidence' evidence,c.domain_plan plan FROM kickoff.candidate c JOIN kickoff.import_job j USING(import_id)
 WHERE j.tenant_id=$1 AND j.project_id=$2 AND ($3::uuid IS NULL OR j.deployment_id=$3) AND c.review_state='accepted' AND c.committed_at<=$5 AND coalesce(c.domain_plan->>'action','')<>'remove' AND c.content->>'entity_type'='physical_connection' AND ($7::uuid[] IS NULL OR j.import_id=ANY($7))
 ), endpoints AS (
 SELECT candidate_id,import_id,plan#>>'{source_endpoints,0,asset_id}' owner_id,coalesce(a->>'endpoint_a_device',a->'engineering'->>'endpoint_a.device') owner,coalesce(a->>'endpoint_a_port',a->'engineering'->>'endpoint_a.port',plan#>>'{source_endpoints,0,name}') port,
 (SELECT f->>'project_evidence_ref' FROM jsonb_array_elements(evidence) f WHERE f->>'field_path' IN('endpoint_a','endpoint_a_port','engineering.endpoint_a.port') AND f->>'project_evidence_ref' IS NOT NULL LIMIT 1) proof FROM sources
 UNION ALL
 SELECT candidate_id,import_id,plan#>>'{source_endpoints,1,asset_id}',coalesce(a->>'endpoint_b_device',a->'engineering'->>'endpoint_b.device'),coalesce(a->>'endpoint_b_port',a->'engineering'->>'endpoint_b.port',plan#>>'{source_endpoints,1,name}'),
 (SELECT f->>'project_evidence_ref' FROM jsonb_array_elements(evidence) f WHERE f->>'field_path' IN('endpoint_b','endpoint_b_port','engineering.endpoint_b.port') AND f->>'project_evidence_ref' IS NOT NULL LIMIT 1) FROM sources
 ) SELECT DISTINCT ON(coalesce(owner_id,lower(btrim(owner))),btrim(port)) owner_id,coalesce(lower(btrim(owner)),''),btrim(port),proof FROM endpoints WHERE (owner_id::uuid=ANY($6::uuid[]) OR (owner_id IS NULL AND lower(btrim(owner))=ANY($4::text[]))) AND btrim(coalesce(port,''))<>'' ORDER BY coalesce(owner_id,lower(btrim(owner))),btrim(port),proof NULLS LAST,candidate_id`, iam.Current(r).TenantID, project, dep, names, knownAt, ownerIDs, imports)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	seen := map[uuid.UUID]map[string]bool{}
	for rows.Next() {
		var owner, name string
		var ownerID *string
		var proof *string
		if e = rows.Scan(&ownerID, &owner, &name, &proof); e != nil {
			return nil, e
		}
		ids := aliases[strings.ToLower(strings.TrimSpace(owner))]
		if ownerID != nil {
			id, err := uuid.Parse(*ownerID)
			if err != nil || !owners[id] {
				continue
			}
			ids = []uuid.UUID{id}
		}
		if len(ids) != 1 || proof == nil {
			continue
		}
		ref, e := uuid.Parse(*proof)
		if e != nil {
			continue
		}
		id := ids[0]
		if seen[id] == nil {
			seen[id] = map[string]bool{}
		}
		if seen[id][name] {
			continue
		}
		seen[id][name] = true
		out[id] = append(out[id], map[string]any{"name": name, "evidence_refs": []uuid.UUID{ref}})
	}
	return out, rows.Err()
}
