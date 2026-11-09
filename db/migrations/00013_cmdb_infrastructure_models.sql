-- +goose Up
CREATE TABLE cmdb.model_extension_schema (
 schema_id uuid PRIMARY KEY,name text NOT NULL CHECK(btrim(name)<>''),version text NOT NULL CHECK(btrim(version)<>''),
 catalog_scope text NOT NULL CHECK(catalog_scope IN('global','tenant')),tenant_id uuid REFERENCES iam.tenant,
 definition jsonb NOT NULL CHECK(jsonb_typeof(definition)='object'),source_ref text NOT NULL CHECK(btrim(source_ref)<>''),created_at timestamptz NOT NULL DEFAULT now(),
 CHECK((catalog_scope='global' AND tenant_id IS NULL) OR(catalog_scope='tenant' AND tenant_id IS NOT NULL)),
 UNIQUE NULLS NOT DISTINCT(tenant_id,name,version)
);
CREATE TRIGGER extension_schema_immutable BEFORE UPDATE OR DELETE ON cmdb.model_extension_schema FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
ALTER TABLE cmdb.model_revision ADD COLUMN extension_schema_id uuid REFERENCES cmdb.model_extension_schema;
ALTER TABLE cmdb.model_revision ADD COLUMN review_required boolean NOT NULL DEFAULT false, ADD COLUMN origin_project_id uuid, ADD COLUMN based_on_revision_id uuid REFERENCES cmdb.model_revision;
ALTER TABLE cmdb.model_revision ADD FOREIGN KEY(tenant_id,origin_project_id) REFERENCES project.project(tenant_id,project_id);
ALTER TABLE cmdb.model_revision ADD CHECK(origin_project_id IS NULL OR tenant_id IS NOT NULL);
CREATE TABLE cmdb.infrastructure_profile (
 model_revision_id uuid PRIMARY KEY REFERENCES cmdb.model_revision,
 schema_version text NOT NULL CHECK(schema_version='cmdb.infrastructure.v1'),
 category text NOT NULL CHECK(category IN('server','gpu','switch','rack','pdu','ups','other')),
 switch_asic text, switch_capacity_bps bigint CHECK(switch_capacity_bps>0),
 rack_height_u integer CHECK(rack_height_u>0),mounting_width_inches numeric CHECK(mounting_width_inches>0),usable_depth_mm numeric CHECK(usable_depth_mm>0),
 rail_depth_min_mm numeric CHECK(rail_depth_min_mm>0),rail_depth_max_mm numeric CHECK(rail_depth_max_mm>0),
 static_load_kg numeric CHECK(static_load_kg>=0),dynamic_load_kg numeric CHECK(dynamic_load_kg>=0),
 airflow text,input_voltage_min_v numeric CHECK(input_voltage_min_v>0),input_voltage_max_v numeric CHECK(input_voltage_max_v>0),
 phase_count integer CHECK(phase_count IN(1,3)),rated_power_va numeric CHECK(rated_power_va>0),output_power_w numeric CHECK(output_power_w>0),
 outlet_count integer CHECK(outlet_count>0),outlet_type text,typical_power_w numeric CHECK(typical_power_w>=0),maximum_power_w numeric CHECK(maximum_power_w>=0),power_condition text,
 CHECK(rail_depth_max_mm>=rail_depth_min_mm),CHECK(input_voltage_max_v>=input_voltage_min_v),CHECK(maximum_power_w>=typical_power_w),
 CHECK(category='switch' OR (switch_asic IS NULL AND switch_capacity_bps IS NULL)),
 CHECK(category='rack' OR (rack_height_u IS NULL AND mounting_width_inches IS NULL AND usable_depth_mm IS NULL AND rail_depth_min_mm IS NULL AND rail_depth_max_mm IS NULL AND static_load_kg IS NULL AND dynamic_load_kg IS NULL)),
 CHECK(category IN('pdu','ups') OR (phase_count IS NULL AND rated_power_va IS NULL AND output_power_w IS NULL AND outlet_count IS NULL AND outlet_type IS NULL))
);
ALTER TABLE cmdb.port_template ADD COLUMN connector text;
CREATE TABLE cmdb.port_breakout_mode (
 model_revision_id uuid NOT NULL,template_path text NOT NULL,mode_name text NOT NULL CHECK(btrim(mode_name)<>''),
 child_count integer NOT NULL CHECK(child_count BETWEEN 2 AND 16),child_speed_bps bigint NOT NULL CHECK(child_speed_bps>0),
 source_software text NOT NULL CHECK(btrim(source_software)<>''),requires_disabled_template_paths text[] NOT NULL DEFAULT '{}',
 PRIMARY KEY(model_revision_id,template_path,mode_name),
 FOREIGN KEY(model_revision_id,template_path) REFERENCES cmdb.port_template(model_revision_id,template_path)
);
CREATE TRIGGER infrastructure_profile_immutable BEFORE INSERT OR UPDATE OR DELETE ON cmdb.infrastructure_profile FOR EACH ROW EXECUTE FUNCTION cmdb.protect_published_template();
CREATE TRIGGER breakout_mode_immutable BEFORE INSERT OR UPDATE OR DELETE ON cmdb.port_breakout_mode FOR EACH ROW EXECUTE FUNCTION cmdb.protect_published_template();
-- +goose StatementBegin
CREATE FUNCTION cmdb.check_breakout_capability() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE capacity bigint;
BEGIN
 SELECT max(speed) INTO capacity FROM cmdb.port_template p CROSS JOIN LATERAL unnest(p.supported_speed_bps) speed WHERE p.model_revision_id=NEW.model_revision_id AND p.template_path=NEW.template_path;
 IF capacity IS NOT NULL AND NEW.child_count::bigint*NEW.child_speed_bps>capacity THEN RAISE EXCEPTION 'breakout exceeds cage capacity' USING ERRCODE='23514'; END IF;
 IF EXISTS(SELECT 1 FROM unnest(NEW.requires_disabled_template_paths) peer WHERE peer=NEW.template_path OR NOT EXISTS(SELECT 1 FROM cmdb.port_template p WHERE p.model_revision_id=NEW.model_revision_id AND p.template_path=peer)) THEN RAISE EXCEPTION 'invalid breakout peer reference' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER breakout_capability_check BEFORE INSERT OR UPDATE ON cmdb.port_breakout_mode FOR EACH ROW EXECUTE FUNCTION cmdb.check_breakout_capability();
