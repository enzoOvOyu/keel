-- +goose Up
CREATE SCHEMA flows;
CREATE TABLE flows.job_definition (
 task_key text PRIMARY KEY, domain text NOT NULL CHECK(domain IN('fabric','provision')),
 definition jsonb NOT NULL CHECK(jsonb_typeof(definition)='object')
);
CREATE TABLE flows.binding (
 project_id uuid NOT NULL REFERENCES project.project(project_id), task_key text NOT NULL REFERENCES flows.job_definition,
 namespace text NOT NULL, flow_id text NOT NULL, flow_revision integer NOT NULL CHECK(flow_revision>0),
 binding_revision bigint NOT NULL DEFAULT 1, updated_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(project_id,task_key)
);
CREATE TABLE flows.execution (
 keel_execution_id uuid PRIMARY KEY, project_id uuid NOT NULL REFERENCES project.project,
 deployment_id uuid REFERENCES project.deployment, initiated_by uuid NOT NULL REFERENCES iam.app_user,
 task_key text NOT NULL REFERENCES flows.job_definition, namespace text NOT NULL, flow_id text NOT NULL,
 flow_revision integer NOT NULL, binding_revision bigint NOT NULL,
 idempotency_key text NOT NULL, request_hash text NOT NULL, request jsonb NOT NULL,
 kestra_execution_id text UNIQUE, status text NOT NULL DEFAULT 'queued', native_state text NOT NULL DEFAULT '',
 business_status text NOT NULL DEFAULT 'not_evaluated' CHECK(business_status='not_evaluated'),
 outputs jsonb, result_valid boolean, error text,
 created_at timestamptz NOT NULL DEFAULT now(), started_at timestamptz, ended_at timestamptz, last_synced_at timestamptz,
 UNIQUE(project_id,idempotency_key)
);
CREATE INDEX ON flows.execution(project_id,keel_execution_id);
INSERT INTO iam.permission(code,scope) VALUES('flows.manage','project');
UPDATE iam.permission SET scope='project' WHERE code IN('flows.read','autojobs.execution.read','autojobs.execution.launch','autojobs.execution.manage');
-- Existing protected project templates inherit read; execution and authoring grants remain explicit.
INSERT INTO iam.role_permission(role_id,permission_code)
SELECT role_id,p FROM iam.role CROSS JOIN unnest(ARRAY['flows.read','autojobs.execution.read']) p
WHERE protected AND scope='project' ON CONFLICT DO NOTHING;
INSERT INTO iam.role_permission(role_id,permission_code)
SELECT role_id,p FROM iam.role CROSS JOIN unnest(ARRAY['flows.manage','autojobs.execution.launch','autojobs.execution.manage']) p
WHERE protected AND scope='project' AND name IN('DL','DE','NE','SE','R&D') ON CONFLICT DO NOTHING;
-- +goose Down
DROP SCHEMA flows CASCADE;
DELETE FROM iam.role_permission WHERE permission_code='flows.manage';
DELETE FROM iam.permission WHERE code='flows.manage';
