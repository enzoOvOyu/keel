-- +goose Up
ALTER TABLE provision.implementation_plan ADD COLUMN status text NOT NULL DEFAULT 'confirmed' CHECK (status IN ('draft','confirmed')),
 ADD COLUMN ip_plan_revision_ids uuid[] NOT NULL DEFAULT '{}',
 ADD COLUMN runner_script text;
CREATE TABLE provision.implementation_registration (
 run_id uuid NOT NULL REFERENCES provision.implementation_run(run_id) ON DELETE CASCADE,
 target_id uuid NOT NULL REFERENCES provision.install_target(target_id) ON DELETE CASCADE,
 baseline_id uuid UNIQUE REFERENCES provision.baseline_run(baseline_id) ON DELETE CASCADE,
 attempt integer NOT NULL DEFAULT 1, state text NOT NULL DEFAULT 'pending', message text NOT NULL DEFAULT '', PRIMARY KEY (run_id,target_id)
);
-- +goose Down
DROP TABLE provision.implementation_registration;
ALTER TABLE provision.implementation_plan DROP COLUMN runner_script,DROP COLUMN ip_plan_revision_ids,DROP COLUMN status;
