-- +goose Up
CREATE SCHEMA validation;

UPDATE iam.permission SET scope='project' WHERE code='validation.read';
INSERT INTO iam.permission(code,scope) VALUES
 ('validation.run','project'),('validation.disposition','project'),('validation.signoff','project');
INSERT INTO iam.role_permission(role_id,permission_code)
SELECT r.role_id,p.code FROM iam.role r CROSS JOIN iam.permission p
WHERE r.protected AND r.scope IN ('project','deployment') AND
 ((r.name IN ('DL','DE','NE','SE','OPS','Observer') AND p.code='validation.read')
  OR (r.name IN ('DL','DE','NE','SE','OPS') AND p.code IN ('validation.run','validation.disposition'))
  OR (r.name='DL' AND p.code='validation.signoff'))
ON CONFLICT DO NOTHING;

ALTER TABLE kickoff.job DROP CONSTRAINT job_kind_check, DROP CONSTRAINT job_scope_check;
ALTER TABLE kickoff.job ADD CONSTRAINT job_kind_check
 CHECK (kind IN ('import','projection','knowledge_ingest','knowledge_pack','fabric','provision_boot','lifecycle_comparison'));
ALTER TABLE kickoff.job ADD CONSTRAINT job_scope_check
 CHECK ((kind IN ('import','projection','fabric','provision_boot','lifecycle_comparison') AND tenant_id IS NOT NULL AND project_id IS NOT NULL)
 OR (kind IN ('knowledge_ingest','knowledge_pack') AND tenant_id IS NULL AND project_id IS NULL));

CREATE TABLE validation.comparison_run (
 run_id uuid PRIMARY KEY,
 tenant_id uuid NOT NULL REFERENCES iam.tenant,
 project_id uuid NOT NULL REFERENCES project.project ON DELETE CASCADE,
 deployment_id uuid,
 actor_id uuid NOT NULL REFERENCES iam.app_user,
 job_id uuid REFERENCES kickoff.job ON DELETE SET NULL,
 previous_run_id uuid REFERENCES validation.comparison_run ON DELETE CASCADE,
 request_key text NOT NULL,
 request_hash text NOT NULL,
 scope_hash text NOT NULL,
 state text NOT NULL CHECK (state IN ('queued','running','complete','partial','failed','cancelled')),
 document jsonb NOT NULL,
 frozen_inputs jsonb NOT NULL DEFAULT '{}',
 started_at timestamptz,
 completed_at timestamptz,
 message text,
 FOREIGN KEY (project_id,deployment_id) REFERENCES project.deployment(project_id,deployment_id) ON DELETE CASCADE,
 UNIQUE NULLS NOT DISTINCT (tenant_id,project_id,deployment_id,actor_id,request_key)
);
CREATE INDEX validation_run_scope ON validation.comparison_run(tenant_id,project_id,deployment_id,run_id DESC);

CREATE TABLE validation.comparison_finding (
 finding_id uuid PRIMARY KEY,
 run_id uuid NOT NULL REFERENCES validation.comparison_run ON DELETE CASCADE,
 subject_key text NOT NULL,
 asset_id uuid,
 label text NOT NULL,
 domain text NOT NULL,
 outcome text NOT NULL,
 severity text NOT NULL,
 priority smallint NOT NULL,
 blocking boolean NOT NULL,
 disposition text NOT NULL DEFAULT 'open',
 revision integer NOT NULL DEFAULT 0,
 evidence_systems text[] NOT NULL DEFAULT ARRAY[]::text[],
 document jsonb NOT NULL,
 UNIQUE(run_id,subject_key)
);
CREATE INDEX validation_finding_run_query ON validation.comparison_finding(run_id,priority DESC,finding_id DESC);
CREATE INDEX validation_finding_asset ON validation.comparison_finding(asset_id,run_id,finding_id);

CREATE TABLE validation.finding_disposition (
 disposition_id uuid PRIMARY KEY,
 finding_id uuid NOT NULL REFERENCES validation.comparison_finding ON DELETE CASCADE,
 actor_id uuid NOT NULL REFERENCES iam.app_user,
 request_key text NOT NULL,
 request_hash text NOT NULL,
 revision integer NOT NULL,
 document jsonb NOT NULL,
 UNIQUE(finding_id,revision),
 UNIQUE(finding_id,actor_id,request_key)
);

CREATE TABLE validation.acceptance_record (
 acceptance_id uuid PRIMARY KEY,
 run_id uuid NOT NULL REFERENCES validation.comparison_run ON DELETE CASCADE,
 actor_id uuid NOT NULL REFERENCES iam.app_user,
 request_key text NOT NULL,
 request_hash text NOT NULL,
 document jsonb NOT NULL,
 UNIQUE(run_id,actor_id,request_key)
);
CREATE INDEX validation_acceptance_run ON validation.acceptance_record(run_id,acceptance_id DESC);

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
 IF EXISTS (SELECT 1 FROM validation.comparison_run) THEN
   RAISE EXCEPTION 'Lifecycle comparison history must be retained';
 END IF;
END
$$;
-- +goose StatementEnd
DROP SCHEMA validation CASCADE;
ALTER TABLE kickoff.job DROP CONSTRAINT job_kind_check, DROP CONSTRAINT job_scope_check;
ALTER TABLE kickoff.job ADD CONSTRAINT job_kind_check
 CHECK (kind IN ('import','projection','knowledge_ingest','knowledge_pack','fabric','provision_boot'));
ALTER TABLE kickoff.job ADD CONSTRAINT job_scope_check
 CHECK ((kind IN ('import','projection','fabric','provision_boot') AND tenant_id IS NOT NULL AND project_id IS NOT NULL)
 OR (kind IN ('knowledge_ingest','knowledge_pack') AND tenant_id IS NULL AND project_id IS NULL));
DELETE FROM iam.role_permission WHERE permission_code IN ('validation.read','validation.run','validation.disposition','validation.signoff');
DELETE FROM iam.permission WHERE code IN ('validation.run','validation.disposition','validation.signoff');
UPDATE iam.permission SET scope='reserved' WHERE code='validation.read';
