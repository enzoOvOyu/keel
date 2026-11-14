-- +goose Up
ALTER TABLE kickoff.interactive_plan ADD COLUMN input_version bigint NOT NULL DEFAULT 1;
CREATE TABLE kickoff.planning_input_version (
 plan_id uuid NOT NULL REFERENCES kickoff.interactive_plan,version bigint NOT NULL,
 source_document_id uuid NOT NULL REFERENCES kickoff.source_document,input jsonb NOT NULL,input_hash text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),PRIMARY KEY(plan_id,version)
);
INSERT INTO kickoff.planning_input_version SELECT plan_id,1,source_document_id,input,input_hash,created_at FROM kickoff.interactive_plan;
CREATE TRIGGER planning_input_immutable BEFORE UPDATE OR DELETE ON kickoff.planning_input_version FOR EACH ROW EXECUTE FUNCTION kickoff.reject_review_mutation();
CREATE TABLE kickoff.planning_run (
 generation_id uuid PRIMARY KEY,plan_id uuid NOT NULL REFERENCES kickoff.interactive_plan,input_version bigint NOT NULL,
 proposal_revision bigint NOT NULL,worker_job_id uuid NOT NULL REFERENCES kickoff.job,state text NOT NULL DEFAULT 'queued',stage text NOT NULL DEFAULT 'matching',
 request jsonb NOT NULL,matched_input jsonb,proposal jsonb,source_document_id uuid REFERENCES kickoff.source_document,
 solutions jsonb NOT NULL DEFAULT '[]',metrics jsonb NOT NULL DEFAULT '{}',error text,
 staged_solution text,staged_count bigint NOT NULL DEFAULT 0,record_count bigint NOT NULL DEFAULT 0,
 staging_state text,stage_error text,stage_job_id uuid REFERENCES kickoff.job,created_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(plan_id,input_version) REFERENCES kickoff.planning_input_version
);
CREATE INDEX planning_run_plan ON kickoff.planning_run(plan_id,generation_id);
CREATE UNIQUE INDEX planning_one_generation ON kickoff.planning_run(plan_id) WHERE state IN('queued','running');
-- These are versioned calculation drafts, never a second CMDB asset/relationship authority.
CREATE TABLE kickoff.planning_record (
 generation_id uuid NOT NULL REFERENCES kickoff.planning_run,solution_key text NOT NULL,record_key text NOT NULL,
 kind text NOT NULL,group_key text NOT NULL DEFAULT '',record jsonb NOT NULL,
 PRIMARY KEY(generation_id,solution_key,record_key)
);
CREATE INDEX planning_records_kind ON kickoff.planning_record(generation_id,solution_key,kind,record_key);
CREATE TABLE kickoff.planning_resource_file (
 source_document_id uuid PRIMARY KEY REFERENCES kickoff.source_document,parsed_object_key text NOT NULL,summary jsonb NOT NULL
);
-- +goose Down
DROP TABLE kickoff.planning_resource_file,kickoff.planning_record,kickoff.planning_run,kickoff.planning_input_version;
ALTER TABLE kickoff.interactive_plan DROP COLUMN input_version;
