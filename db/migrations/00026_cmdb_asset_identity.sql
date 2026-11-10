-- +goose Up
-- 设备身份仍使用唯一的 external_ref；制造商是序列号作用域，不替代来源 provider。
ALTER TABLE cmdb.external_ref ADD COLUMN manufacturer_id uuid REFERENCES cmdb.manufacturer;
-- +goose StatementBegin
DO $$ DECLARE c record; BEGIN
 FOR c IN SELECT conname FROM pg_constraint WHERE conrelid='cmdb.external_ref'::regclass AND contype='x' AND pg_get_constraintdef(oid) LIKE '%provider%' LOOP
 EXECUTE format('ALTER TABLE cmdb.external_ref DROP CONSTRAINT %I',c.conname);
 END LOOP;
END $$;
-- +goose StatementEnd
ALTER TABLE cmdb.external_ref ADD CONSTRAINT external_ref_scoped_identity
 EXCLUDE USING gist(tenant_id WITH =,provider WITH =,(coalesce(provider_instance,'')) WITH =,
 entity_family WITH =,identifier_type WITH =,normalized_value WITH =,
 (coalesce(manufacturer_id,'00000000-0000-0000-0000-000000000000'::uuid)) WITH =,
 (coalesce(scope_ci_id,'00000000-0000-0000-0000-000000000000'::uuid)) WITH =,
 (coalesce(parent_external_ref_id,'00000000-0000-0000-0000-000000000000'::uuid)) WITH =,
 (coalesce(generation,'')) WITH =,tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&);
ALTER TABLE cmdb.external_ref ADD CONSTRAINT asset_serial_scope_exclusion
 EXCLUDE USING gist(tenant_id WITH =,manufacturer_id WITH =,entity_family WITH =,identifier_type WITH =,normalized_value WITH =,ci_id WITH <>,tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&)
 WHERE(manufacturer_id IS NOT NULL AND identifier_type IN('serial_number','service_tag'));
ALTER TABLE cmdb.external_ref ADD CONSTRAINT asset_serial_single_value
 EXCLUDE USING gist(tenant_id WITH =,ci_id WITH =,identifier_type WITH =,normalized_value WITH <>,tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&)
 WHERE(manufacturer_id IS NOT NULL AND identifier_type IN('serial_number','service_tag'));
ALTER TABLE cmdb.external_ref ADD CONSTRAINT asset_serial_single_manufacturer
 EXCLUDE USING gist(tenant_id WITH =,ci_id WITH =,identifier_type WITH =,manufacturer_id WITH <>,tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&)
 WHERE(manufacturer_id IS NOT NULL AND identifier_type IN('serial_number','service_tag'));
-- +goose StatementBegin
CREATE FUNCTION cmdb.check_asset_serial_scope() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE kind text;
BEGIN
 SELECT asset_type INTO kind FROM cmdb.asset WHERE tenant_id=NEW.tenant_id AND ci_id=NEW.ci_id;
 IF kind IS NOT NULL AND NEW.identifier_type IN('serial_number','service_tag') THEN
  IF NEW.manufacturer_id IS NULL OR NEW.entity_family<>kind OR NEW.scope_ci_id IS NOT NULL OR NEW.generation IS NOT NULL OR NEW.parent_external_ref_id IS NOT NULL THEN
   RAISE EXCEPTION 'asset serial requires manufacturer and device category scope' USING ERRCODE='23514';
  END IF;
 ELSIF NEW.manufacturer_id IS NOT NULL THEN
  RAISE EXCEPTION 'manufacturer serial scope is only applicable to asset serial aliases' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER asset_serial_scope BEFORE INSERT ON cmdb.external_ref FOR EACH ROW EXECUTE FUNCTION cmdb.check_asset_serial_scope();
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cmdb.check_identity_candidate() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM cmdb.fact_observation o WHERE o.observation_id=NEW.candidate_id AND o.tenant_id=NEW.tenant_id AND o.ci_id=NEW.proposed_ci_id AND o.status='candidate' AND o.value_state='VALUE' AND (
 (o.field_path='hardware.inventory' AND o.assertion->'value'->>'parent_ci_id'=NEW.parent_ci_id::text AND jsonb_array_length(o.assertion->'value'->'external_refs')>0)
 OR (o.field_path='identity.external_ref' AND NEW.parent_ci_id=o.ci_id AND EXISTS(SELECT 1 FROM cmdb.asset a WHERE a.tenant_id=o.tenant_id AND a.ci_id=o.ci_id)))) THEN
 RAISE EXCEPTION 'candidate must reference eligible scoped identity evidence' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cmdb.check_identity_decision() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM cmdb.fact_observation o WHERE o.observation_id=NEW.observation_id AND o.tenant_id=NEW.tenant_id AND o.status='candidate' AND o.value_state='VALUE' AND (
 o.field_path='hardware.inventory' OR (o.field_path='identity.external_ref' AND (NEW.decision='reject_candidate' OR (NEW.decision='same_ci' AND NEW.target_ci_id=o.ci_id))))) THEN
 RAISE EXCEPTION 'decision must reference eligible identity evidence; asset aliases never merge or create CIs' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
INSERT INTO cmdb.identity_candidate(candidate_id,tenant_id,proposed_ci_id,parent_ci_id)
 SELECT o.observation_id,o.tenant_id,o.ci_id,o.ci_id FROM cmdb.fact_observation o JOIN cmdb.asset a USING(tenant_id,ci_id)
 WHERE o.field_path='identity.external_ref' AND o.value_state='VALUE' AND o.status='candidate';
-- +goose Down
-- 领域事实不作破坏性回切。
DO $$ BEGIN RAISE EXCEPTION 'Asset identity facts require a forward schema change'; END $$;
