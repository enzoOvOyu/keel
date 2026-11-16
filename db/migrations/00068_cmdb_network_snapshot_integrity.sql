-- +goose Up
-- A CHECK with a nullable wrong reference can evaluate to NULL. Require the
-- selected typed reference explicitly; period ownership is tenant-bound.
ALTER TABLE cmdb.revision_network_member ADD CONSTRAINT revision_network_typed_reference CHECK(
 (section='network_software'AND software_ref IS NOT NULL)OR
 (section='network_interface_states'AND interface_state_ref IS NOT NULL)OR
 (section='network_adjacencies'AND adjacency_ref IS NOT NULL)OR
 (section='network_baselines'AND baseline_ref IS NOT NULL)OR
 (section='network_port_configurations'AND port_config_ref IS NOT NULL)OR
 (section='network_routing'AND routing_ref IS NOT NULL)OR
 (section='network_roce'AND roce_ref IS NOT NULL));
-- +goose StatementBegin
DO $$ DECLARE spec text[]; BEGIN
 FOREACH spec SLICE 1 IN ARRAY ARRAY[
 ['network_software_period','software_ref'],['network_interface_state_period','interface_state_ref'],['network_adjacency_period','adjacency_ref'],['network_baseline_period','baseline_ref'],['network_port_configuration_period','port_config_ref'],['network_routing_configuration_period','routing_ref'],['network_roce_configuration_period','roce_ref']]
 LOOP
  EXECUTE format('ALTER TABLE cmdb.%I ADD CONSTRAINT %I UNIQUE(tenant_id,period_id)',spec[1],spec[1]||'_snapshot_tenant');
  EXECUTE format('ALTER TABLE cmdb.revision_network_member ADD CONSTRAINT %I FOREIGN KEY(tenant_id,%I)REFERENCES cmdb.%I(tenant_id,period_id)',spec[2]||'_tenant',spec[2],spec[1]);
 END LOOP;
END $$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $$ DECLARE spec text[]; BEGIN
 FOREACH spec SLICE 1 IN ARRAY ARRAY[
 ['network_software_period','software_ref'],['network_interface_state_period','interface_state_ref'],['network_adjacency_period','adjacency_ref'],['network_baseline_period','baseline_ref'],['network_port_configuration_period','port_config_ref'],['network_routing_configuration_period','routing_ref'],['network_roce_configuration_period','roce_ref']]
 LOOP
  EXECUTE format('ALTER TABLE cmdb.revision_network_member DROP CONSTRAINT %I',spec[2]||'_tenant');
  EXECUTE format('ALTER TABLE cmdb.%I DROP CONSTRAINT %I',spec[1],spec[1]||'_snapshot_tenant');
 END LOOP;
END $$;
-- +goose StatementEnd
ALTER TABLE cmdb.revision_network_member DROP CONSTRAINT revision_network_typed_reference;
