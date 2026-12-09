package knowledge

import (
	"context"

	"github.com/google/uuid"
)

// Compiled rules use the same approved source + pack as retrieval. Filtering by
// exact model revision prevents a related product's cabinet profile leaking in.
type BoundDocumentClause struct {
	Model, Source, Chunk uuid.UUID
	URL                  string
	Text                 string
}

func (s *Service) BoundDocumentClauses(ctx context.Context, pack uuid.UUID, models []uuid.UUID) ([]BoundDocumentClause, error) {
	rows, err := s.IAM.Pool.Query(ctx, `SELECT m.id,s.source_revision_id,c.chunk_id,s.canonical_url,c.text
	FROM platform.knowledge_pack p JOIN platform.knowledge_source s ON s.source_revision_id=ANY(p.source_revision_ids)
	CROSS JOIN unnest($2::uuid[]) m(id) JOIN platform.knowledge_chunk c ON c.section='Keel architecture program '||m.id::text
	WHERE p.revision_id=$1 AND p.state='passed' AND c.source_revision_id=s.source_revision_id
	AND s.state IN ('approved','superseded') AND `+reviewedEngineeringIndex+` ORDER BY s.source_revision_id,c.ordinal`, pack, models)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BoundDocumentClause
	for rows.Next() {
		var v BoundDocumentClause
		if err = rows.Scan(&v.Model, &v.Source, &v.Chunk, &v.URL, &v.Text); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
