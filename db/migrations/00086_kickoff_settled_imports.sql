-- +goose Up
UPDATE kickoff.import_job j
SET state='completed', active_stage=NULL, revision=revision+1, updated_at=now()
WHERE j.state='partially_committed'
  AND EXISTS (SELECT 1 FROM kickoff.candidate c WHERE c.import_id=j.import_id AND c.committed_at IS NOT NULL)
  AND NOT EXISTS (SELECT 1 FROM kickoff.candidate c WHERE c.import_id=j.import_id
                  AND c.committed_at IS NULL AND c.review_state NOT IN ('rejected','superseded'))
  AND NOT EXISTS (SELECT 1 FROM kickoff.chunk_run k WHERE k.import_id=j.import_id AND k.commit_state='failed')
  AND NOT EXISTS (SELECT 1 FROM kickoff.import_file f WHERE f.import_id=j.import_id AND f.state='failed');

-- +goose Down
-- Settled imports reflect successful writes and terminal review decisions.
SELECT 1;
