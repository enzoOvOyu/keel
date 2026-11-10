-- +goose Up
CREATE TABLE cmdb.termination_point (
 tenant_id uuid NOT NULL,ci_id uuid PRIMARY KEY,asset_id uuid,component_id uuid,
 CHECK(num_nonnulls(asset_id,component_id)=1),
 endpoint_kind text NOT NULL CHECK(endpoint_kind IN('interface','port')),
 parent_relation_id uuid NOT NULL DEFAULT gen_random_uuid(),
 ib_port_guid text CHECK(ib_port_guid IS NULL OR (endpoint_kind='port' AND ib_port_guid ~ '^[0-9a-f]{16}$')),
 UNIQUE(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,ci_id) REFERENCES cmdb.ci(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,asset_id) REFERENCES cmdb.asset(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,component_id) REFERENCES cmdb.hardware_component(tenant_id,ci_id)
);
CREATE UNIQUE INDEX ib_port_identity ON cmdb.termination_point(tenant_id,ib_port_guid) WHERE ib_port_guid IS NOT NULL;
CREATE INDEX termination_point_owner ON cmdb.termination_point(tenant_id,asset_id,component_id,endpoint_kind,ci_id);
CREATE TABLE cmdb.network_port_period (
 period_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,ci_id uuid NOT NULL,owner_asset_id uuid NOT NULL,component_id uuid,
 name text NOT NULL CHECK(length(trim(name))>0),port_kind text NOT NULL CHECK(length(trim(port_kind))>0),
 ib_port_guid text,
 supported_speed_bps bigint[] NOT NULL CHECK(0<=ALL(supported_speed_bps)),configured_speed_bps bigint CHECK(configured_speed_bps>=0),oper_speed_bps bigint CHECK(oper_speed_bps>=0),
 fact_state text NOT NULL CHECK(fact_state IN('planned','observed')),revision bigint NOT NULL CHECK(revision>0),
 valid_from timestamptz NOT NULL,valid_to timestamptz,recorded_from timestamptz NOT NULL,recorded_to timestamptz,
 provenance jsonb NOT NULL CHECK(jsonb_typeof(provenance)='array' AND jsonb_array_length(provenance)>0),
 FOREIGN KEY(tenant_id,ci_id) REFERENCES cmdb.termination_point(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,owner_asset_id) REFERENCES cmdb.asset(tenant_id,ci_id),
 CHECK(valid_to IS NULL OR valid_to>valid_from),CHECK(recorded_to IS NULL OR recorded_to>recorded_from),
 EXCLUDE USING gist(tenant_id WITH =,ci_id WITH =,tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&),
 EXCLUDE USING gist(tenant_id WITH =,owner_asset_id WITH =,(coalesce(component_id,'00000000-0000-0000-0000-000000000000'::uuid)) WITH =,name WITH =,tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&)
);
CREATE TABLE cmdb.network_interface_period (
 period_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,ci_id uuid NOT NULL,owner_asset_id uuid NOT NULL,component_id uuid,
 name text NOT NULL CHECK(length(trim(name))>0),interface_kind text NOT NULL CHECK(length(trim(interface_kind))>0),network_purpose text NOT NULL CHECK(length(trim(network_purpose))>0),
 mac_address macaddr,port_id uuid,
 fact_state text NOT NULL CHECK(fact_state IN('planned','observed')),revision bigint NOT NULL CHECK(revision>0),
 valid_from timestamptz NOT NULL,valid_to timestamptz,recorded_from timestamptz NOT NULL,recorded_to timestamptz,
 provenance jsonb NOT NULL CHECK(jsonb_typeof(provenance)='array' AND jsonb_array_length(provenance)>0),
 FOREIGN KEY(tenant_id,ci_id) REFERENCES cmdb.termination_point(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,owner_asset_id) REFERENCES cmdb.asset(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,port_id) REFERENCES cmdb.termination_point(tenant_id,ci_id),
 CHECK(valid_to IS NULL OR valid_to>valid_from),CHECK(recorded_to IS NULL OR recorded_to>recorded_from),
 EXCLUDE USING gist(tenant_id WITH =,ci_id WITH =,tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&),
 EXCLUDE USING gist(tenant_id WITH =,owner_asset_id WITH =,(coalesce(component_id,'00000000-0000-0000-0000-000000000000'::uuid)) WITH =,name WITH =,tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&)
);
-- +goose StatementBegin
CREATE FUNCTION cmdb.protect_endpoint_identity() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='UPDATE' AND OLD.ib_port_guid IS NULL AND NEW.ib_port_guid IS NOT NULL AND (to_jsonb(OLD)-'ib_port_guid')=(to_jsonb(NEW)-'ib_port_guid') THEN RETURN NEW;END IF;
 RAISE EXCEPTION 'endpoint identity is immutable; only evidenced unknown GUID enrichment is allowed' USING ERRCODE='23514';
