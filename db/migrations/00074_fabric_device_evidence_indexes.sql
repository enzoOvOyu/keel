-- +goose Up
CREATE INDEX fabric_device_preparation_latest ON fabric.device_preparation(workspace_id,asset_id,workspace_revision DESC);
CREATE INDEX fabric_task_target_observed_asset ON fabric.task_target(asset_id,observed_at DESC) WHERE status='collected' AND engineering_result IS NOT NULL;
CREATE INDEX fabric_configuration_observed_asset ON fabric.configuration_target(asset_id) WHERE status='applied' AND raw_result IS NOT NULL;
-- +goose Down
DROP INDEX fabric.fabric_configuration_observed_asset;
DROP INDEX fabric.fabric_task_target_observed_asset;
DROP INDEX fabric.fabric_device_preparation_latest;
