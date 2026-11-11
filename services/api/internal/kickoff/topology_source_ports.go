package kickoff

import (
	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	"net/http"
	"strings"
)

// Explicit names/aliases from resolved inventory are the only bridge from a
// source endpoint to a canonical asset. Ambiguous aliases are never adopted.
func (s *Service) topologySourcePorts(r *http.Request, project uuid.UUID, dep *uuid.UUID, aliases map[string][]uuid.UUID) (map[uuid.UUID][]map[string]any, error) {
	names := []string{}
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
 SELECT c.candidate_id,c.import_id,c.content->'attributes' a,c.content->'field_evidence' evidence FROM kickoff.candidate c JOIN kickoff.import_job j USING(import_id)
 WHERE j.tenant_id=$1 AND j.project_id=$2 AND ($3::uuid IS NULL OR j.deployment_id=$3) AND c.review_state NOT IN('rejected','superseded') AND c.content->>'entity_type'='physical_connection'
 ), endpoints AS (
 SELECT candidate_id,import_id,coalesce(a->>'endpoint_a_device',a->'engineering'->>'endpoint_a.device') owner,coalesce(a->>'endpoint_a_port',a->'engineering'->>'endpoint_a.port') port,
 (SELECT f->>'project_evidence_ref' FROM jsonb_array_elements(evidence) f WHERE f->>'field_path' IN('endpoint_a','endpoint_a_port','engineering.endpoint_a.port') AND f->>'project_evidence_ref' IS NOT NULL LIMIT 1) proof FROM sources
 UNION ALL
 SELECT candidate_id,import_id,coalesce(a->>'endpoint_b_device',a->'engineering'->>'endpoint_b.device'),coalesce(a->>'endpoint_b_port',a->'engineering'->>'endpoint_b.port'),
 (SELECT f->>'project_evidence_ref' FROM jsonb_array_elements(evidence) f WHERE f->>'field_path' IN('endpoint_b','endpoint_b_port','engineering.endpoint_b.port') AND f->>'project_evidence_ref' IS NOT NULL LIMIT 1) FROM sources
 ) SELECT DISTINCT ON(lower(btrim(owner)),btrim(port)) lower(btrim(owner)),btrim(port),proof FROM endpoints WHERE lower(btrim(owner))=ANY($4::text[]) AND btrim(coalesce(port,''))<>'' ORDER BY lower(btrim(owner)),btrim(port),candidate_id`, iam.Current(r).TenantID, project, dep, names)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	seen := map[uuid.UUID]map[string]bool{}
	for rows.Next() {
		var owner, name string
		var proof *string
		if e = rows.Scan(&owner, &name, &proof); e != nil {
			return nil, e
		}
		ids := aliases[strings.ToLower(strings.TrimSpace(owner))]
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
