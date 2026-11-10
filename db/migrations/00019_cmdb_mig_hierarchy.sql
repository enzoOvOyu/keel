-- +goose Up
ALTER TABLE cmdb.fact_observation ADD CONSTRAINT observation_tenant_identity UNIQUE(tenant_id,observation_id);
CREATE TABLE cmdb.mig_generation (
 tenant_id uuid NOT NULL,gpu_id uuid NOT NULL,generation text NOT NULL CHECK(length(trim(generation))>0),
 PRIMARY KEY(tenant_id,gpu_id,generation),FOREIGN KEY(tenant_id,gpu_id) REFERENCES cmdb.hardware_component(tenant_id,ci_id)
);
CREATE TABLE cmdb.mig_configuration_period (
 period_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,gpu_id uuid NOT NULL,generation text NOT NULL,
 valid_from timestamptz NOT NULL,valid_to timestamptz,recorded_from timestamptz NOT NULL,recorded_to timestamptz,
 FOREIGN KEY(tenant_id,gpu_id,generation) REFERENCES cmdb.mig_generation,
 CHECK(valid_to IS NULL OR valid_to>valid_from),CHECK(recorded_to IS NULL OR recorded_to>recorded_from),
 EXCLUDE USING gist(tenant_id WITH =,gpu_id WITH =,tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&)
);
CREATE TABLE cmdb.mig_resource (
 tenant_id uuid NOT NULL,ci_id uuid PRIMARY KEY,parent_gpu_ci_id uuid NOT NULL,parent_gi_ci_id uuid,
 entity_family text NOT NULL CHECK(entity_family IN('instance','compute_instance')),
 gi_id integer NOT NULL CHECK(gi_id>=0),compute_instance_id integer,generation text NOT NULL,profile text NOT NULL CHECK(length(trim(profile))>0),mig_uuid text CHECK(mig_uuid IS NULL OR length(trim(mig_uuid))>0),
 UNIQUE(tenant_id,ci_id),UNIQUE(tenant_id,ci_id,parent_gpu_ci_id,generation,gi_id),
 FOREIGN KEY(tenant_id,ci_id) REFERENCES cmdb.ci(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,parent_gpu_ci_id,generation) REFERENCES cmdb.mig_generation(tenant_id,gpu_id,generation),
 FOREIGN KEY(tenant_id,parent_gi_ci_id,parent_gpu_ci_id,generation,gi_id) REFERENCES cmdb.mig_resource(tenant_id,ci_id,parent_gpu_ci_id,generation,gi_id),
 CHECK((entity_family='instance' AND parent_gi_ci_id IS NULL AND compute_instance_id IS NULL) OR(entity_family='compute_instance' AND parent_gi_ci_id IS NOT NULL AND compute_instance_id IS NOT NULL AND compute_instance_id>=0)),CHECK(ci_id<>parent_gpu_ci_id AND ci_id IS DISTINCT FROM parent_gi_ci_id)
);
CREATE INDEX mig_resource_gpu ON cmdb.mig_resource(tenant_id,parent_gpu_ci_id,ci_id);
CREATE UNIQUE INDEX mig_gi_identity ON cmdb.mig_resource(tenant_id,parent_gpu_ci_id,generation,gi_id) WHERE entity_family='instance';
CREATE UNIQUE INDEX mig_ci_identity ON cmdb.mig_resource(tenant_id,parent_gpu_ci_id,generation,parent_gi_ci_id,compute_instance_id) WHERE entity_family='compute_instance';
CREATE UNIQUE INDEX mig_uuid_identity ON cmdb.mig_resource(tenant_id,parent_gpu_ci_id,generation,entity_family,mig_uuid) WHERE mig_uuid IS NOT NULL;
CREATE TABLE cmdb.mig_resource_period (
 period_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,ci_id uuid NOT NULL,
 valid_from timestamptz NOT NULL,valid_to timestamptz,recorded_from timestamptz NOT NULL,recorded_to timestamptz,
 provenance jsonb NOT NULL CHECK(jsonb_typeof(provenance)='array' AND jsonb_array_length(provenance)>0),
 FOREIGN KEY(tenant_id,ci_id) REFERENCES cmdb.mig_resource(tenant_id,ci_id),
 CHECK(valid_to IS NULL OR valid_to>valid_from),CHECK(recorded_to IS NULL OR recorded_to>recorded_from),
 EXCLUDE USING gist(tenant_id WITH =,ci_id WITH =,tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&)
);
CREATE TABLE cmdb.mig_review (
 observation_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,gpu_id uuid NOT NULL,generation text,
 decision text NOT NULL CHECK(decision IN('accepted','rejected')),reason text NOT NULL CHECK(length(trim(reason))>0),
 evidence_ref text NOT NULL,actor_id uuid NOT NULL REFERENCES iam.app_user,observed_at timestamptz NOT NULL,recorded_at timestamptz NOT NULL,gpu_revision bigint NOT NULL,
 FOREIGN KEY(tenant_id,observation_id) REFERENCES cmdb.fact_observation(tenant_id,observation_id),
 FOREIGN KEY(tenant_id,gpu_id) REFERENCES cmdb.hardware_component(tenant_id,ci_id)
);
CREATE INDEX mig_review_gpu ON cmdb.mig_review(tenant_id,gpu_id,observed_at DESC) WHERE decision='accepted';
CREATE TRIGGER mig_generation_immutable BEFORE UPDATE OR DELETE ON cmdb.mig_generation FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
CREATE TRIGGER mig_identity_immutable BEFORE UPDATE OR DELETE ON cmdb.mig_resource FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
CREATE TRIGGER mig_review_immutable BEFORE UPDATE OR DELETE ON cmdb.mig_review FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
CREATE TRIGGER mig_configuration_history BEFORE UPDATE OR DELETE ON cmdb.mig_configuration_period FOR EACH ROW EXECUTE FUNCTION cmdb.protect_binding_period();
CREATE TRIGGER mig_resource_history BEFORE UPDATE OR DELETE ON cmdb.mig_resource_period FOR EACH ROW EXECUTE FUNCTION cmdb.protect_binding_period();
-- +goose StatementBegin
CREATE FUNCTION cmdb.check_mig_resource() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM cmdb.ci WHERE tenant_id=NEW.tenant_id AND ci_id=NEW.ci_id AND ci_type='mig_resource') THEN RAISE EXCEPTION 'MIG must have a dynamic resource CI' USING ERRCODE='23514'; END IF;
 IF NOT EXISTS(SELECT 1 FROM cmdb.hardware_component WHERE tenant_id=NEW.tenant_id AND ci_id=NEW.parent_gpu_ci_id AND component_type='gpu') THEN RAISE EXCEPTION 'MIG parent must be a physical GPU' USING ERRCODE='23514'; END IF;
 IF NEW.entity_family='compute_instance' AND NOT EXISTS(SELECT 1 FROM cmdb.mig_resource WHERE tenant_id=NEW.tenant_id AND ci_id=NEW.parent_gi_ci_id AND entity_family='instance') THEN RAISE EXCEPTION 'compute instance parent must be a GI' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER mig_resource_scope BEFORE INSERT ON cmdb.mig_resource FOR EACH ROW EXECUTE FUNCTION cmdb.check_mig_resource();
