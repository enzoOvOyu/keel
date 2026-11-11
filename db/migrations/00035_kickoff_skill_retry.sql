-- +goose Up
ALTER TABLE kickoff.skill_invocation ADD COLUMN worker_job_id uuid REFERENCES kickoff.job;
ALTER TABLE kickoff.skill_invocation DROP CONSTRAINT skill_invocation_import_id_section_id_normalization_generat_key;
ALTER TABLE kickoff.skill_invocation ADD CONSTRAINT kickoff_skill_worker_attempt UNIQUE(import_id,section_id,normalization_generation,worker_job_id);
-- +goose Down
ALTER TABLE kickoff.skill_invocation DROP CONSTRAINT kickoff_skill_worker_attempt;
-- Refuse rollback when retained retry history cannot fit the old key; never delete history.
ALTER TABLE kickoff.skill_invocation ADD CONSTRAINT skill_invocation_import_id_section_id_normalization_generat_key UNIQUE(import_id,section_id,normalization_generation);
ALTER TABLE kickoff.skill_invocation DROP COLUMN worker_job_id;
