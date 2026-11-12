-- +goose Up
ALTER TABLE kickoff.import_job ADD COLUMN equipment_profiles text[] NOT NULL DEFAULT '{}';
-- +goose Down
ALTER TABLE kickoff.import_job DROP COLUMN equipment_profiles;
