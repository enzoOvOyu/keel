-- +goose Up
ALTER TABLE fabric.configuration_changeset ADD COLUMN command_revision bigint NOT NULL DEFAULT 0,ADD COLUMN command_digest text NOT NULL DEFAULT '',ADD COLUMN submitted_command_revision bigint,ADD COLUMN submitted_asset_ids uuid[],ADD COLUMN execution_task_key text NOT NULL DEFAULT 'fabric.switch_configure.v1',ADD COLUMN readback_round integer NOT NULL DEFAULT 0,ADD COLUMN readback_binding_revision bigint NOT NULL DEFAULT 0;
CREATE TABLE fabric.configuration_command_revision(changeset_id uuid NOT NULL REFERENCES fabric.configuration_changeset,revision bigint NOT NULL,digest text NOT NULL,authored_by uuid NOT NULL REFERENCES iam.app_user,created_at timestamptz NOT NULL DEFAULT now(),PRIMARY KEY(changeset_id,revision));
CREATE TABLE fabric.configuration_command_target(changeset_id uuid NOT NULL,revision bigint NOT NULL,asset_id uuid NOT NULL,script text NOT NULL,commands jsonb NOT NULL,PRIMARY KEY(changeset_id,revision,asset_id),FOREIGN KEY(changeset_id,revision)REFERENCES fabric.configuration_command_revision,FOREIGN KEY(changeset_id,asset_id)REFERENCES fabric.configuration_target);
CREATE TRIGGER command_revision_immutable BEFORE UPDATE OR DELETE ON fabric.configuration_command_revision FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
CREATE TRIGGER command_target_immutable BEFORE UPDATE OR DELETE ON fabric.configuration_command_target FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
ALTER TABLE fabric.configuration_dry_run DROP CONSTRAINT configuration_dry_run_pkey,ADD COLUMN round integer NOT NULL DEFAULT 0;
ALTER TABLE fabric.configuration_dry_run ADD PRIMARY KEY(changeset_id,round,batch_index);
ALTER TABLE fabric.background_task DROP CONSTRAINT background_task_kind_check;
ALTER TABLE fabric.background_task ADD CONSTRAINT background_task_kind_check CHECK(kind IN('plan_generation','device_review','configuration_preview','configuration_commands'));
-- +goose Down
ALTER TABLE fabric.background_task DROP CONSTRAINT background_task_kind_check;
ALTER TABLE fabric.background_task ADD CONSTRAINT background_task_kind_check CHECK(kind IN('plan_generation','device_review','configuration_preview')) NOT VALID;
ALTER TABLE fabric.configuration_dry_run DROP CONSTRAINT configuration_dry_run_pkey;
DELETE FROM fabric.configuration_dry_run WHERE round<>0;
ALTER TABLE fabric.configuration_dry_run DROP COLUMN round,ADD PRIMARY KEY(changeset_id,batch_index);
DROP TABLE fabric.configuration_command_target,fabric.configuration_command_revision;
ALTER TABLE fabric.configuration_changeset DROP COLUMN command_revision,DROP COLUMN command_digest,DROP COLUMN submitted_command_revision,DROP COLUMN submitted_asset_ids,DROP COLUMN execution_task_key,DROP COLUMN readback_round,DROP COLUMN readback_binding_revision;
