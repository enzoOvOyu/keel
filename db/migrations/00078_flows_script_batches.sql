-- +goose Up
-- Submission metadata only. Kestra owns execution, task state, logs and artifacts.
CREATE TABLE flows.script_batch (
 batch_id uuid PRIMARY KEY REFERENCES flows.workbench_command(request_id),
 project_id uuid NOT NULL REFERENCES project.project(project_id),
 deployment_id uuid REFERENCES project.deployment(deployment_id),
 name text NOT NULL,
 caller_module text NOT NULL CHECK(caller_module IN ('flows','fabric','provision')),
 business_ref text,
 language text NOT NULL CHECK(language IN ('shell','python')),
 script_sha256 text NOT NULL,
 target_count integer NOT NULL CHECK(target_count>0),
 metadata jsonb NOT NULL
);
CREATE INDEX script_batch_project_created ON flows.script_batch(project_id,batch_id);
-- +goose Down
DROP TABLE flows.script_batch;