-- +goose StatementBegin
CREATE FUNCTION cmdb.check_model_schema_scope() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.extension_schema_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM cmdb.model_extension_schema s WHERE s.schema_id=NEW.extension_schema_id AND(s.tenant_id IS NULL OR s.tenant_id=NEW.tenant_id)) THEN RAISE EXCEPTION 'extension schema scope mismatch' USING ERRCODE='23514'; END IF;
 IF NEW.based_on_revision_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM cmdb.model_revision s WHERE s.model_revision_id=NEW.based_on_revision_id AND(s.tenant_id IS NULL OR s.tenant_id=NEW.tenant_id)) THEN RAISE EXCEPTION 'based-on revision scope mismatch' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER model_schema_scope_check BEFORE INSERT OR UPDATE ON cmdb.model_revision FOR EACH ROW EXECUTE FUNCTION cmdb.check_model_schema_scope();
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN IF EXISTS(SELECT 1 FROM cmdb.infrastructure_profile) OR EXISTS(SELECT 1 FROM cmdb.port_breakout_mode) THEN RAISE EXCEPTION 'infrastructure model facts exist'; END IF; END $$;
-- +goose StatementEnd
DROP TABLE cmdb.port_breakout_mode,cmdb.infrastructure_profile;
ALTER TABLE cmdb.port_template DROP COLUMN connector;
ALTER TABLE cmdb.model_revision DROP COLUMN origin_project_id,DROP COLUMN based_on_revision_id,DROP COLUMN review_required;

ALTER TABLE cmdb.model_revision DROP COLUMN extension_schema_id;
DROP TABLE cmdb.model_extension_schema;

DROP TRIGGER model_schema_scope_check ON cmdb.model_revision;
DROP FUNCTION cmdb.check_model_schema_scope(),cmdb.check_breakout_capability();
