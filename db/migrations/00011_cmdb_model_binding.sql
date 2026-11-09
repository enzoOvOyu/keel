-- +goose Up
ALTER TABLE cmdb.asset ADD CONSTRAINT asset_tenant_identity UNIQUE(tenant_id,ci_id);
CREATE TABLE cmdb.model_binding (
 binding_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,asset_id uuid NOT NULL,
 model_revision_id uuid NOT NULL REFERENCES cmdb.model_revision,
 created_by uuid NOT NULL REFERENCES iam.app_user,reason text NOT NULL DEFAULT '',
 UNIQUE(binding_id,tenant_id,asset_id,model_revision_id),
 FOREIGN KEY(tenant_id,asset_id) REFERENCES cmdb.asset(tenant_id,ci_id)
);
-- +goose StatementBegin
CREATE FUNCTION cmdb.check_model_binding_scope() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM cmdb.model_revision WHERE model_revision_id=NEW.model_revision_id AND (tenant_id IS NULL OR tenant_id=NEW.tenant_id)) THEN
 RAISE EXCEPTION 'model binding crosses tenant boundary' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER model_binding_scope BEFORE INSERT ON cmdb.model_binding FOR EACH ROW EXECUTE FUNCTION cmdb.check_model_binding_scope();
CREATE TABLE cmdb.model_binding_period (
 period_id uuid PRIMARY KEY,binding_id uuid NOT NULL,tenant_id uuid NOT NULL,asset_id uuid NOT NULL,model_revision_id uuid NOT NULL,
 valid_from timestamptz NOT NULL,valid_to timestamptz,recorded_from timestamptz NOT NULL,recorded_to timestamptz,
 CHECK(valid_to IS NULL OR valid_to>valid_from),CHECK(recorded_to IS NULL OR recorded_to>recorded_from),
 FOREIGN KEY(binding_id,tenant_id,asset_id,model_revision_id) REFERENCES cmdb.model_binding(binding_id,tenant_id,asset_id,model_revision_id),
 EXCLUDE USING gist(tenant_id WITH =,asset_id WITH =,tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&)
);
CREATE INDEX model_binding_current ON cmdb.model_binding_period(tenant_id,asset_id,valid_from) WHERE recorded_to IS NULL;
-- 四类预期记录有各自的强类型模板 FK；身份不进入 CI 表，不冒充物理组件。
CREATE TABLE cmdb.expected_component (
 expectation_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,asset_id uuid NOT NULL,binding_id uuid NOT NULL,
 model_revision_id uuid NOT NULL,template_path text NOT NULL,quantity integer NOT NULL CHECK(quantity>0),
 UNIQUE(binding_id,template_path),
 FOREIGN KEY(binding_id,tenant_id,asset_id,model_revision_id) REFERENCES cmdb.model_binding(binding_id,tenant_id,asset_id,model_revision_id),
 FOREIGN KEY(model_revision_id,template_path) REFERENCES cmdb.component_template(model_revision_id,template_path)
);
CREATE TABLE cmdb.expected_slot (
 expectation_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,asset_id uuid NOT NULL,binding_id uuid NOT NULL,
 model_revision_id uuid NOT NULL,template_path text NOT NULL,quantity integer NOT NULL CHECK(quantity>0),
 UNIQUE(binding_id,template_path),
 FOREIGN KEY(binding_id,tenant_id,asset_id,model_revision_id) REFERENCES cmdb.model_binding(binding_id,tenant_id,asset_id,model_revision_id),
 FOREIGN KEY(model_revision_id,template_path) REFERENCES cmdb.slot_template(model_revision_id,template_path)
);
CREATE TABLE cmdb.expected_interface (
 expectation_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,asset_id uuid NOT NULL,binding_id uuid NOT NULL,
 model_revision_id uuid NOT NULL,template_path text NOT NULL,quantity integer NOT NULL CHECK(quantity>0),
 UNIQUE(binding_id,template_path),
 FOREIGN KEY(binding_id,tenant_id,asset_id,model_revision_id) REFERENCES cmdb.model_binding(binding_id,tenant_id,asset_id,model_revision_id),
 FOREIGN KEY(model_revision_id,template_path) REFERENCES cmdb.interface_template(model_revision_id,template_path)
);
CREATE TABLE cmdb.expected_port (
 expectation_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,asset_id uuid NOT NULL,binding_id uuid NOT NULL,
 model_revision_id uuid NOT NULL,template_path text NOT NULL,quantity integer NOT NULL CHECK(quantity>0),
 UNIQUE(binding_id,template_path),
 FOREIGN KEY(binding_id,tenant_id,asset_id,model_revision_id) REFERENCES cmdb.model_binding(binding_id,tenant_id,asset_id,model_revision_id),
 FOREIGN KEY(model_revision_id,template_path) REFERENCES cmdb.port_template(model_revision_id,template_path)
);
CREATE TRIGGER model_binding_immutable BEFORE UPDATE OR DELETE ON cmdb.model_binding FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
CREATE TRIGGER expected_component_immutable BEFORE UPDATE OR DELETE ON cmdb.expected_component FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
CREATE TRIGGER expected_slot_immutable BEFORE UPDATE OR DELETE ON cmdb.expected_slot FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
CREATE TRIGGER expected_interface_immutable BEFORE UPDATE OR DELETE ON cmdb.expected_interface FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
CREATE TRIGGER expected_port_immutable BEFORE UPDATE OR DELETE ON cmdb.expected_port FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
ALTER TABLE cmdb.asset_version ADD COLUMN model_revision_id uuid REFERENCES cmdb.model_revision;
-- +goose StatementBegin
CREATE FUNCTION cmdb.protect_binding_period() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'binding history is immutable' USING ERRCODE='23514'; END IF;
 IF OLD.recorded_to IS NOT NULL OR NEW.recorded_to IS NULL OR (to_jsonb(NEW)-'recorded_to')<>(to_jsonb(OLD)-'recorded_to') THEN
 RAISE EXCEPTION 'only closing recorded range is allowed' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER binding_period_immutable BEFORE UPDATE OR DELETE ON cmdb.model_binding_period FOR EACH ROW EXECUTE FUNCTION cmdb.protect_binding_period();
-- +goose Down
ALTER TABLE cmdb.asset_version DROP COLUMN model_revision_id;
DROP TABLE cmdb.expected_port,cmdb.expected_interface,cmdb.expected_slot,cmdb.expected_component,cmdb.model_binding_period,cmdb.model_binding;

-- Composite asset identity is also useful to later typed CMDB tables.

DROP FUNCTION cmdb.check_model_binding_scope(),cmdb.protect_binding_period();
