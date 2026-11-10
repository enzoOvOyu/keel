-- +goose Up
ALTER TABLE cmdb.expected_component ADD CONSTRAINT expected_component_scope UNIQUE(tenant_id,asset_id,expectation_id);
CREATE TABLE cmdb.component_realization (
 realization_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,asset_id uuid NOT NULL,
 expectation_id uuid NOT NULL,component_id uuid NOT NULL,
 created_by uuid NOT NULL REFERENCES iam.app_user,reason text NOT NULL CHECK(length(trim(reason))>0),
 UNIQUE(tenant_id,realization_id),
 FOREIGN KEY(tenant_id,asset_id,expectation_id) REFERENCES cmdb.expected_component(tenant_id,asset_id,expectation_id),
 FOREIGN KEY(tenant_id,component_id) REFERENCES cmdb.hardware_component(tenant_id,ci_id),
 UNIQUE(tenant_id,realization_id,component_id,expectation_id)
);
CREATE TABLE cmdb.component_realization_period (
 period_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,realization_id uuid NOT NULL,component_id uuid NOT NULL,expectation_id uuid NOT NULL,
 valid_from timestamptz NOT NULL,valid_to timestamptz,recorded_from timestamptz NOT NULL,recorded_to timestamptz,
 fact_state text NOT NULL CHECK(fact_state IN('observed','verified')),
 provenance jsonb NOT NULL CHECK(jsonb_typeof(provenance)='array' AND jsonb_array_length(provenance)>0),
 CHECK(valid_to IS NULL OR valid_to>valid_from),CHECK(recorded_to IS NULL OR recorded_to>recorded_from),
 FOREIGN KEY(tenant_id,realization_id,component_id,expectation_id) REFERENCES cmdb.component_realization(tenant_id,realization_id,component_id,expectation_id),
 EXCLUDE USING gist(tenant_id WITH =,component_id WITH =,tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&)
);
CREATE INDEX component_realization_expectation ON cmdb.component_realization_period(tenant_id,expectation_id) WHERE recorded_to IS NULL;
CREATE INDEX component_realization_asset ON cmdb.component_realization(tenant_id,asset_id,realization_id);
CREATE TRIGGER realization_identity_immutable BEFORE UPDATE OR DELETE ON cmdb.component_realization FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
CREATE TRIGGER realization_period_immutable BEFORE UPDATE OR DELETE ON cmdb.component_realization_period FOR EACH ROW EXECUTE FUNCTION cmdb.protect_binding_period();
-- Quantity is serialized by the expectation row; valid-time overlap is evaluated at all interval starts.
-- +goose StatementBegin
CREATE FUNCTION cmdb.check_component_realization() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE maximum integer;
BEGIN
 SELECT quantity INTO maximum FROM cmdb.expected_component WHERE tenant_id=NEW.tenant_id AND expectation_id=NEW.expectation_id FOR UPDATE;
 IF NOT EXISTS(SELECT 1 FROM cmdb.expected_component e JOIN cmdb.component_template t USING(model_revision_id,template_path)
 JOIN cmdb.model_binding_period b ON b.binding_id=e.binding_id AND b.tenant_id=e.tenant_id AND b.asset_id=e.asset_id AND b.model_revision_id=e.model_revision_id
 JOIN cmdb.hardware_component h ON h.tenant_id=e.tenant_id AND h.ci_id=NEW.component_id AND h.component_type=t.component_type
 JOIN cmdb.hardware_component_period p ON p.tenant_id=h.tenant_id AND p.ci_id=h.ci_id AND p.root_asset_id=e.asset_id
 WHERE e.expectation_id=NEW.expectation_id AND e.tenant_id=NEW.tenant_id
 AND (t.component_model_revision_id IS NULL OR t.component_model_revision_id=p.model_revision_id)
 AND tstzrange(b.valid_from,b.valid_to,'[)') @> tstzrange(NEW.valid_from,NEW.valid_to,'[)')
 AND tstzrange(b.recorded_from,b.recorded_to,'[)') @> NEW.recorded_from
 AND tstzrange(p.valid_from,p.valid_to,'[)') @> NEW.valid_from
 AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> NEW.recorded_from) THEN
 RAISE EXCEPTION 'realization requires matching Host/type/model and binding interval' USING ERRCODE='23514'; END IF;
 IF EXISTS(SELECT 1 FROM (SELECT NEW.valid_from AS at UNION SELECT valid_from FROM cmdb.component_realization_period WHERE tenant_id=NEW.tenant_id AND expectation_id=NEW.expectation_id AND recorded_to IS NULL AND tstzrange(NEW.valid_from,NEW.valid_to,'[)') @> valid_from) starts
 WHERE (SELECT count(*) FROM cmdb.component_realization_period p WHERE p.tenant_id=NEW.tenant_id AND p.expectation_id=NEW.expectation_id AND p.recorded_to IS NULL AND tstzrange(p.valid_from,p.valid_to,'[)') @> starts.at)>=maximum) THEN
 RAISE EXCEPTION 'realization exceeds expected quantity' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER realization_constraints BEFORE INSERT ON cmdb.component_realization_period FOR EACH ROW EXECUTE FUNCTION cmdb.check_component_realization();
