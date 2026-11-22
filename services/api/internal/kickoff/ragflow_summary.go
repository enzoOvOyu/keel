package kickoff

import (
	"context"

	"github.com/google/uuid"
	"keel/services/api/internal/kickoff/skill"
)

// Read only the operational projection here. The original chunks, exact model excerpts
// and references remain in the import's generation-scoped engineering checkpoints.
func (s *Service) recognitionKnowledgeSummary(ctx context.Context, id uuid.UUID, generation int64) (map[string]any, error) {
	var summary map[string]any
	err := s.IAM.Pool.QueryRow(ctx, `WITH runs AS MATERIALIZED (
 SELECT k AS v FROM kickoff.engineering_checkpoint e
 CROSS JOIN LATERAL (
   SELECT CASE WHEN step='understand_range' THEN result#>'{result,knowledge}' ELSE result->'knowledge' END
   UNION ALL SELECT result#>'{followup,knowledge}' WHERE step='understand_range'
   UNION ALL SELECT f->'knowledge' FROM jsonb_array_elements(COALESCE(result->'followups','[]'::jsonb)) f WHERE step='understand_range'
 ) p(k)
 WHERE import_id=$1 AND normalization_generation=$2 AND skill_version=$3 AND step IN ('understand_range','roles')
   AND jsonb_typeof(k)='object'
), chunks AS (
 SELECT DISTINCT c->>'document_id' AS doc, c->>'dataset_id' AS dataset
 FROM runs CROSS JOIN LATERAL jsonb_array_elements(COALESCE(NULLIF(v#>'{retrieval,chunks}','null'),'[]')) c
), catalogs AS (
 SELECT DISTINCT ds AS id FROM runs
 CROSS JOIN LATERAL jsonb_array_elements_text(COALESCE(NULLIF(v#>'{retrieval,dataset_ids}','null'),'[]')) ds
)
SELECT jsonb_build_object(
 'status',CASE WHEN count(*) FILTER(WHERE v->>'status'='retrieved' AND v->>'provider_status'='received')>0 THEN 'used'
   WHEN count(*) FILTER(WHERE v->>'status'='degraded' OR (v->>'status'='retrieved' AND v->>'provider_status'='failed'))>0 THEN 'degraded'
   WHEN count(*) FILTER(WHERE (v->>'provider_status'='context_limit' OR v->>'status'='context_limit'))>0 THEN 'context_limit'
   WHEN count(*) FILTER(WHERE v->>'status'='no_match')>0 THEN 'no_match'
   WHEN count(*) FILTER(WHERE v->>'status'='disabled')>0 THEN 'disabled' ELSE 'not_requested' END,
 'documents',(SELECT count(DISTINCT doc) FROM chunks),
 'datasets',(SELECT COALESCE(jsonb_agg(id ORDER BY id),'[]') FROM catalogs),
 'knowledge_version',max(NULLIF(v#>>'{retrieval,knowledge_version}','')),
 'ragflow_version',max(NULLIF(v#>>'{retrieval,version}','')),
 'provider_tokens',COALESCE(sum((v->>'provider_tokens')::bigint),0),
 'retrieval_hits',count(*) FILTER(WHERE v->>'status'='retrieved'),
 'provider_received',count(*) FILTER(WHERE v->>'provider_status'='received' AND v->>'status'='retrieved'),
 'refinements_applied',count(*) FILTER(WHERE v->>'refinement_status'='applied' AND v->>'status'='retrieved'),
 'refinements_without_supported_change',count(*) FILTER(WHERE v->>'refinement_status'='no_supported_change'),
 'context_limited',count(*) FILTER(WHERE (v->>'provider_status'='context_limit' OR v->>'status'='context_limit')),
 'gaps',COALESCE(jsonb_agg(DISTINCT v->>'error') FILTER(WHERE NULLIF(v->>'error','') IS NOT NULL),'[]'),
 'official_references',(SELECT COALESCE(jsonb_agg(ref),'[]') FROM (
    SELECT DISTINCT ON (ref->>'url') ref
    FROM runs CROSS JOIN LATERAL jsonb_array_elements(COALESCE(NULLIF(v->'official_references','null'),'[]')) ref
    ORDER BY ref->>'url' LIMIT 6
 ) candidates),
 'truncated',EXISTS(SELECT 1 FROM runs CROSS JOIN LATERAL jsonb_array_elements(COALESCE(NULLIF(v->'injected','null'),'[]')) i WHERE i->>'truncated'='true'))
FROM runs`, id, generation, skill.Version).Scan(&summary)
	return summary, err
}
