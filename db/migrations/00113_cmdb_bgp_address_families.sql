-- +goose Up
ALTER TABLE cmdb.network_routing_configuration_period
    ADD COLUMN ipv4_unicast_enabled boolean,
    ADD COLUMN ipv6_unicast_enabled boolean,
    ADD COLUMN advertised_ipv4_prefixes cidr[],
    ADD COLUMN advertised_ipv6_prefixes cidr[];

-- +goose Down
ALTER TABLE cmdb.network_routing_configuration_period
    DROP COLUMN ipv4_unicast_enabled,
    DROP COLUMN ipv6_unicast_enabled,
    DROP COLUMN advertised_ipv4_prefixes,
    DROP COLUMN advertised_ipv6_prefixes;
