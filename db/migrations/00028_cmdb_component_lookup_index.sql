-- +goose Up
CREATE INDEX ci_display_name_search ON cmdb.ci USING gin(display_name gin_trgm_ops);
CREATE INDEX hardware_component_period_identity ON cmdb.hardware_component_period(tenant_id,ci_id);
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
 -- A root asset without a component identity cannot have a component ancestor chain.
 IF EXISTS(SELECT 1 FROM cmdb.hardware_component WHERE tenant_id=NEW.tenant_id AND ci_id=NEW.parent_ci_id) AND EXISTS(WITH RECURSIVE ancestors(id,parent) AS(
 SELECT ci_id,parent_ci_id FROM cmdb.hardware_component_period WHERE tenant_id=NEW.tenant_id AND ci_id=NEW.parent_ci_id AND tstzrange(valid_from,valid_to,'[)') @> NEW.valid_from AND tstzrange(recorded_from,recorded_to,'[)') @> NEW.recorded_from
 UNION SELECT p.ci_id,p.parent_ci_id FROM cmdb.hardware_component_period p JOIN ancestors a ON p.ci_id=a.parent WHERE p.tenant_id=NEW.tenant_id AND tstzrange(p.valid_from,p.valid_to,'[)') @> NEW.valid_from AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> NEW.recorded_from)
 SELECT 1 FROM ancestors WHERE id=NEW.ci_id OR parent=NEW.ci_id) THEN RAISE EXCEPTION 'component containment cycle' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
-- +goose Down
DROP INDEX cmdb.ci_display_name_search;
DROP INDEX cmdb.hardware_component_period_identity;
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
