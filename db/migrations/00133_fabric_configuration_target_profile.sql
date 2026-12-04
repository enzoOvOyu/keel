-- +goose Up
ALTER TABLE fabric.configuration_target
 ADD COLUMN profile_id uuid,
 ADD COLUMN profile_revision bigint,
 ADD CONSTRAINT fabric_configuration_target_profile
 FOREIGN KEY (profile_id, profile_revision) REFERENCES fabric.config_profile_revision MATCH FULL;

-- +goose Down
ALTER TABLE fabric.configuration_target
 DROP CONSTRAINT fabric_configuration_target_profile,
 DROP COLUMN profile_revision,
 DROP COLUMN profile_id;
