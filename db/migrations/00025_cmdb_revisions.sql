-- +goose Up
CREATE TABLE cmdb.cable_period (
 period_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,cable_id uuid NOT NULL,
 cable_type text NOT NULL CHECK(btrim(cable_type)<>''),media_type text NOT NULL CHECK(btrim(media_type)<>''),
 connector_a_type text NOT NULL CHECK(btrim(connector_a_type)<>''),connector_b_type text NOT NULL CHECK(btrim(connector_b_type)<>''),
 length_mm bigint CHECK(length_mm>=0),rated_speed_bps bigint CHECK(rated_speed_bps>=0),part_number text,
 fact_state text NOT NULL CHECK(fact_state IN('planned','observed')),revision bigint NOT NULL CHECK(revision>0),
 valid_from timestamptz NOT NULL,valid_to timestamptz,recorded_from timestamptz NOT NULL,recorded_to timestamptz,
 provenance jsonb NOT NULL CHECK(jsonb_typeof(provenance)='array' AND jsonb_array_length(provenance)>0),
 FOREIGN KEY(tenant_id,cable_id) REFERENCES cmdb.asset(tenant_id,ci_id),
 CHECK(valid_to IS NULL OR valid_to>valid_from),CHECK(recorded_to IS NULL OR recorded_to>recorded_from),
 EXCLUDE USING gist(tenant_id WITH =,cable_id WITH =,fact_state WITH =,tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&)
);
CREATE TRIGGER cable_history BEFORE UPDATE OR DELETE ON cmdb.cable_period FOR EACH ROW EXECUTE FUNCTION cmdb.protect_binding_period();
-- +goose StatementBegin
CREATE FUNCTION cmdb.check_cable_profile() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM cmdb.asset WHERE tenant_id=NEW.tenant_id AND ci_id=NEW.cable_id AND asset_type='cable') THEN
 RAISE EXCEPTION 'cable profile requires cable asset' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER cable_profile_type BEFORE INSERT ON cmdb.cable_period FOR EACH ROW EXECUTE FUNCTION cmdb.check_cable_profile();
