-- +goose Up
CREATE INDEX kickoff_candidate_commit_chunk ON kickoff.candidate (chunk_id, candidate_id)
WHERE review_state='accepted' AND committed_at IS NULL;

-- +goose Down
DROP INDEX kickoff.kickoff_candidate_commit_chunk;
