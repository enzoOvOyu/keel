-- +goose Up
CREATE TABLE cmdb.rack_placement (
 placement_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,rack_id uuid NOT NULL,asset_id uuid NOT NULL,
 fact_state text NOT NULL CHECK(fact_state IN('planned','observed')),revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),
 UNIQUE(tenant_id,placement_id),CHECK(rack_id<>asset_id),
 FOREIGN KEY(tenant_id,rack_id) REFERENCES cmdb.asset(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,asset_id) REFERENCES cmdb.asset(tenant_id,ci_id)
);
CREATE TABLE cmdb.rack_placement_period (
 period_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,placement_id uuid NOT NULL,rack_id uuid NOT NULL,asset_id uuid NOT NULL,
 fact_state text NOT NULL CHECK(fact_state IN('planned','observed')),revision bigint NOT NULL CHECK(revision>0),
 u_start numeric NOT NULL CHECK(u_start>=1 AND mod(u_start,0.5)=0),u_height numeric NOT NULL CHECK(u_height>0 AND mod(u_height,0.5)=0),
 mounting_face text NOT NULL CHECK(mounting_face IN('front','rear','both')),
 rack_model_revision_id uuid NOT NULL REFERENCES cmdb.model_revision,asset_model_revision_id uuid REFERENCES cmdb.model_revision,
 rack_height_u integer NOT NULL CHECK(rack_height_u>0),height_exception_reason text CHECK(height_exception_reason IS NULL OR btrim(height_exception_reason)<>''),
 valid_from timestamptz NOT NULL,valid_to timestamptz,recorded_from timestamptz NOT NULL,recorded_to timestamptz,
 provenance jsonb NOT NULL CHECK(jsonb_typeof(provenance)='array' AND jsonb_array_length(provenance)>0),
 FOREIGN KEY(tenant_id,placement_id) REFERENCES cmdb.rack_placement(tenant_id,placement_id),
 CHECK(valid_to IS NULL OR valid_to>valid_from),CHECK(recorded_to IS NULL OR recorded_to>recorded_from),
 CHECK(u_start+u_height<=rack_height_u+1),
 EXCLUDE USING gist(tenant_id WITH =,asset_id WITH =,fact_state WITH =,tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&),
 EXCLUDE USING gist(tenant_id WITH =,rack_id WITH =,fact_state WITH =,numrange(u_start,u_start+u_height,'[)') WITH &&,
 (int4range(CASE mounting_face WHEN 'rear' THEN 1 ELSE 0 END,CASE mounting_face WHEN 'front' THEN 1 ELSE 2 END,'[)')) WITH &&,
 tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&)
);
CREATE INDEX placement_rack_query ON cmdb.rack_placement_period(tenant_id,rack_id,placement_id);
CREATE INDEX placement_asset_query ON cmdb.rack_placement_period(tenant_id,asset_id,placement_id);
CREATE TRIGGER placement_period_immutable BEFORE UPDATE OR DELETE ON cmdb.rack_placement_period FOR EACH ROW EXECUTE FUNCTION cmdb.protect_binding_period();
-- +goose StatementBegin
CREATE FUNCTION cmdb.check_rack_placement() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE identity cmdb.rack_placement;capacity integer;height numeric;asset_model uuid;
BEGIN
 SELECT * INTO identity FROM cmdb.rack_placement WHERE tenant_id=NEW.tenant_id AND placement_id=NEW.placement_id;
 IF identity.rack_id<>NEW.rack_id OR identity.asset_id<>NEW.asset_id OR identity.fact_state<>NEW.fact_state THEN RAISE EXCEPTION 'placement identity mismatch' USING ERRCODE='23514';END IF;
 IF NOT EXISTS(SELECT 1 FROM cmdb.asset WHERE tenant_id=NEW.tenant_id AND ci_id=NEW.rack_id AND asset_type='rack') OR EXISTS(SELECT 1 FROM cmdb.asset WHERE tenant_id=NEW.tenant_id AND ci_id=NEW.asset_id AND asset_type='rack') THEN RAISE EXCEPTION 'placement requires a rack and a distinct mountable asset' USING ERRCODE='23514';END IF;
 -- 保留旧知识的截断副本沿用原来的精确型号，不用后来的绑定重新解释历史。
 IF EXISTS(SELECT 1 FROM cmdb.rack_placement_period prior WHERE prior.placement_id=NEW.placement_id AND prior.recorded_to=NEW.recorded_from AND NEW.valid_to IS NOT NULL AND NEW.valid_from=prior.valid_from AND (prior.valid_to IS NULL OR NEW.valid_to<=prior.valid_to) AND (to_jsonb(prior)-ARRAY['period_id','revision','valid_to','recorded_from','recorded_to','provenance'])=(to_jsonb(NEW)-ARRAY['period_id','revision','valid_to','recorded_from','recorded_to','provenance'])) THEN RETURN NEW;END IF;
 SELECT i.rack_height_u INTO capacity FROM cmdb.infrastructure_profile i JOIN cmdb.model_revision m USING(model_revision_id) WHERE i.model_revision_id=NEW.rack_model_revision_id AND i.category='rack' AND m.state IN('published','deprecated') AND (m.tenant_id IS NULL OR m.tenant_id=NEW.tenant_id);
 IF capacity IS NULL OR capacity<>NEW.rack_height_u THEN RAISE EXCEPTION 'placement requires exact published rack geometry' USING ERRCODE='23514';END IF;
 IF NOT EXISTS(SELECT 1 FROM cmdb.model_binding_period b WHERE b.tenant_id=NEW.tenant_id AND b.asset_id=NEW.rack_id AND b.model_revision_id=NEW.rack_model_revision_id AND tstzrange(b.valid_from,b.valid_to,'[)') @> NEW.valid_from AND tstzrange(b.recorded_from,b.recorded_to,'[)') @> NEW.recorded_from) THEN RAISE EXCEPTION 'rack geometry must match effective model binding' USING ERRCODE='23514';END IF;
 SELECT b.model_revision_id,m.u_height INTO asset_model,height FROM cmdb.model_binding_period b JOIN cmdb.model_revision m USING(model_revision_id) WHERE b.tenant_id=NEW.tenant_id AND b.asset_id=NEW.asset_id AND tstzrange(b.valid_from,b.valid_to,'[)') @> NEW.valid_from AND tstzrange(b.recorded_from,b.recorded_to,'[)') @> NEW.recorded_from;
 IF asset_model IS DISTINCT FROM NEW.asset_model_revision_id THEN RAISE EXCEPTION 'device model reference must match effective binding' USING ERRCODE='23514';END IF;
 IF height IS NOT NULL AND height<>NEW.u_height AND NEW.height_exception_reason IS NULL THEN RAISE EXCEPTION 'device height differs from model; explicit exception reason required' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER placement_guard BEFORE INSERT ON cmdb.rack_placement_period FOR EACH ROW EXECUTE FUNCTION cmdb.check_rack_placement();
