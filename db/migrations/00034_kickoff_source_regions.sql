-- +goose Up
ALTER TABLE kickoff.mapping_revision ADD COLUMN source_region jsonb;
ALTER TABLE kickoff.candidate ADD COLUMN semantic_suggestion jsonb;
ALTER TABLE kickoff.import_job ADD COLUMN resolved_generation bigint NOT NULL DEFAULT 0;
-- +goose Down
ALTER TABLE kickoff.import_job DROP COLUMN resolved_generation;
ALTER TABLE kickoff.candidate DROP COLUMN semantic_suggestion;
ALTER TABLE kickoff.mapping_revision DROP COLUMN source_region;
