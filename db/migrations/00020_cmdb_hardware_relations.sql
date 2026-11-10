-- +goose Up
CREATE TABLE cmdb.hardware_relation (
 tenant_id uuid NOT NULL,relationship_id uuid PRIMARY KEY,
 from_ci_id uuid NOT NULL,to_ci_id uuid NOT NULL,
 relation_type text NOT NULL CHECK(relation_type IN('pcie_parent','nvlink_connected_to')),
 UNIQUE(tenant_id,relationship_id,from_ci_id,to_ci_id,relation_type),
 UNIQUE(tenant_id,from_ci_id,to_ci_id,relation_type),
 FOREIGN KEY(tenant_id,from_ci_id) REFERENCES cmdb.hardware_component(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,to_ci_id) REFERENCES cmdb.hardware_component(tenant_id,ci_id),
 CHECK(from_ci_id<>to_ci_id),CHECK(relation_type<>'nvlink_connected_to' OR from_ci_id<to_ci_id)
);
CREATE TABLE cmdb.hardware_relation_period (
 period_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,relationship_id uuid NOT NULL,
 from_ci_id uuid NOT NULL,to_ci_id uuid NOT NULL,relation_type text NOT NULL,
 direction text NOT NULL,technology text NOT NULL,bandwidth_bps bigint CHECK(bandwidth_bps>=0),
 fact_state text NOT NULL CHECK(fact_state='observed'),
 valid_from timestamptz NOT NULL,valid_to timestamptz,recorded_from timestamptz NOT NULL,recorded_to timestamptz,
 observed_at timestamptz NOT NULL,observation_id uuid NOT NULL,
 provenance jsonb NOT NULL CHECK(jsonb_typeof(provenance)='array' AND jsonb_array_length(provenance)>0),
 FOREIGN KEY(tenant_id,relationship_id,from_ci_id,to_ci_id,relation_type) REFERENCES cmdb.hardware_relation(tenant_id,relationship_id,from_ci_id,to_ci_id,relation_type),
 FOREIGN KEY(tenant_id,observation_id) REFERENCES cmdb.fact_observation(tenant_id,observation_id),
 CHECK(valid_to IS NULL OR valid_to>valid_from),CHECK(recorded_to IS NULL OR recorded_to>recorded_from),
 CHECK(valid_from<=observed_at AND (valid_to IS NULL OR valid_to<=observed_at)),
 CHECK((relation_type='pcie_parent' AND technology='pcie' AND direction='directed') OR (relation_type='nvlink_connected_to' AND technology='nvlink' AND direction='bidirectional')),
 EXCLUDE USING gist(tenant_id WITH =,relationship_id WITH =,tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&),
 EXCLUDE USING gist(tenant_id WITH =,from_ci_id WITH =,tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&) WHERE(relation_type='pcie_parent')
);
CREATE INDEX hardware_relation_from ON cmdb.hardware_relation_period(tenant_id,from_ci_id,relationship_id);
CREATE INDEX hardware_relation_to ON cmdb.hardware_relation_period(tenant_id,to_ci_id,relationship_id);
CREATE TABLE cmdb.relation_review (
 tenant_id uuid NOT NULL,observation_id uuid PRIMARY KEY,ci_id uuid NOT NULL,
 decision text NOT NULL CHECK(decision IN('accepted','rejected')),
 reason text NOT NULL CHECK(length(trim(reason))>0),evidence_ref text NOT NULL,
 actor_id uuid NOT NULL REFERENCES iam.app_user,observed_at timestamptz NOT NULL,recorded_at timestamptz NOT NULL,ci_revision bigint NOT NULL,
 FOREIGN KEY(tenant_id,observation_id) REFERENCES cmdb.fact_observation(tenant_id,observation_id),
 FOREIGN KEY(tenant_id,ci_id) REFERENCES cmdb.hardware_component(tenant_id,ci_id)
);
CREATE TRIGGER hardware_relation_identity BEFORE UPDATE OR DELETE ON cmdb.hardware_relation FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
CREATE TRIGGER hardware_relation_history BEFORE UPDATE OR DELETE ON cmdb.hardware_relation_period FOR EACH ROW EXECUTE FUNCTION cmdb.protect_binding_period();
CREATE TRIGGER relation_review_immutable BEFORE UPDATE OR DELETE ON cmdb.relation_review FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
-- +goose StatementBegin
CREATE FUNCTION cmdb.check_hardware_relation() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE a text;b text;root_a uuid;root_b uuid;invalid_path boolean;
BEGIN
 -- 同租户图写事务串行化，阻止并发插入各自看不到的 PCIe 环。
 PERFORM pg_advisory_xact_lock(hashtextextended(NEW.tenant_id::text||':hardware-relations',0));
 SELECT component_type INTO a FROM cmdb.hardware_component WHERE tenant_id=NEW.tenant_id AND ci_id=NEW.from_ci_id;
 SELECT component_type INTO b FROM cmdb.hardware_component WHERE tenant_id=NEW.tenant_id AND ci_id=NEW.to_ci_id;
 IF NEW.relation_type='nvlink_connected_to' AND (a NOT IN('gpu','nvswitch') OR b NOT IN('gpu','nvswitch')) THEN RAISE EXCEPTION 'NVLink endpoints must be physical GPU/NVSwitch' USING ERRCODE='23514'; END IF;
 SELECT root_asset_id INTO root_a FROM cmdb.hardware_component_period WHERE tenant_id=NEW.tenant_id AND ci_id=NEW.from_ci_id AND tstzrange(valid_from,valid_to,'[)') @> NEW.valid_from AND tstzrange(recorded_from,recorded_to,'[)') @> NEW.recorded_from;
 SELECT root_asset_id INTO root_b FROM cmdb.hardware_component_period WHERE tenant_id=NEW.tenant_id AND ci_id=NEW.to_ci_id AND tstzrange(valid_from,valid_to,'[)') @> NEW.valid_from AND tstzrange(recorded_from,recorded_to,'[)') @> NEW.recorded_from;
 IF root_a IS NULL OR root_b IS NULL THEN RAISE EXCEPTION 'relation requires evidenced physical endpoints' USING ERRCODE='23514'; END IF;
 IF NEW.relation_type='pcie_parent' THEN
  IF root_a<>root_b THEN RAISE EXCEPTION 'PCIe endpoints must share a physical host' USING ERRCODE='23514'; END IF;
  WITH RECURSIVE path(id,valid,known,visited) AS (
   SELECT NEW.to_ci_id,tstzrange(NEW.valid_from,NEW.valid_to,'[)'),tstzrange(NEW.recorded_from,NEW.recorded_to,'[)'),ARRAY[NEW.to_ci_id]
   UNION ALL
   SELECT p.to_ci_id,x.valid*tstzrange(p.valid_from,p.valid_to,'[)'),x.known*tstzrange(p.recorded_from,p.recorded_to,'[)'),x.visited||p.to_ci_id
   FROM path x JOIN cmdb.hardware_relation_period p ON p.tenant_id=NEW.tenant_id AND p.from_ci_id=x.id AND p.relation_type='pcie_parent'
   WHERE x.valid && tstzrange(p.valid_from,p.valid_to,'[)') AND x.known && tstzrange(p.recorded_from,p.recorded_to,'[)') AND cardinality(x.visited)<64 AND NOT p.to_ci_id=ANY(x.visited)
  ) SELECT EXISTS(SELECT 1 FROM path WHERE id=NEW.from_ci_id OR cardinality(visited)=64) INTO invalid_path;
  IF invalid_path THEN RAISE EXCEPTION 'PCIe cycle or path depth exceeded' USING ERRCODE='23514'; END IF;
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER hardware_relation_guard BEFORE INSERT ON cmdb.hardware_relation_period FOR EACH ROW EXECUTE FUNCTION cmdb.check_hardware_relation();
-- +goose Down
DROP TABLE cmdb.relation_review,cmdb.hardware_relation_period,cmdb.hardware_relation;
DROP FUNCTION cmdb.check_hardware_relation();