CREATE TABLE cmdb.revision (
 revision_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,project_id uuid NOT NULL,deployment_id uuid,
 valid_at timestamptz NOT NULL,known_at timestamptz NOT NULL,schema_version text NOT NULL,
 snapshot_hash text NOT NULL CHECK(snapshot_hash ~ '^[a-f0-9]{64}$'),
 asset_set_hash text NOT NULL CHECK(asset_set_hash ~ '^[a-f0-9]{64}$'),
 source_revision_ids text[] NOT NULL,manifest jsonb NOT NULL CHECK(jsonb_typeof(manifest)='object'),
 created_by uuid NOT NULL REFERENCES iam.app_user,created_at timestamptz NOT NULL,
 UNIQUE(tenant_id,revision_id),
 FOREIGN KEY(tenant_id,project_id) REFERENCES project.project(tenant_id,project_id),
 FOREIGN KEY(project_id,deployment_id) REFERENCES project.deployment(project_id,deployment_id)
);
CREATE TRIGGER revision_immutable BEFORE UPDATE OR DELETE ON cmdb.revision FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
ALTER TABLE cmdb.model_binding_period ADD CONSTRAINT revision_ref_bindings UNIQUE(tenant_id,period_id);
ALTER TABLE cmdb.hardware_component_period ADD CONSTRAINT revision_ref_components UNIQUE(tenant_id,period_id);
ALTER TABLE cmdb.hardware_slot ADD CONSTRAINT revision_ref_slots UNIQUE(tenant_id,ci_id);
ALTER TABLE cmdb.component_installation ADD CONSTRAINT revision_ref_installations UNIQUE(tenant_id,period_id);
ALTER TABLE cmdb.component_realization_period ADD CONSTRAINT revision_ref_realizations UNIQUE(tenant_id,period_id);
ALTER TABLE cmdb.network_port_period ADD CONSTRAINT revision_ref_ports UNIQUE(tenant_id,period_id);
ALTER TABLE cmdb.network_interface_period ADD CONSTRAINT revision_ref_interfaces UNIQUE(tenant_id,period_id);
ALTER TABLE cmdb.connection_period ADD CONSTRAINT revision_ref_connections UNIQUE(tenant_id,period_id);
ALTER TABLE cmdb.rack_placement_period ADD CONSTRAINT revision_ref_placements UNIQUE(tenant_id,period_id);
ALTER TABLE cmdb.hardware_relation_period ADD CONSTRAINT revision_ref_hardware_relations UNIQUE(tenant_id,period_id);
ALTER TABLE cmdb.mig_configuration_period ADD CONSTRAINT revision_ref_mig_configurations UNIQUE(tenant_id,period_id);
ALTER TABLE cmdb.mig_resource_period ADD CONSTRAINT revision_ref_mig_resources UNIQUE(tenant_id,period_id);
ALTER TABLE cmdb.external_ref ADD CONSTRAINT revision_ref_external_refs UNIQUE(tenant_id,external_ref_id);
ALTER TABLE cmdb.fact_observation ADD CONSTRAINT revision_ref_observations UNIQUE(tenant_id,observation_id);
ALTER TABLE cmdb.expected_component ADD CONSTRAINT revision_ref_expected_components UNIQUE(tenant_id,expectation_id);
ALTER TABLE cmdb.expected_slot ADD CONSTRAINT revision_ref_expected_slots UNIQUE(tenant_id,expectation_id);
ALTER TABLE cmdb.expected_interface ADD CONSTRAINT revision_ref_expected_interfaces UNIQUE(tenant_id,expectation_id);
ALTER TABLE cmdb.expected_port ADD CONSTRAINT revision_ref_expected_ports UNIQUE(tenant_id,expectation_id);
ALTER TABLE cmdb.cable_period ADD CONSTRAINT revision_ref_cables UNIQUE(tenant_id,period_id);
CREATE TABLE cmdb.revision_member (
 tenant_id uuid NOT NULL,revision_id uuid NOT NULL,section text NOT NULL,object_id uuid NOT NULL,
 version_ref uuid NOT NULL,version_number bigint NOT NULL DEFAULT 0,
 content_hash text NOT NULL CHECK(content_hash ~ '^[a-f0-9]{64}$'),
 PRIMARY KEY(revision_id,section,object_id,version_ref,version_number),
 FOREIGN KEY(tenant_id,revision_id) REFERENCES cmdb.revision(tenant_id,revision_id) DEFERRABLE INITIALLY DEFERRED,
 assets_ref uuid,
 FOREIGN KEY(tenant_id,assets_ref,version_number) REFERENCES cmdb.asset_version(tenant_id,ci_id,revision),
 assignments_ref uuid,
 FOREIGN KEY(tenant_id,assignments_ref,version_number) REFERENCES cmdb.project_ci_assignment(tenant_id,assignment_id,revision),
 bindings_ref uuid,
 FOREIGN KEY(tenant_id,bindings_ref) REFERENCES cmdb.model_binding_period(tenant_id,period_id),
 components_ref uuid,
 FOREIGN KEY(tenant_id,components_ref) REFERENCES cmdb.hardware_component_period(tenant_id,period_id),
 slots_ref uuid,
 FOREIGN KEY(tenant_id,slots_ref) REFERENCES cmdb.hardware_slot(tenant_id,ci_id),
 installations_ref uuid,
 FOREIGN KEY(tenant_id,installations_ref) REFERENCES cmdb.component_installation(tenant_id,period_id),
 realizations_ref uuid,
 FOREIGN KEY(tenant_id,realizations_ref) REFERENCES cmdb.component_realization_period(tenant_id,period_id),
 ports_ref uuid,
 FOREIGN KEY(tenant_id,ports_ref) REFERENCES cmdb.network_port_period(tenant_id,period_id),
 interfaces_ref uuid,
 FOREIGN KEY(tenant_id,interfaces_ref) REFERENCES cmdb.network_interface_period(tenant_id,period_id),
 connections_ref uuid,
 FOREIGN KEY(tenant_id,connections_ref) REFERENCES cmdb.connection_period(tenant_id,period_id),
 placements_ref uuid,
 FOREIGN KEY(tenant_id,placements_ref) REFERENCES cmdb.rack_placement_period(tenant_id,period_id),
 hardware_relations_ref uuid,
 FOREIGN KEY(tenant_id,hardware_relations_ref) REFERENCES cmdb.hardware_relation_period(tenant_id,period_id),
 mig_configurations_ref uuid,
 FOREIGN KEY(tenant_id,mig_configurations_ref) REFERENCES cmdb.mig_configuration_period(tenant_id,period_id),
 mig_resources_ref uuid,
 FOREIGN KEY(tenant_id,mig_resources_ref) REFERENCES cmdb.mig_resource_period(tenant_id,period_id),
 external_refs_ref uuid,
 FOREIGN KEY(tenant_id,external_refs_ref) REFERENCES cmdb.external_ref(tenant_id,external_ref_id),
 observations_ref uuid,
 FOREIGN KEY(tenant_id,observations_ref) REFERENCES cmdb.fact_observation(tenant_id,observation_id),
 expected_components_ref uuid,
 FOREIGN KEY(tenant_id,expected_components_ref) REFERENCES cmdb.expected_component(tenant_id,expectation_id),
 expected_slots_ref uuid,
 FOREIGN KEY(tenant_id,expected_slots_ref) REFERENCES cmdb.expected_slot(tenant_id,expectation_id),
 expected_interfaces_ref uuid,
 FOREIGN KEY(tenant_id,expected_interfaces_ref) REFERENCES cmdb.expected_interface(tenant_id,expectation_id),
 expected_ports_ref uuid,
 FOREIGN KEY(tenant_id,expected_ports_ref) REFERENCES cmdb.expected_port(tenant_id,expectation_id),
 cables_ref uuid,
 FOREIGN KEY(tenant_id,cables_ref) REFERENCES cmdb.cable_period(tenant_id,period_id),
 models_ref uuid,
 FOREIGN KEY(models_ref) REFERENCES cmdb.model_revision(model_revision_id),
 CHECK(num_nonnulls(assets_ref,assignments_ref,bindings_ref,components_ref,slots_ref,installations_ref,realizations_ref,ports_ref,interfaces_ref,connections_ref,placements_ref,hardware_relations_ref,mig_configurations_ref,mig_resources_ref,external_refs_ref,observations_ref,expected_components_ref,expected_slots_ref,expected_interfaces_ref,expected_ports_ref,cables_ref,models_ref)=1),
 CHECK((section='assets' AND assets_ref IS NOT NULL AND version_ref=assets_ref AND version_number>0) OR (section='assignments' AND assignments_ref IS NOT NULL AND version_ref=assignments_ref AND version_number>0) OR (section='bindings' AND bindings_ref IS NOT NULL AND version_ref=bindings_ref AND version_number=0) OR (section='components' AND components_ref IS NOT NULL AND version_ref=components_ref AND version_number=0) OR (section='slots' AND slots_ref IS NOT NULL AND version_ref=slots_ref AND version_number=0) OR (section='installations' AND installations_ref IS NOT NULL AND version_ref=installations_ref AND version_number=0) OR (section='realizations' AND realizations_ref IS NOT NULL AND version_ref=realizations_ref AND version_number=0) OR (section='ports' AND ports_ref IS NOT NULL AND version_ref=ports_ref AND version_number=0) OR (section='interfaces' AND interfaces_ref IS NOT NULL AND version_ref=interfaces_ref AND version_number=0) OR (section='connections' AND connections_ref IS NOT NULL AND version_ref=connections_ref AND version_number=0) OR (section='placements' AND placements_ref IS NOT NULL AND version_ref=placements_ref AND version_number=0) OR (section='hardware_relations' AND hardware_relations_ref IS NOT NULL AND version_ref=hardware_relations_ref AND version_number=0) OR (section='mig_configurations' AND mig_configurations_ref IS NOT NULL AND version_ref=mig_configurations_ref AND version_number=0) OR (section='mig_resources' AND mig_resources_ref IS NOT NULL AND version_ref=mig_resources_ref AND version_number=0) OR (section='external_refs' AND external_refs_ref IS NOT NULL AND version_ref=external_refs_ref AND version_number=0) OR (section='observations' AND observations_ref IS NOT NULL AND version_ref=observations_ref AND version_number=0) OR (section='expected_components' AND expected_components_ref IS NOT NULL AND version_ref=expected_components_ref AND version_number=0) OR (section='expected_slots' AND expected_slots_ref IS NOT NULL AND version_ref=expected_slots_ref AND version_number=0) OR (section='expected_interfaces' AND expected_interfaces_ref IS NOT NULL AND version_ref=expected_interfaces_ref AND version_number=0) OR (section='expected_ports' AND expected_ports_ref IS NOT NULL AND version_ref=expected_ports_ref AND version_number=0) OR (section='cables' AND cables_ref IS NOT NULL AND version_ref=cables_ref AND version_number=0) OR (section='models' AND models_ref IS NOT NULL AND version_ref=models_ref AND version_number=0))
);
-- Membership is inserted before the immutable manifest, in the same transaction.
-- +goose StatementBegin
CREATE FUNCTION cmdb.seal_revision_member() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF EXISTS(SELECT 1 FROM cmdb.revision WHERE revision_id=NEW.revision_id) THEN
 RAISE EXCEPTION 'revision membership is sealed' USING ERRCODE='23514'; END IF;
 IF NEW.models_ref IS NOT NULL AND NOT EXISTS(SELECT 1 FROM cmdb.model_revision WHERE model_revision_id=NEW.models_ref AND (tenant_id IS NULL OR tenant_id=NEW.tenant_id) AND state IN('published','deprecated')) THEN
 RAISE EXCEPTION 'invalid model revision scope' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER revision_member_seal BEFORE INSERT ON cmdb.revision_member FOR EACH ROW EXECUTE FUNCTION cmdb.seal_revision_member();
