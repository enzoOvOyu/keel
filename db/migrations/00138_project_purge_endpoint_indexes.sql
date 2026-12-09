-- +goose NO TRANSACTION
-- +goose Up
-- Project purge checks these references once per removed CI or endpoint.
CREATE INDEX CONCURRENTLY IF NOT EXISTS purge_port_config_asset ON cmdb.network_port_configuration_period(asset_id);
CREATE INDEX CONCURRENTLY IF NOT EXISTS purge_port_config_port ON cmdb.network_port_configuration_period(port_id);
CREATE INDEX CONCURRENTLY IF NOT EXISTS purge_roce_config_asset ON cmdb.network_roce_configuration_period(asset_id);
CREATE INDEX CONCURRENTLY IF NOT EXISTS purge_component_period_slot ON cmdb.hardware_component_period(tenant_id, slot_id) WHERE slot_id IS NOT NULL;
CREATE INDEX CONCURRENTLY IF NOT EXISTS purge_identity_candidate_parent ON cmdb.identity_candidate(tenant_id, parent_ci_id) WHERE parent_ci_id IS NOT NULL;
CREATE INDEX CONCURRENTLY IF NOT EXISTS purge_identity_decision_target ON cmdb.identity_decision(tenant_id, target_ci_id) WHERE target_ci_id IS NOT NULL;
CREATE INDEX CONCURRENTLY IF NOT EXISTS purge_ip_assignment_interface ON cmdb.ip_assignment(tenant_id, interface_id);
CREATE INDEX CONCURRENTLY IF NOT EXISTS purge_ip_attachment_interface ON cmdb.ip_attachment_interface(interface_id);

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS cmdb.purge_ip_attachment_interface;
DROP INDEX CONCURRENTLY IF EXISTS cmdb.purge_ip_assignment_interface;
DROP INDEX CONCURRENTLY IF EXISTS cmdb.purge_identity_decision_target;
DROP INDEX CONCURRENTLY IF EXISTS cmdb.purge_identity_candidate_parent;
DROP INDEX CONCURRENTLY IF EXISTS cmdb.purge_component_period_slot;
DROP INDEX CONCURRENTLY IF EXISTS cmdb.purge_roce_config_asset;
DROP INDEX CONCURRENTLY IF EXISTS cmdb.purge_port_config_port;
DROP INDEX CONCURRENTLY IF EXISTS cmdb.purge_port_config_asset;
