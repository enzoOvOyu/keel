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
 SELECT c.source_document_id, c.review_state, c.issue_type, c.change_kind, c.committed_at,
   NULLIF(btrim(d.endpoint_a),'') endpoint_a, NULLIF(btrim(d.endpoint_b),'') endpoint_b,
   NULLIF(lower(btrim(d.endpoint_a_device)),'') owner_a, NULLIF(lower(btrim(d.endpoint_b_device)),'') owner_b,
   NULLIF(btrim(d.endpoint_a_port),'') port_a, NULLIF(btrim(d.endpoint_b_port),'') port_b,
   NULLIF(lower(btrim(d.engineering->>'endpoint_a.slot')),'') slot_a,
   NULLIF(lower(btrim(d.engineering->>'endpoint_b.slot')),'') slot_b,
   NULLIF(btrim(d.engineering->>'endpoint_a.breakout_channel'),'') channel_a,
   NULLIF(btrim(d.engineering->>'endpoint_b.breakout_channel'),'') channel_b,
   NULLIF(lower(btrim(d.engineering->>'network.plane_label')),'') plane,
   NULLIF(lower(btrim(d.engineering->>'source.deployment_phase')),'') phase,
   NULLIF(lower(btrim(d.engineering->>'source.design_alternative')),'') alternative
 FROM kickoff.candidate c
 CROSS JOIN LATERAL jsonb_to_record(c.content->'attributes') d(
   endpoint_a text,endpoint_b text,endpoint_a_device text,endpoint_b_device text,endpoint_a_port text,endpoint_b_port text,engineering jsonb)
 WHERE c.import_id=$1 AND c.review_state NOT IN ('superseded','rejected')
   AND c.content->>'entity_type'='physical_connection'
), pairs AS MATERIALIZED (
 SELECT source_document_id, plane, phase, alternative,
   jsonb_build_array(owner_a,slot_a,port_a,channel_a) a, jsonb_build_array(owner_b,slot_b,port_b,channel_b) b
 FROM source WHERE endpoint_a IS NOT NULL AND endpoint_b IS NOT NULL
 AND owner_a IS NOT NULL AND owner_b IS NOT NULL AND port_a IS NOT NULL AND port_b IS NOT NULL
), repeated AS (
 SELECT count(*) n FROM pairs WHERE a<>b GROUP BY source_document_id,plane,phase,alternative,LEAST(a,b),GREATEST(a,b) HAVING count(*)>1
), sides AS MATERIALIZED (
 SELECT source_document_id,plane,phase,alternative,a endpoint,b peer FROM pairs WHERE a<>b
 UNION ALL SELECT source_document_id,plane,phase,alternative,b,a FROM pairs WHERE a<>b
), multiple_peers AS (
 SELECT source_document_id,endpoint FROM sides
 GROUP BY source_document_id,endpoint HAVING count(DISTINCT peer)>1
), scoped_multiple_peers AS (
 SELECT DISTINCT source_document_id,endpoint FROM (
   SELECT source_document_id,endpoint FROM sides
   GROUP BY source_document_id,plane,phase,alternative,endpoint HAVING count(DISTINCT peer)>1
 ) matches
)
SELECT jsonb_build_object(
 'candidates',(SELECT count(*) FROM source),
 'source_complete',(SELECT count(*) FROM source WHERE endpoint_a IS NOT NULL AND endpoint_b IS NOT NULL),
 'validated',(SELECT count(*) FROM source WHERE issue_type='ready_to_relate' OR committed_at IS NOT NULL),
 'needs_review',(SELECT count(*) FROM source WHERE review_state='needs_input'),
 'conflicting',(SELECT count(*) FROM source WHERE change_kind='conflict'),
 'repeated_source_pairs',(SELECT COALESCE(sum(n-1),0) FROM repeated),
 'source_ports_with_multiple_peers',(SELECT count(*) FROM multiple_peers),
 'source_ports_with_multiple_peers_in_scope',(SELECT count(*) FROM scoped_multiple_peers),
 'source_ports_with_peers_across_scopes',(SELECT count(*) FROM multiple_peers) - (SELECT count(*) FROM scoped_multiple_peers),
 'same_source_endpoint',(SELECT count(*) FROM pairs WHERE a=b))`, id).Scan(&out)
	return out, err
}
