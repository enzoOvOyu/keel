-- +goose Up
-- These tables can retain shared facts after a project is removed. Provide
-- exact lookups for the FK checks run once per deleted CI.
CREATE INDEX purge_external_ref_scope_ci ON cmdb.external_ref (tenant_id, scope_ci_id);
CREATE INDEX purge_network_routing_asset_id ON cmdb.network_routing_configuration_period (asset_id);

-- +goose Down
DROP INDEX cmdb.purge_network_routing_asset_id;
DROP INDEX cmdb.purge_external_ref_scope_ci;
