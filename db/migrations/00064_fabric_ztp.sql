-- +goose Up
CREATE TABLE fabric.ztp_profile_revision (
 profile_id uuid NOT NULL,revision bigint NOT NULL CHECK(revision>0),tenant_id uuid NOT NULL,project_id uuid NOT NULL,
 name text NOT NULL,file_ref text NOT NULL,file_path text NOT NULL,file_revision integer NOT NULL CHECK(file_revision>0),sha256 text NOT NULL CHECK(sha256~'^[a-f0-9]{64}$'),change_note text NOT NULL,created_by uuid NOT NULL REFERENCES iam.app_user,created_at timestamptz NOT NULL DEFAULT now(),PRIMARY KEY(profile_id,revision),
 FOREIGN KEY(tenant_id,project_id) REFERENCES project.project(tenant_id,project_id)
);
CREATE INDEX ztp_profile_scope ON fabric.ztp_profile_revision(project_id,profile_id,revision DESC);
CREATE TRIGGER ztp_profile_immutable BEFORE UPDATE OR DELETE ON fabric.ztp_profile_revision FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
CREATE TABLE fabric.ztp_batch(
 batch_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,project_id uuid NOT NULL,deployment_id uuid,workspace_id uuid NOT NULL,workspace_revision bigint NOT NULL,
 profile_id uuid NOT NULL,profile_revision bigint NOT NULL,bootstrap_base_url text NOT NULL,actor_id uuid NOT NULL REFERENCES iam.app_user,request_key text NOT NULL,request_hash text NOT NULL,
 dhcp_published boolean NOT NULL DEFAULT false,created_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(workspace_id,workspace_revision) REFERENCES fabric.input_snapshot,FOREIGN KEY(profile_id,profile_revision) REFERENCES fabric.ztp_profile_revision,UNIQUE(project_id,actor_id,request_key)
);
CREATE INDEX ztp_batch_scope ON fabric.ztp_batch(project_id,deployment_id,created_at DESC,batch_id DESC);
CREATE TABLE fabric.ztp_target(
 batch_id uuid NOT NULL REFERENCES fabric.ztp_batch,asset_id uuid NOT NULL REFERENCES cmdb.ci,management_mac macaddr NOT NULL,expected_serial text,
 token_nonce uuid NOT NULL,token_hash bytea NOT NULL UNIQUE,expires_at timestamptz NOT NULL,downloads integer NOT NULL DEFAULT 0 CHECK(downloads>=0),
 status text NOT NULL DEFAULT 'waiting_dhcp' CHECK(status IN('waiting_dhcp','waiting_download','downloaded','script_succeeded','failed','identity_conflict','reconciled')),message text,download_identity jsonb,callback_payload jsonb,next_reconcile_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(batch_id,asset_id),UNIQUE(batch_id,management_mac)
);
CREATE INDEX ztp_pending_reconcile ON fabric.ztp_target(next_reconcile_at,batch_id,asset_id) WHERE status='script_succeeded';
CREATE TABLE fabric.ztp_event(event_id uuid PRIMARY KEY,batch_id uuid NOT NULL,asset_id uuid NOT NULL,kind text NOT NULL,message text NOT NULL,occurred_at timestamptz NOT NULL DEFAULT now(),FOREIGN KEY(batch_id,asset_id) REFERENCES fabric.ztp_target);
CREATE INDEX ztp_event_scope ON fabric.ztp_event(batch_id,occurred_at,event_id);
CREATE TRIGGER ztp_event_immutable BEFORE UPDATE OR DELETE ON fabric.ztp_event FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
ALTER TABLE fabric.device_progress_record ALTER COLUMN task_id DROP NOT NULL;
ALTER TABLE fabric.device_progress_record ALTER COLUMN execution_id DROP NOT NULL;
ALTER TABLE fabric.device_progress_record ADD COLUMN ztp_batch_id uuid REFERENCES fabric.ztp_batch;
ALTER TABLE fabric.device_progress_record ADD CHECK((task_id IS NOT NULL AND execution_id IS NOT NULL) OR ztp_batch_id IS NOT NULL);
CREATE UNIQUE INDEX ztp_progress_once ON fabric.device_progress_record(ztp_batch_id,asset_id,state) WHERE ztp_batch_id IS NOT NULL;
-- +goose Down
DROP INDEX fabric.ztp_progress_once;
ALTER TABLE fabric.device_progress_record DROP COLUMN ztp_batch_id CASCADE;
ALTER TABLE fabric.device_progress_record ALTER COLUMN task_id SET NOT NULL;
ALTER TABLE fabric.device_progress_record ALTER COLUMN execution_id SET NOT NULL;
DROP TABLE fabric.ztp_event,fabric.ztp_target,fabric.ztp_batch,fabric.ztp_profile_revision;
