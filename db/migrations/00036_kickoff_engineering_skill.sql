-- +goose Up
CREATE TABLE kickoff.engineering_checkpoint (
 import_id uuid NOT NULL REFERENCES kickoff.import_job,
 normalization_generation bigint NOT NULL,
 skill_version text NOT NULL,
 step text NOT NULL,
 subject_id uuid NOT NULL,
 worker_job_id uuid NOT NULL REFERENCES kickoff.job,
 state text NOT NULL,
 result jsonb NOT NULL DEFAULT '{}',
 updated_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(import_id,normalization_generation,skill_version,step,subject_id)
);
-- +goose Down
DROP TABLE kickoff.engineering_checkpoint;
