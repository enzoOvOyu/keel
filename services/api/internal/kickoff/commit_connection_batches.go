package kickoff

import (
	"context"
	"slices"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/kickoff/jobs"
)

// 每个新建端接连同自己的端口和线缆在同一事务内写入。大块生成端接曾在
// 两分钟租约到期后整块回滚；缩小写入检查点让正式队列能够逐批续写。
func boundGeneratedConnectionWrites(ctx context.Context, tx pgx.Tx, job jobs.Job, input commitPayload, chunk uuid.UUID, candidates []reviewCandidate) ([]reviewCandidate, error) {
	const batchSize = 48
	if len(candidates) <= batchSize {
		return candidates, nil
	}
	for _, candidate := range candidates {
		if candidate.Generation == nil || textField(candidate.Content, "entity_type") != "physical_connection" ||
			candidate.Plan != nil && candidate.Plan.Action != "" && candidate.Plan.Action != "add" {
			return candidates, nil
		}
	}

	batches := make([]uuid.UUID, 0, (len(candidates)-1)/batchSize)
	for start := batchSize; start < len(candidates); start += batchSize {
		id := uuid.NewSHA1(chunk, []byte("planning-connections:"+strconv.Itoa(start)))
		ids := make([]uuid.UUID, 0, batchSize)
		for _, candidate := range candidates[start:min(start+batchSize, len(candidates))] {
			ids = append(ids, candidate.ID)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO kickoff.chunk_run
			(chunk_id,import_id,source_document_id,section_id,stage,state,normalization_revision,row_start,row_count,commit_state)
			SELECT $2,import_id,source_document_id,section_id,stage,state,normalization_revision||':write:'||$2::uuid::text,row_start,$3,'queued'
			FROM kickoff.chunk_run WHERE chunk_id=$1`, chunk, id, len(ids)); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `UPDATE kickoff.candidate SET chunk_id=$2 WHERE chunk_id=$1 AND candidate_id=ANY($3::uuid[])`, chunk, id, ids); err != nil {
			return nil, err
		}
		batches = append(batches, id)
	}
	if _, err := tx.Exec(ctx, `UPDATE kickoff.chunk_run SET row_count=row_count-$2 WHERE chunk_id=$1`, chunk, len(candidates)-batchSize); err != nil {
		return nil, err
	}
	if i := slices.Index(input.OrderedChunks, chunk); i >= 0 {
		ordered := slices.Insert(input.OrderedChunks, i+1, batches...)
		if _, err := tx.Exec(ctx, `UPDATE kickoff.job SET payload=jsonb_set(payload,'{ordered_chunks}',$3::jsonb)
			WHERE job_id=$1 AND lease_token=$2`, job.ID, job.Token, marsh(ordered)); err != nil {
			return nil, err
		}
	}
	return candidates[:batchSize], nil
}