CREATE TABLE cmdb.hardware_slot (
 tenant_id uuid NOT NULL,ci_id uuid PRIMARY KEY,root_asset_id uuid NOT NULL,parent_ci_id uuid NOT NULL,
 slot_name text NOT NULL CHECK(length(trim(slot_name))>0),slot_type text NOT NULL,position text NOT NULL DEFAULT '',
 supported_component_types text[] NOT NULL CHECK(cardinality(supported_component_types)>0),
 provenance jsonb NOT NULL CHECK(jsonb_typeof(provenance)='array' AND jsonb_array_length(provenance)>0),created_at timestamptz NOT NULL,
 UNIQUE(tenant_id,ci_id),UNIQUE(tenant_id,parent_ci_id,slot_name),
 FOREIGN KEY(tenant_id,ci_id) REFERENCES cmdb.ci(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,root_asset_id) REFERENCES cmdb.asset(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,parent_ci_id) REFERENCES cmdb.ci(tenant_id,ci_id)
);
CREATE TRIGGER hardware_slot_immutable BEFORE UPDATE OR DELETE ON cmdb.hardware_slot FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
CREATE TABLE cmdb.component_installation (
 period_id uuid PRIMARY KEY,installation_id uuid NOT NULL,tenant_id uuid NOT NULL,asset_id uuid NOT NULL,component_id uuid NOT NULL,slot_id uuid NOT NULL,
 valid_from timestamptz NOT NULL,valid_to timestamptz,recorded_from timestamptz NOT NULL,recorded_to timestamptz,
 revision integer NOT NULL DEFAULT 1,reason text NOT NULL DEFAULT '',evidence_ref text NOT NULL CHECK(length(trim(evidence_ref))>0),
 FOREIGN KEY(tenant_id,component_id) REFERENCES cmdb.hardware_component(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,slot_id) REFERENCES cmdb.hardware_slot(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,asset_id) REFERENCES cmdb.asset(tenant_id,ci_id),
 CHECK(valid_to IS NULL OR valid_to>valid_from),CHECK(recorded_to IS NULL OR recorded_to>recorded_from),
 EXCLUDE USING gist(tenant_id WITH =,slot_id WITH =,tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&),
 EXCLUDE USING gist(tenant_id WITH =,component_id WITH =,tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&)
);
CREATE INDEX installation_asset ON cmdb.component_installation(tenant_id,asset_id,installation_id);
CREATE TRIGGER installation_history BEFORE UPDATE OR DELETE ON cmdb.component_installation FOR EACH ROW EXECUTE FUNCTION cmdb.protect_binding_period();
-- +goose StatementBegin
CREATE FUNCTION cmdb.check_installation_scope() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM cmdb.hardware_slot s JOIN cmdb.hardware_component h ON h.tenant_id=s.tenant_id AND h.ci_id=NEW.component_id
 WHERE s.tenant_id=NEW.tenant_id AND s.ci_id=NEW.slot_id AND s.root_asset_id=NEW.asset_id AND h.component_type=ANY(s.supported_component_types) AND EXISTS(SELECT 1 FROM cmdb.hardware_component_period p WHERE p.tenant_id=NEW.tenant_id AND p.ci_id=NEW.component_id AND p.root_asset_id=NEW.asset_id AND tstzrange(p.valid_from,p.valid_to,'[)') @> NEW.valid_from AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> NEW.recorded_from)) THEN
 RAISE EXCEPTION 'slot owner or supported component type mismatch' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER installation_scope BEFORE INSERT ON cmdb.component_installation FOR EACH ROW EXECUTE FUNCTION cmdb.check_installation_scope();

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cmdb.check_hardware_period() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'hardware history is immutable'; END IF;
 IF TG_OP='UPDATE' THEN
  IF OLD.recorded_to IS NOT NULL OR NEW.recorded_to IS NULL OR (to_jsonb(NEW)-'recorded_to') IS DISTINCT FROM (to_jsonb(OLD)-'recorded_to') THEN
   RAISE EXCEPTION 'only recorded range closure is allowed';
  END IF;
  RETURN NEW;
 END IF;
 IF NOT EXISTS(SELECT 1 FROM cmdb.asset WHERE tenant_id=NEW.tenant_id AND ci_id=NEW.root_asset_id) THEN RAISE EXCEPTION 'hardware root must be an asset' USING ERRCODE='23514'; END IF;
 IF NEW.parent_ci_id<>NEW.root_asset_id AND NOT COALESCE((SELECT range_agg(tstzrange(p.valid_from,p.valid_to,'[)')) @> tstzrange(NEW.valid_from,NEW.valid_to,'[)') FROM cmdb.hardware_component_period p WHERE p.tenant_id=NEW.tenant_id AND p.ci_id=NEW.parent_ci_id AND p.root_asset_id=NEW.root_asset_id AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> NEW.recorded_from),false) THEN RAISE EXCEPTION 'component parent must belong to the same physical host' USING ERRCODE='23514'; END IF;
 IF NEW.model_revision_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM cmdb.model_revision WHERE model_revision_id=NEW.model_revision_id AND (tenant_id IS NULL OR tenant_id=NEW.tenant_id) AND state IN('published','deprecated')) THEN RAISE EXCEPTION 'model revision scope or state invalid' USING ERRCODE='23514'; END IF;
 IF EXISTS(WITH RECURSIVE ancestors(id,parent) AS(
 SELECT ci_id,parent_ci_id FROM cmdb.hardware_component_period WHERE tenant_id=NEW.tenant_id AND ci_id=NEW.parent_ci_id AND tstzrange(valid_from,valid_to,'[)') @> NEW.valid_from AND tstzrange(recorded_from,recorded_to,'[)') @> NEW.recorded_from
 UNION SELECT p.ci_id,p.parent_ci_id FROM cmdb.hardware_component_period p JOIN ancestors a ON p.ci_id=a.parent WHERE p.tenant_id=NEW.tenant_id AND tstzrange(p.valid_from,p.valid_to,'[)') @> NEW.valid_from AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> NEW.recorded_from)
 SELECT 1 FROM ancestors WHERE id=NEW.ci_id OR parent=NEW.ci_id) THEN RAISE EXCEPTION 'component containment cycle' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
-- +goose Down
DROP TABLE cmdb.component_installation,cmdb.hardware_slot;
DROP FUNCTION cmdb.check_installation_scope();
DROP TABLE cmdb.component_realization_period,cmdb.component_realization;
DROP FUNCTION cmdb.check_component_realization();
ALTER TABLE cmdb.expected_component DROP CONSTRAINT expected_component_scope;
