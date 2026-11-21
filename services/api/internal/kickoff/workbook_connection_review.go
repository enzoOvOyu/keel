package kickoff

import (
	"context"

	"github.com/google/uuid"
)

func (s *Service) activeSourceConnectionConflicts(ctx context.Context, batch []reviewCandidate) (map[uuid.UUID]bool, error) {
	wanted := map[uuid.UUID]bool{}
	for _, candidate := range batch {
		for _, ref := range sourceConflictMembers(candidate) {
			wanted[ref] = true
		}
	}
	if len(wanted) == 0 {
		return nil, nil
	}
	ids := make([]uuid.UUID, 0, len(wanted))
	for id := range wanted {
		ids = append(ids, id)
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT candidate_id FROM kickoff.candidate
WHERE import_id=$1 AND candidate_id=ANY($2) AND review_state NOT IN ('rejected','superseded')
 AND NOT EXISTS(SELECT 1 FROM jsonb_array_elements(content->'field_evidence') f
  WHERE f->>'resolution_rule_ref'='human-review-v1' AND f->>'field_path' IN ('endpoint_a','endpoint_b'))`, batch[0].ImportID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	active := map[uuid.UUID]bool{}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		active[id] = true
	}
	return active, rows.Err()
}
