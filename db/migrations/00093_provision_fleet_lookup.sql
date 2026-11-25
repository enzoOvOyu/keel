-- +goose Up
CREATE INDEX provision_install_target_asset_history ON provision.install_target(asset_id,updated_at DESC,target_id);
CREATE INDEX provision_hardware_target_asset_history ON provision.hardware_target(asset_id,updated_at DESC,operation_id);

-- +goose Down
DROP INDEX provision.provision_hardware_target_asset_history;
DROP INDEX provision.provision_install_target_asset_history;
