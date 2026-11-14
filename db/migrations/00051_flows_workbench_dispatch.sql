-- +goose Up
-- Dispatch receipt only; Kestra remains the execution/task state authority.
CREATE TABLE flows.workbench_command (
 request_id uuid PRIMARY KEY,
 project_id uuid NOT NULL REFERENCES project.project,
 initiated_by uuid NOT NULL REFERENCES iam.app_user,
 idempotency_key text NOT NULL,
 request_hash text NOT NULL,
 flow_id text NOT NULL,
 flow_revision integer NOT NULL CHECK(flow_revision>0),
 kestra_execution_id text,
 dispatch_state text NOT NULL CHECK(dispatch_state IN('accepted','dispatched','unknown','failed')),
 error text,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(project_id,idempotency_key)
);
-- +goose Down
DROP TABLE flows.workbench_command;
