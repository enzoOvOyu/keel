-- +goose Up
CREATE SCHEMA provision;
CREATE TABLE provision.install_manifest (
 manifest_id uuid PRIMARY KEY,
 tenant_id uuid NOT NULL,
 project_id uuid NOT NULL,
 deployment_id uuid,
 release_id uuid NOT NULL UNIQUE REFERENCES kickoff.scenario_release(release_id),
 cmdb_revision_id uuid NOT NULL REFERENCES cmdb.revision(revision_id),
 target_count integer NOT NULL CHECK(target_count>0),
 frozen_by uuid NOT NULL REFERENCES iam.app_user,
 frozen_at timestamptz NOT NULL DEFAULT now(),
 confirmed_by uuid REFERENCES iam.app_user,
 confirmed_at timestamptz,
 CHECK ((confirmed_at IS NULL)=(confirmed_by IS NULL)),
 FOREIGN KEY(tenant_id,project_id) REFERENCES project.project(tenant_id,project_id),
 FOREIGN KEY(project_id,deployment_id) REFERENCES project.deployment(project_id,deployment_id)
);
CREATE INDEX provision_manifest_scope ON provision.install_manifest(tenant_id,project_id,deployment_id,frozen_at DESC);
CREATE TABLE provision.manifest_request (
 manifest_id uuid NOT NULL REFERENCES provision.install_manifest(manifest_id),
 tenant_id uuid NOT NULL,
 project_id uuid NOT NULL,
 deployment_id uuid,
 actor_id uuid NOT NULL REFERENCES iam.app_user,
 request_key text NOT NULL,
 UNIQUE NULLS NOT DISTINCT(tenant_id,project_id,deployment_id,actor_id,request_key)
);

UPDATE iam.permission SET scope='project' WHERE code IN('provision.read','provision.plan.write','provision.approve');
INSERT INTO iam.role_permission(role_id,permission_code)
SELECT r.role_id,p.code FROM iam.role r CROSS JOIN iam.permission p
WHERE r.protected AND r.scope='project' AND (
 (r.name IN('DL','DE','NE','SE','OPS','Observer') AND p.code='provision.read') OR
 (r.name IN('DL','DE','SE') AND p.code='provision.plan.write') OR
 (r.name='DL' AND p.code='provision.approve')
) ON CONFLICT DO NOTHING;

-- +goose StatementBegin
DO $migration$
DECLARE purge text := pg_get_functiondef('project.purge_project(uuid)'::regprocedure);
BEGIN
 EXECUTE replace(purge, '''kickoff.scenario_network_check'',''kickoff.scenario_network_version''',
  '''provision.install_manifest'',''provision.manifest_request'',''kickoff.scenario_network_check'',''kickoff.scenario_network_version''');
END
$migration$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $migration$
DECLARE purge text := pg_get_functiondef('project.purge_project(uuid)'::regprocedure);
BEGIN
 IF EXISTS (SELECT 1 FROM provision.install_manifest) THEN
  RAISE EXCEPTION 'Provision manifest history must be retained';
 END IF;
 EXECUTE replace(purge, '''provision.install_manifest'',''provision.manifest_request'',', '');
END
$migration$;
-- +goose StatementEnd
DELETE FROM iam.role_permission WHERE permission_code IN('provision.read','provision.plan.write','provision.approve');
UPDATE iam.permission SET scope='reserved' WHERE code IN('provision.read','provision.plan.write','provision.approve');
DROP TABLE provision.manifest_request,provision.install_manifest;
DROP SCHEMA provision;
