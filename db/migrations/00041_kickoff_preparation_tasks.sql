-- +goose Up
CREATE TABLE kickoff.preparation_task (
 task_id uuid PRIMARY KEY, worker_job_id uuid NOT NULL REFERENCES kickoff.job,
 tenant_id uuid NOT NULL REFERENCES iam.tenant, project_id uuid NOT NULL REFERENCES project.project,
 deployment_id uuid REFERENCES project.deployment, actor_id uuid NOT NULL,
 stage text NOT NULL DEFAULT 'scope', view_scope text[] NOT NULL,
 asset_ids uuid[] NOT NULL DEFAULT '{}', processed integer NOT NULL DEFAULT 0,
 scenario_revision_id uuid, cmdb_revision_id uuid REFERENCES cmdb.revision,
 readiness_id uuid, failure jsonb, created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now()
);
-- +goose Down
DROP TABLE kickoff.preparation_task;