-- +goose StatementBegin
CREATE FUNCTION cmdb.protect_placement_identity() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' OR (to_jsonb(OLD)-'revision') IS DISTINCT FROM (to_jsonb(NEW)-'revision') OR NEW.revision<>OLD.revision+1 THEN RAISE EXCEPTION 'placement identity is immutable';END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER placement_identity_guard BEFORE UPDATE OR DELETE ON cmdb.rack_placement FOR EACH ROW EXECUTE FUNCTION cmdb.protect_placement_identity();
-- +goose StatementBegin
CREATE FUNCTION cmdb.check_placement_model_change() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE capacity integer;height numeric;
BEGIN
 SELECT rack_height_u INTO capacity FROM cmdb.infrastructure_profile WHERE model_revision_id=NEW.model_revision_id;
 SELECT u_height INTO height FROM cmdb.model_revision WHERE model_revision_id=NEW.model_revision_id;
 IF EXISTS(SELECT 1 FROM cmdb.rack_placement_period p WHERE p.tenant_id=NEW.tenant_id AND tstzrange(p.valid_from,p.valid_to,'[)') && tstzrange(NEW.valid_from,NEW.valid_to,'[)') AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> NEW.recorded_from AND ((p.rack_id=NEW.asset_id AND (capacity IS NULL OR p.u_start+p.u_height>capacity+1)) OR (p.asset_id=NEW.asset_id AND height IS NOT NULL AND height<>p.u_height AND p.height_exception_reason IS NULL))) THEN RAISE EXCEPTION 'model change conflicts with placement; correct or end placement first' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER binding_placement_guard BEFORE INSERT ON cmdb.model_binding_period FOR EACH ROW EXECUTE FUNCTION cmdb.check_placement_model_change();
-- +goose Down
DROP TRIGGER binding_placement_guard ON cmdb.model_binding_period;
DROP TABLE cmdb.rack_placement_period,cmdb.rack_placement;
DROP FUNCTION cmdb.check_rack_placement(),cmdb.protect_placement_identity(),cmdb.check_placement_model_change();
