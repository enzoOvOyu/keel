-- +goose Up
CREATE TABLE provision.install_batch (
 batch_id uuid PRIMARY KEY,
 manifest_id uuid NOT NULL REFERENCES provision.install_manifest,
 request_key text NOT NULL,
 request_hash text NOT NULL,
 created_by uuid NOT NULL REFERENCES iam.app_user,
 created_at timestamptz NOT NULL DEFAULT now(),
 target_count integer NOT NULL CHECK(target_count BETWEEN 1 AND 200),
 UNIQUE(manifest_id,created_by,request_key)
);
CREATE TABLE provision.install_target (
 target_id uuid PRIMARY KEY,
 batch_id uuid NOT NULL REFERENCES provision.install_batch,
 asset_id uuid NOT NULL REFERENCES cmdb.asset(ci_id),
 display_name text NOT NULL,
 expected_serial text,
 config jsonb NOT NULL,
 state text NOT NULL DEFAULT 'prepared' CHECK(state IN ('prepared','armed','installing','installed','failed','cancelled')),
 attempt integer NOT NULL DEFAULT 0,
 updated_at timestamptz NOT NULL DEFAULT now(),
 boot_mac text, boot_id uuid UNIQUE, expires_at timestamptz,
 arm_key text, arm_hash text,
 report_address inet, installed_serial text, installed_at timestamptz, message text,
 UNIQUE(batch_id,asset_id)
);
CREATE UNIQUE INDEX provision_one_live_install ON provision.install_target(asset_id) WHERE state IN ('prepared','armed','installing');
CREATE UNIQUE INDEX provision_one_live_boot_mac ON provision.install_target(boot_mac) WHERE state IN ('armed','installing');
CREATE TABLE provision.install_event (
 target_id uuid NOT NULL REFERENCES provision.install_target,
 attempt integer NOT NULL,
 event_id uuid NOT NULL,
 payload jsonb NOT NULL,
 received_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(target_id,attempt,event_id)
);
CREATE TABLE provision.baseline_run (
 baseline_id uuid PRIMARY KEY,
 target_id uuid NOT NULL REFERENCES provision.install_target,
 created_by uuid NOT NULL REFERENCES iam.app_user,
 created_at timestamptz NOT NULL DEFAULT now(),
 request_hash text NOT NULL,
 dispatch jsonb NOT NULL,
 result jsonb NOT NULL,
 discovery jsonb,
 collected_at timestamptz
);
CREATE INDEX provision_baseline_target ON provision.baseline_run(target_id,created_at DESC);
CREATE TABLE provision.delivery (
 delivery_id uuid PRIMARY KEY,
 batch_id uuid NOT NULL REFERENCES provision.install_batch,
 cmdb_revision_id uuid REFERENCES cmdb.revision(revision_id),
 asset_ids uuid[] NOT NULL CHECK(cardinality(asset_ids)>0),
 target_ids uuid[] NOT NULL CHECK(cardinality(target_ids)>0),
 valid_at timestamptz NOT NULL,
 delivered_at timestamptz,
 evidence jsonb NOT NULL,
 CHECK ((cmdb_revision_id IS NULL)=(delivered_at IS NULL)),
 published_by uuid NOT NULL REFERENCES iam.app_user,
 request_hash text NOT NULL
);
CREATE TABLE provision.delivery_member (
 target_id uuid PRIMARY KEY REFERENCES provision.install_target,
 delivery_id uuid NOT NULL REFERENCES provision.delivery
);
UPDATE iam.permission SET scope='project' WHERE code='provision.execute';
INSERT INTO iam.role_permission(role_id,permission_code)
SELECT role_id,'provision.execute' FROM iam.role WHERE protected AND scope='project' AND name IN ('DL','DE','SE')
ON CONFLICT DO NOTHING;

-- +goose StatementBegin
DO $migration$
DECLARE purge text := pg_get_functiondef('project.purge_project(uuid)'::regprocedure);
BEGIN
 EXECUTE replace(purge, '''provision.install_manifest'',''provision.manifest_request''',
  '''provision.install_manifest'',''provision.manifest_request'',''provision.install_batch'',''provision.install_target'',''provision.install_event'',''provision.baseline_run'',''provision.delivery'',''provision.delivery_member''');
END
$migration$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $migration$
DECLARE purge text := pg_get_functiondef('project.purge_project(uuid)'::regprocedure);
BEGIN
 IF EXISTS (SELECT 1 FROM provision.install_batch) THEN RAISE EXCEPTION 'Provision install history must be retained'; END IF;
 EXECUTE replace(purge, ',''provision.install_batch'',''provision.install_target'',''provision.install_event'',''provision.baseline_run'',''provision.delivery'',''provision.delivery_member''', '');
END
$migration$;
-- +goose StatementEnd
DELETE FROM iam.role_permission WHERE permission_code='provision.execute';
UPDATE iam.permission SET scope='reserved' WHERE code='provision.execute';
DROP TABLE provision.delivery_member,provision.delivery,provision.baseline_run,provision.install_event,provision.install_target,provision.install_batch;
