-- +goose Up
ALTER TABLE kickoff.job DROP CONSTRAINT job_kind_check, DROP CONSTRAINT job_scope_check;
ALTER TABLE kickoff.job ADD CONSTRAINT job_kind_check CHECK(kind IN('import','projection','knowledge_ingest','knowledge_pack','fabric'));
ALTER TABLE kickoff.job ADD CONSTRAINT job_scope_check CHECK((kind IN('import','projection','fabric') AND tenant_id IS NOT NULL AND project_id IS NOT NULL) OR(kind IN('knowledge_ingest','knowledge_pack') AND tenant_id IS NULL AND project_id IS NULL));
CREATE TABLE fabric.background_task(
 task_id uuid PRIMARY KEY,job_id uuid NOT NULL UNIQUE REFERENCES kickoff.job,
 tenant_id uuid NOT NULL,project_id uuid NOT NULL,deployment_id uuid,actor_id uuid NOT NULL REFERENCES iam.app_user,
 workspace_id uuid NOT NULL,workspace_revision bigint NOT NULL,
 kind text NOT NULL CHECK(kind IN('plan_generation','device_review','configuration_preview')),
 request_id uuid NOT NULL,request jsonb NOT NULL,
 state text NOT NULL DEFAULT 'queued' CHECK(state IN('queued','running','succeeded','failed')),
 target_count integer NOT NULL DEFAULT 0,attempt integer NOT NULL DEFAULT 0,
 result jsonb,message text,created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(workspace_id,workspace_revision)REFERENCES fabric.input_snapshot,
 FOREIGN KEY(tenant_id,project_id)REFERENCES project.project(tenant_id,project_id),
 UNIQUE(project_id,actor_id,request_id)
);
CREATE INDEX fabric_background_scope ON fabric.background_task(project_id,deployment_id,created_at DESC,task_id DESC);
CREATE INDEX fabric_background_kind_scope ON fabric.background_task(project_id,deployment_id,kind,workspace_revision,created_at DESC,task_id DESC);
-- +goose Down
DROP TABLE fabric.background_task;
DELETE FROM kickoff.job WHERE kind='fabric';
ALTER TABLE kickoff.job DROP CONSTRAINT job_kind_check, DROP CONSTRAINT job_scope_check;
ALTER TABLE kickoff.job ADD CONSTRAINT job_kind_check CHECK(kind IN('import','projection','knowledge_ingest','knowledge_pack'));
ALTER TABLE kickoff.job ADD CONSTRAINT job_scope_check CHECK((kind IN('import','projection') AND tenant_id IS NOT NULL AND project_id IS NOT NULL) OR(kind IN('knowledge_ingest','knowledge_pack') AND tenant_id IS NULL AND project_id IS NULL));
