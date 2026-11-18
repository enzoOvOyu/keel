-- +goose Up
ALTER TABLE fabric.ztp_target ADD COLUMN management_access jsonb;

-- +goose Down
ALTER TABLE fabric.ztp_target DROP COLUMN management_access;
