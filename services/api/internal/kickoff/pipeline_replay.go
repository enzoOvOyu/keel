package kickoff

import (
	"context"

	"github.com/google/uuid"
	"keel/services/api/internal/kickoff/ingestion"
)

type parsedReplay struct {
	key, hash string
	rows      int
}

// Replay only the exact approved source in the same project. Parsed slices are
// immutable and already carry the worksheet/cell/merge/formula provenance.
func (s *Service) replaySource(ctx context.Context, file, previous uuid.UUID, parserRevision string) ([]parsedReplay, error) {
	_, generation, err := s.engineeringRevision(ctx, previous)
	if err != nil {
		return nil, err
	}
	rows, err := s.IAM.Pool.Query(ctx, `WITH selected AS MATERIALIZED (
 SELECT i.import_id
 FROM kickoff.import_file i
 WHERE i.source_document_id=$1 AND i.import_id=$2 AND i.state='succeeded'
), chunks AS MATERIALIZED (
 SELECT p.object_key,p.sha256,p.parser_revision,sec.name,c.row_start,c.row_count
 FROM selected j JOIN kickoff.chunk_run c USING(import_id)
 JOIN kickoff.parsed_artifact p USING(chunk_id) JOIN kickoff.section sec USING(section_id)
 WHERE c.source_document_id=$1 AND c.stage='normalize' AND c.state='succeeded' AND c.normalization_revision=$4
)
SELECT object_key,sha256,row_count FROM chunks
WHERE NOT EXISTS(SELECT 1 FROM chunks WHERE parser_revision<>$3)
ORDER BY name,row_start,object_key`, file, previous, parserRevision, generation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []parsedReplay{}
	for rows.Next() {
		var item parsedReplay
		if err = rows.Scan(&item.key, &item.hash, &item.rows); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func (s *Service) emitReplayedRows(ctx context.Context, replay []parsedReplay, skip int, count *int, emit ingestion.Emit) error {
	for _, artifact := range replay {
		if *count+artifact.rows <= skip {
			*count += artifact.rows
			continue
		}
		rows, err := s.engineeringRows(ctx, artifact.key, artifact.hash)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if err = emit(row); err != nil {
				return err
			}
		}
	}
	return nil
}
