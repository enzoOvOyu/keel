-- +goose Up
CREATE TABLE cmdb.network_address_configuration_period (
    period_id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    asset_id uuid NOT NULL,
    interface_id uuid NOT NULL,
    interface_name text NOT NULL CHECK (interface_name ~ '^[a-zA-Z0-9_.:-]{1,64}$'),
    purpose text NOT NULL CHECK (purpose IN ('management','loopback','interface')),
    addresses inet[] NOT NULL CHECK (cardinality(addresses) BETWEEN 1 AND 64),
    vrf text,
    gateway inet,
    fact_state text NOT NULL DEFAULT 'observed' CHECK (fact_state = 'observed'),
    valid_from timestamptz NOT NULL,
    valid_to timestamptz,
    recorded_from timestamptz NOT NULL DEFAULT now(),
    recorded_to timestamptz,
    provenance jsonb NOT NULL,
    UNIQUE (tenant_id, asset_id, period_id),
    FOREIGN KEY (tenant_id, asset_id) REFERENCES cmdb.asset(tenant_id, ci_id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, interface_id) REFERENCES cmdb.ci(tenant_id, ci_id) ON DELETE CASCADE,
    EXCLUDE USING gist (tenant_id WITH =, interface_id WITH =,
        tstzrange(valid_from, valid_to, '[)') WITH &&, tstzrange(recorded_from, recorded_to, '[)') WITH &&)
);
CREATE INDEX network_address_configuration_asset ON cmdb.network_address_configuration_period
    (tenant_id, asset_id, interface_name) WHERE recorded_to IS NULL AND valid_to IS NULL;
CREATE TRIGGER address_configuration_history BEFORE UPDATE OR DELETE ON cmdb.network_address_configuration_period
    FOR EACH ROW EXECUTE FUNCTION cmdb.protect_binding_period();

ALTER TABLE cmdb.revision_network_member
    DROP CONSTRAINT revision_network_member_check,
    DROP CONSTRAINT revision_network_member_check1,
    DROP CONSTRAINT revision_network_typed_reference,
    ADD COLUMN address_config_ref uuid,
    ADD CONSTRAINT revision_network_address_ref FOREIGN KEY (tenant_id, object_id, address_config_ref)
        REFERENCES cmdb.network_address_configuration_period(tenant_id, asset_id, period_id),
    ADD CONSTRAINT revision_network_member_check CHECK (
        num_nonnulls(software_ref, interface_state_ref, adjacency_ref, baseline_ref, port_config_ref,
                     routing_ref, roce_ref, address_config_ref) = 1),
    ADD CONSTRAINT revision_network_typed_reference CHECK (
        version_ref = CASE section
          WHEN 'network_software' THEN software_ref
          WHEN 'network_interface_states' THEN interface_state_ref
          WHEN 'network_adjacencies' THEN adjacency_ref
          WHEN 'network_baselines' THEN baseline_ref
          WHEN 'network_port_configurations' THEN port_config_ref
          WHEN 'network_routing' THEN routing_ref
          WHEN 'network_roce' THEN roce_ref
          WHEN 'network_addressing' THEN address_config_ref
        END IS TRUE);

-- Prerequisite reads use the same engineering dispatch queue and have separate receipts.
ALTER TABLE fabric.configuration_dry_run ADD COLUMN engineering_dispatch_id uuid UNIQUE
    REFERENCES fabric.engineering_dispatch ON DELETE SET NULL;

-- +goose Down
ALTER TABLE fabric.configuration_dry_run DROP COLUMN engineering_dispatch_id;
ALTER TABLE cmdb.revision_network_member
    DROP CONSTRAINT revision_network_address_ref,
    DROP CONSTRAINT revision_network_member_check,
    DROP CONSTRAINT revision_network_typed_reference,
    DROP COLUMN address_config_ref,
    ADD CONSTRAINT revision_network_member_check CHECK (
        num_nonnulls(software_ref, interface_state_ref, adjacency_ref, baseline_ref, port_config_ref, routing_ref, roce_ref) = 1),
    ADD CONSTRAINT revision_network_typed_reference CHECK (
        version_ref = CASE section
          WHEN 'network_software' THEN software_ref
          WHEN 'network_interface_states' THEN interface_state_ref
          WHEN 'network_adjacencies' THEN adjacency_ref
          WHEN 'network_baselines' THEN baseline_ref
          WHEN 'network_port_configurations' THEN port_config_ref
          WHEN 'network_routing' THEN routing_ref
          WHEN 'network_roce' THEN roce_ref
        END IS TRUE);
DROP TABLE cmdb.network_address_configuration_period;
