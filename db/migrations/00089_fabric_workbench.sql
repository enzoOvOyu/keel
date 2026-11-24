-- +goose Up
ALTER TABLE fabric.ztp_profile_revision ADD COLUMN boot_version jsonb
  CHECK (boot_version IS NULL OR jsonb_typeof(boot_version) = 'object');

-- +goose Down
ALTER TABLE fabric.ztp_profile_revision DROP COLUMN boot_version;