END $$;
-- +goose StatementEnd
CREATE TRIGGER termination_point_immutable BEFORE UPDATE OR DELETE ON cmdb.termination_point FOR EACH ROW EXECUTE FUNCTION cmdb.protect_endpoint_identity();
CREATE TRIGGER port_history BEFORE UPDATE OR DELETE ON cmdb.network_port_period FOR EACH ROW EXECUTE FUNCTION cmdb.protect_binding_period();
CREATE TRIGGER interface_history BEFORE UPDATE OR DELETE ON cmdb.network_interface_period FOR EACH ROW EXECUTE FUNCTION cmdb.protect_binding_period();
-- +goose StatementBegin
CREATE FUNCTION cmdb.check_endpoint_period() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE endpoint cmdb.termination_point;port cmdb.termination_point;expected_kind text;
BEGIN
 expected_kind:=CASE WHEN TG_TABLE_NAME='network_port_period' THEN 'port' ELSE 'interface' END;
 SELECT * INTO endpoint FROM cmdb.termination_point WHERE tenant_id=NEW.tenant_id AND ci_id=NEW.ci_id;
 IF endpoint.endpoint_kind<>expected_kind OR (endpoint.asset_id IS NOT NULL AND endpoint.asset_id<>NEW.owner_asset_id) OR endpoint.component_id IS DISTINCT FROM NEW.component_id OR NOT EXISTS(SELECT 1 FROM cmdb.ci WHERE tenant_id=NEW.tenant_id AND ci_id=NEW.ci_id AND ci_type=expected_kind) THEN RAISE EXCEPTION 'endpoint kind or component mismatch' USING ERRCODE='23514'; END IF;
 IF NEW.component_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM cmdb.hardware_component_period h JOIN cmdb.hardware_component c USING(tenant_id,ci_id) WHERE h.tenant_id=NEW.tenant_id AND h.ci_id=NEW.component_id AND h.root_asset_id=NEW.owner_asset_id AND c.component_type IN('nic','hca','dpu','board','tray_module','other') AND tstzrange(h.valid_from,h.valid_to,'[)') @> NEW.valid_from AND tstzrange(h.recorded_from,h.recorded_to,'[)') @> NEW.recorded_from) THEN RAISE EXCEPTION 'endpoint component must be an evidenced network component in this asset' USING ERRCODE='23514'; END IF;
 IF TG_TABLE_NAME='network_port_period' THEN
  IF NEW.ib_port_guid IS NOT NULL AND (NEW.ib_port_guid IS DISTINCT FROM endpoint.ib_port_guid OR NEW.port_kind<>'infiniband' OR NEW.fact_state<>'observed') THEN RAISE EXCEPTION 'IB Port GUID requires observed InfiniBand port' USING ERRCODE='23514'; END IF;
 ELSE
  IF NEW.port_id IS NOT NULL THEN
   SELECT * INTO port FROM cmdb.termination_point WHERE tenant_id=NEW.tenant_id AND ci_id=NEW.port_id;
   IF port.endpoint_kind<>'port' OR port.component_id IS DISTINCT FROM NEW.component_id OR NOT EXISTS(SELECT 1 FROM cmdb.network_port_period p WHERE p.tenant_id=NEW.tenant_id AND p.ci_id=NEW.port_id AND p.owner_asset_id=NEW.owner_asset_id AND p.fact_state=NEW.fact_state AND tstzrange(p.valid_from,p.valid_to,'[)') @> NEW.valid_from AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> NEW.recorded_from) THEN RAISE EXCEPTION 'interface mapping requires a matching port, component and fact layer' USING ERRCODE='23514'; END IF;
  END IF;
  IF NEW.mac_address IS NOT NULL AND NEW.fact_state<>'observed' THEN RAISE EXCEPTION 'planned interface cannot claim observed MAC identity' USING ERRCODE='23514'; END IF;
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER port_scope BEFORE INSERT ON cmdb.network_port_period FOR EACH ROW EXECUTE FUNCTION cmdb.check_endpoint_period();
CREATE TRIGGER interface_scope BEFORE INSERT ON cmdb.network_interface_period FOR EACH ROW EXECUTE FUNCTION cmdb.check_endpoint_period();
-- +goose Down
DROP TABLE cmdb.network_interface_period,cmdb.network_port_period,cmdb.termination_point;
DROP FUNCTION cmdb.check_endpoint_period(),cmdb.protect_endpoint_identity();
