-- +goose Up
ALTER TABLE kickoff.candidate ADD COLUMN materialization_version integer NOT NULL DEFAULT 0;
-- Source-confirmed planned positions do not require a published rack template.
ALTER TABLE cmdb.rack_placement_period ALTER COLUMN rack_model_revision_id DROP NOT NULL;
ALTER TABLE cmdb.rack_placement_period ALTER COLUMN rack_height_u DROP NOT NULL;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cmdb.check_rack_placement() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE identity cmdb.rack_placement;capacity integer;height numeric;asset_model uuid;
BEGIN
 SELECT * INTO identity FROM cmdb.rack_placement WHERE tenant_id=NEW.tenant_id AND placement_id=NEW.placement_id;
 IF identity.rack_id<>NEW.rack_id OR identity.asset_id<>NEW.asset_id OR identity.fact_state<>NEW.fact_state THEN RAISE EXCEPTION 'placement identity mismatch' USING ERRCODE='23514';END IF;
 IF NOT EXISTS(SELECT 1 FROM cmdb.asset WHERE tenant_id=NEW.tenant_id AND ci_id=NEW.rack_id AND asset_type='rack') OR EXISTS(SELECT 1 FROM cmdb.asset WHERE tenant_id=NEW.tenant_id AND ci_id=NEW.asset_id AND asset_type='rack') THEN RAISE EXCEPTION 'placement requires a rack and a distinct mountable asset' USING ERRCODE='23514';END IF;
 -- 保留旧知识的截断副本沿用原来的精确型号，不用后来的绑定重新解释历史。
 IF EXISTS(SELECT 1 FROM cmdb.rack_placement_period prior WHERE prior.placement_id=NEW.placement_id AND prior.recorded_to=NEW.recorded_from AND NEW.valid_to IS NOT NULL AND NEW.valid_from=prior.valid_from AND (prior.valid_to IS NULL OR NEW.valid_to<=prior.valid_to) AND (to_jsonb(prior)-ARRAY['period_id','revision','valid_to','recorded_from','recorded_to','provenance'])=(to_jsonb(NEW)-ARRAY['period_id','revision','valid_to','recorded_from','recorded_to','provenance'])) THEN RETURN NEW;END IF;
 IF NEW.rack_model_revision_id IS NULL AND (NEW.fact_state<>'planned' OR NEW.rack_height_u IS NOT NULL) THEN RAISE EXCEPTION 'unknown rack geometry is allowed only for planned placement' USING ERRCODE='23514';END IF;
 SELECT i.rack_height_u INTO capacity FROM cmdb.infrastructure_profile i JOIN cmdb.model_revision m USING(model_revision_id) WHERE i.model_revision_id=NEW.rack_model_revision_id AND i.category='rack' AND m.state IN('published','deprecated') AND (m.tenant_id IS NULL OR m.tenant_id=NEW.tenant_id);
 IF NEW.rack_model_revision_id IS NOT NULL AND (capacity IS NULL OR capacity IS DISTINCT FROM NEW.rack_height_u) THEN RAISE EXCEPTION 'placement requires exact published rack geometry' USING ERRCODE='23514';END IF;
 IF NEW.rack_model_revision_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM cmdb.model_binding_period b WHERE b.tenant_id=NEW.tenant_id AND b.asset_id=NEW.rack_id AND b.model_revision_id=NEW.rack_model_revision_id AND tstzrange(b.valid_from,b.valid_to,'[)') @> NEW.valid_from AND tstzrange(b.recorded_from,b.recorded_to,'[)') @> NEW.recorded_from) THEN RAISE EXCEPTION 'rack geometry must match effective model binding' USING ERRCODE='23514';END IF;
 SELECT b.model_revision_id,m.u_height INTO asset_model,height FROM cmdb.model_binding_period b JOIN cmdb.model_revision m USING(model_revision_id) WHERE b.tenant_id=NEW.tenant_id AND b.asset_id=NEW.asset_id AND tstzrange(b.valid_from,b.valid_to,'[)') @> NEW.valid_from AND tstzrange(b.recorded_from,b.recorded_to,'[)') @> NEW.recorded_from;
 IF asset_model IS DISTINCT FROM NEW.asset_model_revision_id THEN RAISE EXCEPTION 'device model reference must match effective binding' USING ERRCODE='23514';END IF;
 IF height IS NOT NULL AND height<>NEW.u_height AND NEW.height_exception_reason IS NULL THEN RAISE EXCEPTION 'device height differs from model; explicit exception reason required' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd

-- +goose Down
-- Forward-only: restoring NOT NULL would discard valid source-backed planning facts.
