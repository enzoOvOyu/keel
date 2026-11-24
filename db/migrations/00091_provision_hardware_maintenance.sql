-- +goose Up
CREATE TABLE provision.oob_binding (
 binding_id uuid PRIMARY KEY,
 tenant_id uuid NOT NULL REFERENCES iam.tenant,
 project_id uuid NOT NULL REFERENCES project.project,
 deployment_id uuid REFERENCES project.deployment,
 asset_id uuid NOT NULL REFERENCES cmdb.asset(ci_id),
 endpoint text NOT NULL,
 system_uuid uuid NOT NULL,
 serial text NOT NULL,
 simulation boolean NOT NULL,
 discovered jsonb,
 observed_at timestamptz,
 identity_observed_at timestamptz,
 identity_recorded_at timestamptz,
 access_state text NOT NULL DEFAULT 'not_checked',
 created_by uuid NOT NULL REFERENCES iam.app_user,
 created_at timestamptz NOT NULL DEFAULT now(),
 ended_at timestamptz,
 ended_by uuid REFERENCES iam.app_user,
 CHECK ((ended_at IS NULL)=(ended_by IS NULL))
);
CREATE UNIQUE INDEX provision_oob_active_asset ON provision.oob_binding
 (project_id,asset_id) WHERE ended_at IS NULL;
CREATE UNIQUE INDEX provision_oob_active_identity ON provision.oob_binding
 (endpoint,system_uuid) WHERE ended_at IS NULL;
