-- +goose Up
-- Exact LLDP chassis lookups must not rescan all registered interfaces/aliases.
CREATE INDEX network_observed_mac_lookup ON cmdb.network_interface_period(tenant_id,lower(mac_address::text)) WHERE fact_state='observed' AND recorded_to IS NULL AND valid_to IS NULL;
CREATE INDEX network_discovery_alias_lookup ON cmdb.external_ref(tenant_id,normalized_value,identifier_type,ci_id) WHERE recorded_to IS NULL;
-- +goose Down
DROP INDEX cmdb.network_discovery_alias_lookup,cmdb.network_observed_mac_lookup;