CREATE TRIGGER revision_member_immutable BEFORE UPDATE OR DELETE ON cmdb.revision_member FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
CREATE TRIGGER external_ref_history BEFORE UPDATE OR DELETE ON cmdb.external_ref FOR EACH ROW EXECUTE FUNCTION cmdb.protect_binding_period();
-- +goose Down
DROP TRIGGER external_ref_history ON cmdb.external_ref;
DROP TABLE cmdb.revision_member;
DROP FUNCTION cmdb.seal_revision_member();
DROP TABLE cmdb.revision;
ALTER TABLE cmdb.cable_period DROP CONSTRAINT revision_ref_cables;
ALTER TABLE cmdb.expected_port DROP CONSTRAINT revision_ref_expected_ports;
ALTER TABLE cmdb.expected_interface DROP CONSTRAINT revision_ref_expected_interfaces;
ALTER TABLE cmdb.expected_slot DROP CONSTRAINT revision_ref_expected_slots;
ALTER TABLE cmdb.expected_component DROP CONSTRAINT revision_ref_expected_components;
ALTER TABLE cmdb.fact_observation DROP CONSTRAINT revision_ref_observations;
ALTER TABLE cmdb.external_ref DROP CONSTRAINT revision_ref_external_refs;
ALTER TABLE cmdb.mig_resource_period DROP CONSTRAINT revision_ref_mig_resources;
ALTER TABLE cmdb.mig_configuration_period DROP CONSTRAINT revision_ref_mig_configurations;
ALTER TABLE cmdb.hardware_relation_period DROP CONSTRAINT revision_ref_hardware_relations;
ALTER TABLE cmdb.rack_placement_period DROP CONSTRAINT revision_ref_placements;
ALTER TABLE cmdb.connection_period DROP CONSTRAINT revision_ref_connections;
ALTER TABLE cmdb.network_interface_period DROP CONSTRAINT revision_ref_interfaces;
ALTER TABLE cmdb.network_port_period DROP CONSTRAINT revision_ref_ports;
ALTER TABLE cmdb.component_realization_period DROP CONSTRAINT revision_ref_realizations;
ALTER TABLE cmdb.component_installation DROP CONSTRAINT revision_ref_installations;
ALTER TABLE cmdb.hardware_slot DROP CONSTRAINT revision_ref_slots;
ALTER TABLE cmdb.hardware_component_period DROP CONSTRAINT revision_ref_components;
ALTER TABLE cmdb.model_binding_period DROP CONSTRAINT revision_ref_bindings;
DROP TABLE cmdb.cable_period;
DROP FUNCTION cmdb.check_cable_profile();