-- +goose StatementBegin
CREATE FUNCTION cmdb.check_mig_period() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE resource cmdb.mig_resource;
BEGIN
 SELECT * INTO resource FROM cmdb.mig_resource WHERE tenant_id=NEW.tenant_id AND ci_id=NEW.ci_id;
 IF NOT EXISTS(SELECT 1 FROM cmdb.mig_configuration_period c WHERE c.tenant_id=NEW.tenant_id AND c.gpu_id=resource.parent_gpu_ci_id AND c.generation=resource.generation AND tstzrange(c.valid_from,c.valid_to,'[)') @> tstzrange(NEW.valid_from,NEW.valid_to,'[)') AND tstzrange(c.recorded_from,c.recorded_to,'[)') @> NEW.recorded_from) THEN RAISE EXCEPTION 'MIG resource outside configuration lifetime' USING ERRCODE='23514'; END IF;
 IF resource.parent_gi_ci_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM cmdb.mig_resource_period p WHERE p.tenant_id=NEW.tenant_id AND p.ci_id=resource.parent_gi_ci_id AND tstzrange(p.valid_from,p.valid_to,'[)') @> tstzrange(NEW.valid_from,NEW.valid_to,'[)') AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> NEW.recorded_from) THEN RAISE EXCEPTION 'MIG child outside GI lifetime' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER mig_period_scope BEFORE INSERT ON cmdb.mig_resource_period FOR EACH ROW EXECUTE FUNCTION cmdb.check_mig_period();
-- +goose StatementBegin
CREATE FUNCTION cmdb.check_mig_generation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM cmdb.hardware_component WHERE tenant_id=NEW.tenant_id AND ci_id=NEW.gpu_id AND component_type='gpu') THEN RAISE EXCEPTION 'MIG generation must belong to physical GPU' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER mig_generation_scope BEFORE INSERT ON cmdb.mig_generation FOR EACH ROW EXECUTE FUNCTION cmdb.check_mig_generation();
-- +goose Down
DROP TABLE cmdb.mig_review,cmdb.mig_resource_period,cmdb.mig_resource,cmdb.mig_configuration_period,cmdb.mig_generation;
DROP FUNCTION cmdb.check_mig_period(),cmdb.check_mig_resource(),cmdb.check_mig_generation();
ALTER TABLE cmdb.fact_observation DROP CONSTRAINT observation_tenant_identity;
