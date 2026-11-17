-- +goose Up
ALTER TABLE fabric.ztp_profile_revision ADD COLUMN source_kind text NOT NULL DEFAULT 'flows' CHECK(source_kind IN('flows','builtin'));
ALTER TABLE fabric.ztp_batch ADD COLUMN environment jsonb CHECK(environment IS NULL OR jsonb_typeof(environment)='object');
ALTER TABLE fabric.ztp_batch ADD COLUMN boot_mode text NOT NULL DEFAULT 'cumulus' CHECK(boot_mode IN('cumulus','onie'));
ALTER TABLE fabric.ztp_target ADD COLUMN management_address inet;
ALTER TABLE fabric.ztp_target ADD COLUMN actual_management_address inet;
-- +goose Down
ALTER TABLE fabric.ztp_target DROP COLUMN actual_management_address,DROP COLUMN management_address;
ALTER TABLE fabric.ztp_batch DROP COLUMN boot_mode,DROP COLUMN environment;
ALTER TABLE fabric.ztp_profile_revision DROP COLUMN source_kind;
