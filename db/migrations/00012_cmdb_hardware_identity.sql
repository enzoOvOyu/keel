-- +goose Up
-- 物理身份独立于型号 Expected；父级、型号和槽位随双时态版本保存。
CREATE TABLE cmdb.hardware_component (
 tenant_id uuid NOT NULL, ci_id uuid PRIMARY KEY,
 component_type text NOT NULL CHECK(component_type IN('cpu','gpu','memory','nic','hca','dpu','nvswitch','pcie_switch','drive','storage_controller','psu','fan','optic','board','tray_module','other')),
 UNIQUE(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,ci_id) REFERENCES cmdb.ci(tenant_id,ci_id)
);
CREATE TABLE cmdb.hardware_component_period (
 period_id uuid PRIMARY KEY CHECK(period_id <> '00000000-0000-0000-0000-000000000000'),tenant_id uuid NOT NULL,ci_id uuid NOT NULL,
 root_asset_id uuid NOT NULL,parent_ci_id uuid NOT NULL,model_revision_id uuid REFERENCES cmdb.model_revision,
 slot_id uuid, fact_state text NOT NULL CHECK(fact_state IN('observed','verified')),
 provenance jsonb NOT NULL CHECK(jsonb_typeof(provenance)='array' AND jsonb_array_length(provenance)>0),
 valid_from timestamptz NOT NULL,valid_to timestamptz,
 recorded_from timestamptz NOT NULL DEFAULT now(),recorded_to timestamptz,
 FOREIGN KEY(tenant_id,ci_id) REFERENCES cmdb.hardware_component(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,root_asset_id) REFERENCES cmdb.ci(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,parent_ci_id) REFERENCES cmdb.ci(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,slot_id) REFERENCES cmdb.ci(tenant_id,ci_id),
 CHECK(ci_id<>parent_ci_id AND ci_id<>root_asset_id),
 CHECK(valid_to IS NULL OR valid_to>valid_from),CHECK(recorded_to IS NULL OR recorded_to>recorded_from),
 EXCLUDE USING gist(tenant_id WITH =,ci_id WITH =,tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&)
);
CREATE INDEX hardware_component_host ON cmdb.hardware_component_period(tenant_id,root_asset_id,ci_id);
CREATE INDEX hardware_component_parent ON cmdb.hardware_component_period(tenant_id,parent_ci_id,ci_id);
-- +goose StatementBegin
CREATE FUNCTION cmdb.check_hardware_period() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'hardware history is immutable'; END IF;
 IF TG_OP='UPDATE' THEN
  IF OLD.recorded_to IS NOT NULL OR NEW.recorded_to IS NULL OR (to_jsonb(NEW)-'recorded_to') IS DISTINCT FROM (to_jsonb(OLD)-'recorded_to') THEN
   RAISE EXCEPTION 'only recorded range closure is allowed';
  END IF;
  RETURN NEW;
 END IF;
 IF NOT EXISTS(SELECT 1 FROM cmdb.asset WHERE tenant_id=NEW.tenant_id AND ci_id=NEW.root_asset_id) THEN RAISE EXCEPTION 'hardware root must be an asset' USING ERRCODE='23514'; END IF;
 IF NEW.parent_ci_id<>NEW.root_asset_id AND NOT EXISTS(SELECT 1 FROM cmdb.hardware_component_period p WHERE p.tenant_id=NEW.tenant_id AND p.ci_id=NEW.parent_ci_id AND p.root_asset_id=NEW.root_asset_id AND tstzrange(p.valid_from,p.valid_to,'[)') @> tstzrange(NEW.valid_from,NEW.valid_to,'[)') AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> NEW.recorded_from) THEN RAISE EXCEPTION 'component parent must belong to the same physical host' USING ERRCODE='23514'; END IF;
 IF NEW.model_revision_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM cmdb.model_revision WHERE model_revision_id=NEW.model_revision_id AND (tenant_id IS NULL OR tenant_id=NEW.tenant_id) AND state IN('published','deprecated')) THEN RAISE EXCEPTION 'model revision scope or state invalid' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER hardware_period_guard BEFORE INSERT OR UPDATE OR DELETE ON cmdb.hardware_component_period FOR EACH ROW EXECUTE FUNCTION cmdb.check_hardware_period();
CREATE TRIGGER hardware_identity_immutable BEFORE UPDATE OR DELETE ON cmdb.hardware_component FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN IF EXISTS(SELECT 1 FROM cmdb.hardware_component) THEN RAISE EXCEPTION 'hardware identities exist'; END IF; END $$;
-- +goose StatementEnd
DROP TABLE cmdb.hardware_component_period;
DROP TABLE cmdb.hardware_component;
DROP FUNCTION cmdb.check_hardware_period();
