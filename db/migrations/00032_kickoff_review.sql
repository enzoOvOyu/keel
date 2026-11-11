-- +goose Up
ALTER TABLE kickoff.import_job ADD COLUMN review_revision bigint NOT NULL DEFAULT 1 CHECK(review_revision>0);
ALTER TABLE kickoff.candidate
 ADD COLUMN target_ci_id uuid,
 ADD COLUMN target_revision bigint,
 ADD COLUMN model_revision_id uuid,
 ADD COLUMN planning_key text,
 ADD COLUMN resolution jsonb NOT NULL DEFAULT '{}',
 ADD COLUMN domain_plan jsonb,
 ADD COLUMN identity_plan jsonb,
 ADD COLUMN diff jsonb NOT NULL DEFAULT '[]',
 ADD COLUMN choices jsonb NOT NULL DEFAULT '[]',
 ADD COLUMN decision_id uuid,
 ADD COLUMN committed_at timestamptz,
 ADD COLUMN result_ci_id uuid;
CREATE TABLE kickoff.review_decision (
 decision_id uuid PRIMARY KEY,
 import_id uuid NOT NULL REFERENCES kickoff.import_job,
 candidate_id uuid NOT NULL REFERENCES kickoff.candidate,
 candidate_revision bigint NOT NULL CHECK(candidate_revision>0),
 actor_id uuid NOT NULL REFERENCES iam.app_user,
 action text NOT NULL CHECK(action IN('accept','reject','select_existing','create_planned','correct','apply_mapping','defer')),
 reason text NOT NULL CHECK(btrim(reason)<>''),
 evidence_refs uuid[] NOT NULL,
 snapshot jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(candidate_id,candidate_revision)
);
ALTER TABLE kickoff.candidate ADD FOREIGN KEY(decision_id) REFERENCES kickoff.review_decision;
CREATE TABLE kickoff.change_set (
 change_set_id uuid PRIMARY KEY,
 import_id uuid NOT NULL REFERENCES kickoff.import_job,
 chunk_id uuid NOT NULL UNIQUE REFERENCES kickoff.chunk_run,
 actor_id uuid NOT NULL REFERENCES iam.app_user,
 review_revision bigint NOT NULL,
 base_cmdb_revision_id uuid,
 results jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE kickoff.chunk_run
 ADD COLUMN commit_state text NOT NULL DEFAULT 'pending' CHECK(commit_state IN('pending','queued','succeeded','failed')),
 ADD COLUMN change_set_id uuid REFERENCES kickoff.change_set,
 ADD COLUMN commit_failure jsonb;
ALTER TABLE kickoff.command_receipt ADD COLUMN response jsonb;
CREATE INDEX kickoff_commit_queue ON kickoff.chunk_run(import_id,commit_state,chunk_id);
-- +goose StatementBegin
CREATE FUNCTION kickoff.reject_review_mutation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 RAISE EXCEPTION 'review decisions and committed change sets are immutable' USING ERRCODE='23514';
END $$;
-- +goose StatementEnd
CREATE TRIGGER review_decision_immutable BEFORE UPDATE OR DELETE ON kickoff.review_decision FOR EACH ROW EXECUTE FUNCTION kickoff.reject_review_mutation();
CREATE TRIGGER change_set_immutable BEFORE UPDATE OR DELETE ON kickoff.change_set FOR EACH ROW EXECUTE FUNCTION kickoff.reject_review_mutation();
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION kickoff.finish_ingestion_worker() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.status IN ('failed','cancelled') AND NEW.payload->>'operation'='commit' THEN
  UPDATE kickoff.chunk_run c SET commit_state='failed',commit_failure=jsonb_build_object('code','COMMIT_WORKER_STOPPED','message','Commit worker stopped; completed groups are retained','retryable',true,'stage','commit','chunk_id',c.chunk_id,'evidence_refs','[]'::jsonb,'request_id',NEW.job_id)
   FROM kickoff.import_job j WHERE j.worker_job_id=NEW.job_id AND c.import_id=j.import_id AND c.commit_state='queued';
  UPDATE kickoff.import_job SET state='partially_committed',active_stage=NULL,revision=revision+1,updated_at=now()
   WHERE worker_job_id=NEW.job_id AND state='committing';
 END IF;
 IF NEW.status IN ('failed','cancelled') THEN
  UPDATE kickoff.import_job SET state=NEW.status,active_stage=NULL,revision=revision+1,updated_at=now(),
   failure=jsonb_build_object('code',CASE WHEN NEW.status='cancelled' THEN 'IMPORT_CANCELLED' ELSE 'WORKER_ATTEMPTS_EXHAUSTED' END,'message','Import processing stopped','retryable',true,'stage','ingestion','chunk_id',NULL,'evidence_refs','[]'::jsonb,'request_id',NEW.job_id)
   WHERE worker_job_id=NEW.job_id AND state IN ('scanning','extracting','inspecting','normalizing');
  UPDATE kickoff.stage_run SET state=NEW.status,finished_at=now() WHERE worker_job_id=NEW.job_id AND state='running';
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION kickoff.finish_ingestion_worker() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.status IN ('failed','cancelled') THEN
  UPDATE kickoff.import_job SET state=NEW.status,active_stage=NULL,revision=revision+1,updated_at=now(),
   failure=jsonb_build_object('code',CASE WHEN NEW.status='cancelled' THEN 'IMPORT_CANCELLED' ELSE 'WORKER_ATTEMPTS_EXHAUSTED' END,'message','Import processing stopped','retryable',true,'stage','ingestion','chunk_id',NULL,'evidence_refs','[]'::jsonb,'request_id',NEW.job_id)
   WHERE worker_job_id=NEW.job_id AND state IN ('scanning','extracting','inspecting','normalizing');
  UPDATE kickoff.stage_run SET state=NEW.status,finished_at=now() WHERE worker_job_id=NEW.job_id AND state='running';
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
ALTER TABLE kickoff.command_receipt DROP COLUMN response;
ALTER TABLE kickoff.chunk_run DROP COLUMN commit_state,DROP COLUMN change_set_id,DROP COLUMN commit_failure;
DROP TABLE kickoff.change_set;
ALTER TABLE kickoff.candidate DROP COLUMN decision_id;
DROP TABLE kickoff.review_decision;
DROP FUNCTION kickoff.reject_review_mutation();
ALTER TABLE kickoff.candidate DROP COLUMN target_ci_id,DROP COLUMN target_revision,DROP COLUMN model_revision_id,DROP COLUMN planning_key,DROP COLUMN resolution,DROP COLUMN domain_plan,DROP COLUMN identity_plan,DROP COLUMN diff,DROP COLUMN choices,DROP COLUMN committed_at,DROP COLUMN result_ci_id;
ALTER TABLE kickoff.import_job DROP COLUMN review_revision;
