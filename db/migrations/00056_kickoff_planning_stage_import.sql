-- +goose Up
-- Each reviewed generation has its own adoption batch; edits retain the original
-- plan and previous CMDB commits, rather than reopening a completed import.
ALTER TABLE kickoff.planning_run ADD COLUMN staging_import_id uuid REFERENCES kickoff.import_job(import_id);
CREATE INDEX interactive_plan_created ON kickoff.interactive_plan(created_at DESC,plan_id DESC);
-- +goose Down
DROP INDEX kickoff.interactive_plan_created;
ALTER TABLE kickoff.planning_run DROP COLUMN staging_import_id;
