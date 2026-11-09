-- +goose Up
-- Trusted adapter registration, never inferred from a caller's source_system.
CREATE TABLE cmdb.observation_producer (
 producer_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,actor_id uuid NOT NULL REFERENCES iam.app_user,
 project_id uuid NOT NULL,deployment_id uuid,source_system text NOT NULL,
 collector_id text NOT NULL CHECK(btrim(collector_id)<>''),field_paths text[] NOT NULL CHECK(cardinality(field_paths)>0),
 approved_evidence_refs text[] NOT NULL DEFAULT '{}',enabled boolean NOT NULL DEFAULT true,
 created_at timestamptz NOT NULL DEFAULT now(),
 CHECK(source_system IN('fabric','provision','redfish','dcgm','nvml','lldp','manual','kubernetes','slurm')),
 UNIQUE NULLS NOT DISTINCT(tenant_id,actor_id,project_id,deployment_id,source_system,collector_id),
 UNIQUE(tenant_id,producer_id),
 FOREIGN KEY(tenant_id,project_id) REFERENCES project.project(tenant_id,project_id),
 FOREIGN KEY(project_id,deployment_id) REFERENCES project.deployment(project_id,deployment_id)
);
-- +goose StatementBegin
CREATE FUNCTION cmdb.protect_observation_producer() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF to_jsonb(NEW)-'enabled' IS DISTINCT FROM to_jsonb(OLD)-'enabled' THEN RAISE EXCEPTION 'Producer identity and granted scope are immutable'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER observation_producer_identity BEFORE UPDATE ON cmdb.observation_producer FOR EACH ROW EXECUTE FUNCTION cmdb.protect_observation_producer();
CREATE TABLE cmdb.observation_batch (
 batch_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,producer_id uuid NOT NULL,
 source_revision_id text NOT NULL,source_sequence text,source_object_id text,
 request_hash bytea NOT NULL,response jsonb NOT NULL,
 collector_version text NOT NULL,observed_at timestamptz NOT NULL,received_at timestamptz NOT NULL DEFAULT now(),
 payload_hash text NOT NULL CHECK(payload_hash ~ '^[a-f0-9]{64}$'),schema_version text NOT NULL CHECK(schema_version='cmdb.observation.v1'),
 evidence_ref text NOT NULL,authority_policy_revision uuid NOT NULL REFERENCES cmdb.field_authority_policy,
 UNIQUE(tenant_id,batch_id),FOREIGN KEY(tenant_id,producer_id) REFERENCES cmdb.observation_producer(tenant_id,producer_id)
);
-- Assertion JSON is immutable evidence, not an EAV current-value store. Proposed CI may not yet exist.
CREATE TABLE cmdb.fact_observation (
 observation_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,batch_id uuid NOT NULL,item_id text NOT NULL,
 ci_id uuid NOT NULL,field_path text NOT NULL,value_state text NOT NULL,fact_state text NOT NULL CHECK(fact_state IN('observed','verified')),
 assertion jsonb NOT NULL CHECK(jsonb_typeof(assertion)='object'),observed_at timestamptz NOT NULL,received_at timestamptz NOT NULL DEFAULT now(),
 status text NOT NULL CHECK(status IN('candidate','historical','rejected','conflict')),error_code text,
 UNIQUE(batch_id,item_id),FOREIGN KEY(tenant_id,batch_id) REFERENCES cmdb.observation_batch(tenant_id,batch_id)
);
CREATE TABLE cmdb.observation_source_conflict (
 conflict_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,original_batch_id uuid NOT NULL,conflicting_batch_id uuid NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(tenant_id,original_batch_id) REFERENCES cmdb.observation_batch(tenant_id,batch_id),
 FOREIGN KEY(tenant_id,conflicting_batch_id) REFERENCES cmdb.observation_batch(tenant_id,batch_id)
);
CREATE TRIGGER observation_conflict_immutable BEFORE UPDATE OR DELETE ON cmdb.observation_source_conflict FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
CREATE INDEX observation_ci_history ON cmdb.fact_observation(tenant_id,ci_id,field_path,observed_at);
CREATE INDEX observation_producer_history ON cmdb.observation_batch(producer_id,source_revision_id,source_sequence);
CREATE TRIGGER observation_batch_immutable BEFORE UPDATE OR DELETE ON cmdb.observation_batch FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
CREATE TRIGGER fact_observation_immutable BEFORE UPDATE OR DELETE ON cmdb.fact_observation FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN IF EXISTS(SELECT 1 FROM cmdb.observation_batch) THEN RAISE EXCEPTION 'Observation history must be retained'; END IF; END $$;
-- +goose StatementEnd
DROP TABLE cmdb.observation_source_conflict,cmdb.fact_observation,cmdb.observation_batch,cmdb.observation_producer;

DROP FUNCTION cmdb.protect_observation_producer();
