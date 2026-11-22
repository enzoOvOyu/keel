package kickoff

import (
	"context"

	"github.com/google/uuid"
	"keel/services/api/internal/platform/database"
)

func activeSourceConnectionConflicts(ctx context.Context, db database.DBTX, batch []reviewCandidate) (map[uuid.UUID]bool, error) {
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
	rows, err := db.Query(ctx, `SELECT candidate_id FROM kickoff.candidate
WHERE import_id=$1 AND candidate_id=ANY($2) AND review_state NOT IN ('rejected','superseded')`, batch[0].ImportID, ids)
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
