-- +goose Up
-- Internal deterministic generation provenance, never writable by model output/API payload.
ALTER TABLE kickoff.candidate ADD COLUMN planning_generation_id uuid REFERENCES kickoff.planning_run(generation_id);
-- +goose Down
ALTER TABLE kickoff.candidate DROP COLUMN planning_generation_id;
