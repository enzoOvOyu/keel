package kickoff

import (
	"context"

	"github.com/google/uuid"
)

// Analyze source-level pairs independently of production CI and port identity.
// Include explicit slot qualifiers so two adapters with the same printed port
// name do not look like a short or a multipoint connection.
func (s *Service) recognitionLinkSummary(ctx context.Context, id uuid.UUID) (map[string]any, error) {
	var out map[string]any
	err := s.IAM.Pool.QueryRow(ctx, `WITH source AS MATERIALIZED (
 SELECT c.source_document_id, c.review_state, c.issue_type, c.change_kind,
   NULLIF(btrim(d.endpoint_a),'') endpoint_a, NULLIF(btrim(d.endpoint_b),'') endpoint_b,
   NULLIF(lower(btrim(d.endpoint_a_device)),'') owner_a, NULLIF(lower(btrim(d.endpoint_b_device)),'') owner_b,
   NULLIF(btrim(d.endpoint_a_port),'') port_a, NULLIF(btrim(d.endpoint_b_port),'') port_b,
   NULLIF(lower(btrim(d.engineering->>'endpoint_a.slot')),'') slot_a,
   NULLIF(lower(btrim(d.engineering->>'endpoint_b.slot')),'') slot_b,
   NULLIF(btrim(d.engineering->>'endpoint_a.breakout_channel'),'') channel_a,
   NULLIF(btrim(d.engineering->>'endpoint_b.breakout_channel'),'') channel_b,
   NULLIF(lower(btrim(d.engineering->>'network.plane_label')),'') plane
 FROM kickoff.candidate c
 CROSS JOIN LATERAL jsonb_to_record(c.content->'attributes') d(
   endpoint_a text,endpoint_b text,endpoint_a_device text,endpoint_b_device text,endpoint_a_port text,endpoint_b_port text,engineering jsonb)
 WHERE c.import_id=$1 AND c.review_state NOT IN ('superseded','rejected')
   AND c.content->>'entity_type'='physical_connection'
), pairs AS MATERIALIZED (
 SELECT source_document_id, plane, jsonb_build_array(owner_a,slot_a,port_a,channel_a) a, jsonb_build_array(owner_b,slot_b,port_b,channel_b) b
 FROM source WHERE endpoint_a IS NOT NULL AND endpoint_b IS NOT NULL
 AND owner_a IS NOT NULL AND owner_b IS NOT NULL AND port_a IS NOT NULL AND port_b IS NOT NULL
), repeated AS (
 SELECT count(*) n FROM pairs WHERE a<>b GROUP BY source_document_id,plane,LEAST(a,b),GREATEST(a,b) HAVING count(*)>1
), multiple_peers AS (
 SELECT 1 FROM (SELECT source_document_id,a endpoint,b peer FROM pairs WHERE a<>b UNION ALL SELECT source_document_id,b,a FROM pairs WHERE a<>b) sides
 GROUP BY source_document_id,endpoint HAVING count(DISTINCT peer)>1
)
SELECT jsonb_build_object(
 'candidates',(SELECT count(*) FROM source),
 'source_complete',(SELECT count(*) FROM source WHERE endpoint_a IS NOT NULL AND endpoint_b IS NOT NULL),
 'validated',(SELECT count(*) FROM source WHERE issue_type='ready_to_relate' OR review_state='accepted'),
 'needs_review',(SELECT count(*) FROM source WHERE review_state='needs_input'),
 'conflicting',(SELECT count(*) FROM source WHERE change_kind='conflict'),
 'repeated_source_pairs',(SELECT COALESCE(sum(n-1),0) FROM repeated),
 'source_ports_with_multiple_peers',(SELECT count(*) FROM multiple_peers),
 'same_source_endpoint',(SELECT count(*) FROM pairs WHERE a=b))`, id).Scan(&out)
	return out, err
}
