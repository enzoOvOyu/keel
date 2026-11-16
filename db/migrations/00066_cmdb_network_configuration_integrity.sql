-- +goose Up
ALTER TABLE cmdb.network_roce_configuration_period ADD COLUMN pfc_rx_enabled boolean,ADD COLUMN pfc_tx_enabled boolean;
ALTER TABLE cmdb.network_baseline_period ADD FOREIGN KEY(tenant_id,asset_id)REFERENCES cmdb.asset(tenant_id,ci_id);
ALTER TABLE cmdb.network_port_configuration_period ADD FOREIGN KEY(tenant_id,asset_id)REFERENCES cmdb.asset(tenant_id,ci_id),ADD FOREIGN KEY(tenant_id,port_id)REFERENCES cmdb.termination_point(tenant_id,ci_id);
ALTER TABLE cmdb.network_routing_configuration_period ADD FOREIGN KEY(tenant_id,asset_id)REFERENCES cmdb.asset(tenant_id,ci_id);
ALTER TABLE cmdb.network_roce_configuration_period ADD FOREIGN KEY(tenant_id,asset_id)REFERENCES cmdb.asset(tenant_id,ci_id);
-- +goose Down
ALTER TABLE cmdb.network_roce_configuration_period DROP COLUMN pfc_rx_enabled,DROP COLUMN pfc_tx_enabled;
ALTER TABLE cmdb.network_baseline_period DROP CONSTRAINT network_baseline_period_tenant_id_asset_id_fkey;
ALTER TABLE cmdb.network_port_configuration_period DROP CONSTRAINT network_port_configuration_period_tenant_id_asset_id_fkey,DROP CONSTRAINT network_port_configuration_period_tenant_id_port_id_fkey;
ALTER TABLE cmdb.network_routing_configuration_period DROP CONSTRAINT network_routing_configuration_period_tenant_id_asset_id_fkey;
ALTER TABLE cmdb.network_roce_configuration_period DROP CONSTRAINT network_roce_configuration_period_tenant_id_asset_id_fkey;