CREATE TABLE provision.oob_credential (
 credential_id uuid PRIMARY KEY,
 binding_id uuid NOT NULL REFERENCES provision.oob_binding,
 secret_ref uuid NOT NULL REFERENCES platform.secret_record,
 username text NOT NULL,
 version bigint NOT NULL CHECK(version>0),
 status text NOT NULL CHECK(status IN('candidate','active','retired','invalid')),
 created_by uuid NOT NULL REFERENCES iam.app_user,
 created_at timestamptz NOT NULL DEFAULT now(),
 verified_at timestamptz,
 UNIQUE(binding_id,version)
);
CREATE UNIQUE INDEX provision_oob_active_credential ON provision.oob_credential(binding_id) WHERE status='active';
CREATE TABLE provision.firmware_package (
 package_id uuid PRIMARY KEY,
 tenant_id uuid NOT NULL REFERENCES iam.tenant,
 project_id uuid NOT NULL REFERENCES project.project,
 deployment_id uuid REFERENCES project.deployment,
 object_key text NOT NULL UNIQUE,
 request_hash text NOT NULL,
 metadata jsonb NOT NULL,
 state text NOT NULL DEFAULT 'awaiting_approval' CHECK(state IN('awaiting_approval','approved','retired')),
 created_by uuid NOT NULL REFERENCES iam.app_user,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX provision_firmware_package_scope ON provision.firmware_package(project_id,deployment_id,package_id);
CREATE TABLE provision.hardware_operation (
 operation_id uuid PRIMARY KEY,
 tenant_id uuid NOT NULL REFERENCES iam.tenant,
 project_id uuid NOT NULL REFERENCES project.project,
 deployment_id uuid REFERENCES project.deployment,
 request_id text NOT NULL,
 request_hash text NOT NULL,
 kind text NOT NULL CHECK(kind IN('power','boot','bios','firmware','credential_rotate')),
 state text NOT NULL CHECK(state IN('blocked','awaiting_approval','approved','queued','running','waiting_device','reboot_required','verifying','succeeded','partial','failed','cancelled','unknown')),
 parameters jsonb NOT NULL,
 package_id uuid REFERENCES provision.firmware_package,
 candidate_credential_id uuid REFERENCES provision.oob_credential,
 created_by uuid NOT NULL REFERENCES iam.app_user,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 approved_at timestamptz,
 approved_by uuid REFERENCES iam.app_user,
 CHECK((approved_at IS NULL)=(approved_by IS NULL))
);
CREATE INDEX provision_hardware_operation_scope ON provision.hardware_operation(project_id,deployment_id,operation_id);
CREATE TABLE provision.hardware_target (
 operation_id uuid NOT NULL REFERENCES provision.hardware_operation,
 asset_id uuid NOT NULL REFERENCES cmdb.asset(ci_id),
 binding_id uuid REFERENCES provision.oob_binding,
 credential_id uuid REFERENCES provision.oob_credential,
 wave integer NOT NULL CHECK(wave>=0),
 state text NOT NULL CHECK(state IN('blocked','queued','running','waiting_device','reboot_required','verifying','succeeded','failed','cancelled','unknown')),
 stage text NOT NULL DEFAULT '',
 task_uri text NOT NULL DEFAULT '',
 task_state text NOT NULL DEFAULT '',
 message text NOT NULL DEFAULT '',
 preflight jsonb NOT NULL,
 verified jsonb,
 observations jsonb,
 dispatched_at timestamptz,
 updated_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(operation_id,asset_id)
);
CREATE TABLE provision.hardware_lock (
 lock_key text PRIMARY KEY,
 operation_id uuid NOT NULL,
 asset_id uuid NOT NULL,
 refreshed_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(operation_id,asset_id) REFERENCES provision.hardware_target
);
INSERT INTO iam.permission(code,scope) VALUES
 ('provision.oob.read','project'),('provision.oob.manage','project'),('provision.hardware.plan','project'),
 ('provision.hardware.approve','project'),('provision.hardware.execute','project');
INSERT INTO iam.role_permission(role_id,permission_code)
SELECT r.role_id,p.code FROM iam.role r CROSS JOIN iam.permission p WHERE r.protected AND r.scope='project' AND (
 (r.name IN('DL','DE','NE','SE','OPS','Observer') AND p.code='provision.oob.read') OR
 (r.name IN('DL','SE') AND p.code IN('provision.oob.manage','provision.hardware.plan','provision.hardware.execute')) OR
 (r.name='DL' AND p.code='provision.hardware.approve')
) ON CONFLICT DO NOTHING;
-- +goose StatementBegin
DO $migration$
DECLARE purge text := pg_get_functiondef('project.purge_project(uuid)'::regprocedure);
BEGIN
 purge := replace(purge, '''fabric.background_task'',''fabric.config_profile_revision''',
  '''provision.oob_binding'',''provision.firmware_package'',''provision.hardware_operation'',''fabric.background_task'',''fabric.config_profile_revision''');
 purge := replace(purge, '''fabric.task_batch'',''fabric.task_target'',''fabric.ztp_environment''',
  '''provision.oob_credential'',''provision.hardware_target'',''provision.hardware_lock'',''fabric.task_batch'',''fabric.task_target'',''fabric.ztp_environment''');
 purge := replace(purge, 'SELECT object_key FROM kickoff.source_document WHERE project_id=p_project',
  'SELECT object_key FROM provision.firmware_package WHERE project_id=p_project UNION ALL SELECT object_key FROM kickoff.source_document WHERE project_id=p_project');
 EXECUTE purge;
END
$migration$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $migration$
DECLARE purge text := pg_get_functiondef('project.purge_project(uuid)'::regprocedure);
BEGIN
 IF EXISTS(SELECT 1 FROM provision.oob_binding) OR EXISTS(SELECT 1 FROM provision.firmware_package)
   OR EXISTS(SELECT 1 FROM provision.hardware_operation) THEN RAISE EXCEPTION 'Provision maintenance history must be retained'; END IF;
 purge := replace(purge, '''provision.oob_binding'',''provision.firmware_package'',''provision.hardware_operation'',', '');
 purge := replace(purge, '''provision.oob_credential'',''provision.hardware_target'',''provision.hardware_lock'',', '');
 purge := replace(purge, 'SELECT object_key FROM provision.firmware_package WHERE project_id=p_project UNION ALL ', '');
 EXECUTE purge;
END
$migration$;
-- +goose StatementEnd
DELETE FROM iam.role_permission WHERE permission_code IN('provision.oob.read','provision.oob.manage','provision.hardware.plan','provision.hardware.approve','provision.hardware.execute');
DELETE FROM iam.permission WHERE code IN('provision.oob.read','provision.oob.manage','provision.hardware.plan','provision.hardware.approve','provision.hardware.execute');
DROP TABLE provision.hardware_lock,provision.hardware_target,provision.hardware_operation,provision.firmware_package,provision.oob_credential,provision.oob_binding;
