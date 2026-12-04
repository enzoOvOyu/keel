-- +goose Up
ALTER TABLE cmdb.network_address_configuration_period ADD COLUMN ipv4_forwarding boolean;
ALTER TABLE cmdb.network_routing_configuration_period ADD COLUMN ebgp_multipath_relax boolean;

-- +goose Down
ALTER TABLE cmdb.network_routing_configuration_period DROP COLUMN ebgp_multipath_relax;
ALTER TABLE cmdb.network_address_configuration_period DROP COLUMN ipv4_forwarding;
