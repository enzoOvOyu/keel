-- +goose Up
CREATE INDEX purge_address_configuration_asset ON cmdb.network_address_configuration_period (tenant_id, asset_id);
CREATE INDEX purge_address_configuration_interface ON cmdb.network_address_configuration_period (tenant_id, interface_id);
CREATE INDEX purge_revision_network_address_ref ON cmdb.revision_network_member (tenant_id, object_id, address_config_ref)
    WHERE address_config_ref IS NOT NULL;

-- The normal address-history trigger rejects deletes. The project purge must
-- visit those rows explicitly, after their revision members and before assets.
-- +goose StatementBegin
DO $$
DECLARE definition text := pg_get_functiondef('project.purge_project(uuid)'::regprocedure);
BEGIN
  EXECUTE replace(definition,
    '''cmdb.network_adjacency_period'',''cmdb.network_baseline_period''',
    '''cmdb.network_address_configuration_period'',''cmdb.network_adjacency_period'',''cmdb.network_baseline_period''');
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$
DECLARE definition text := pg_get_functiondef('project.purge_project(uuid)'::regprocedure);
BEGIN
  EXECUTE replace(definition, '''cmdb.network_address_configuration_period'',', '');
END $$;
-- +goose StatementEnd
DROP INDEX cmdb.purge_revision_network_address_ref;
DROP INDEX cmdb.purge_address_configuration_interface;
DROP INDEX cmdb.purge_address_configuration_asset;
