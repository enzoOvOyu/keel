-- +goose Up
CREATE TABLE cmdb.physical_connection (
 tenant_id uuid NOT NULL,ci_id uuid PRIMARY KEY,endpoint_a_id uuid NOT NULL,endpoint_b_id uuid NOT NULL,
 physical_port_a_id uuid NOT NULL,physical_port_b_id uuid NOT NULL,cable_id uuid,
 connection_kind text NOT NULL CHECK(connection_kind='physical'),
 technology text NOT NULL CHECK(technology IN('ethernet','infiniband')),
 UNIQUE(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,ci_id) REFERENCES cmdb.ci(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,endpoint_a_id) REFERENCES cmdb.termination_point(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,endpoint_b_id) REFERENCES cmdb.termination_point(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,physical_port_a_id) REFERENCES cmdb.termination_point(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,physical_port_b_id) REFERENCES cmdb.termination_point(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,cable_id) REFERENCES cmdb.asset(tenant_id,ci_id),
 CHECK(endpoint_a_id<>endpoint_b_id AND physical_port_a_id<>physical_port_b_id)
);
CREATE TABLE cmdb.connection_period (
 period_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,connection_id uuid NOT NULL,cable_id uuid,
 owner_asset_a_id uuid NOT NULL,owner_asset_b_id uuid NOT NULL,
 fact_state text NOT NULL CHECK(fact_state IN('planned','observed')),revision bigint NOT NULL CHECK(revision>0),
 valid_from timestamptz NOT NULL,valid_to timestamptz,recorded_from timestamptz NOT NULL,recorded_to timestamptz,
 provenance jsonb NOT NULL CHECK(jsonb_typeof(provenance)='array' AND jsonb_array_length(provenance)>0),
 UNIQUE(tenant_id,period_id),
 FOREIGN KEY(tenant_id,connection_id) REFERENCES cmdb.physical_connection(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,owner_asset_a_id) REFERENCES cmdb.asset(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,owner_asset_b_id) REFERENCES cmdb.asset(tenant_id,ci_id),
 CHECK(valid_to IS NULL OR valid_to>valid_from),CHECK(recorded_to IS NULL OR recorded_to>recorded_from),
 EXCLUDE USING gist(tenant_id WITH =,connection_id WITH =,tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&),
 EXCLUDE USING gist(tenant_id WITH =,cable_id WITH =,fact_state WITH =,tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&) WHERE(cable_id IS NOT NULL)
);
-- Point-to-point physical termination only; this is not a universal relationship cardinality rule.
CREATE TABLE cmdb.connection_port_occupancy (
 tenant_id uuid NOT NULL,period_id uuid NOT NULL,port_id uuid NOT NULL,
 fact_state text NOT NULL,valid_from timestamptz NOT NULL,valid_to timestamptz,recorded_from timestamptz NOT NULL,recorded_to timestamptz,
 PRIMARY KEY(period_id,port_id),
 FOREIGN KEY(tenant_id,period_id) REFERENCES cmdb.connection_period(tenant_id,period_id),
 FOREIGN KEY(tenant_id,port_id) REFERENCES cmdb.termination_point(tenant_id,ci_id),
 EXCLUDE USING gist(tenant_id WITH =,port_id WITH =,fact_state WITH =,tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&)
);
CREATE INDEX connection_owner_a ON cmdb.connection_period(tenant_id,owner_asset_a_id,connection_id);
CREATE INDEX connection_owner_b ON cmdb.connection_period(tenant_id,owner_asset_b_id,connection_id);
CREATE INDEX connection_endpoint_a ON cmdb.physical_connection(tenant_id,endpoint_a_id,ci_id);
CREATE INDEX connection_endpoint_b ON cmdb.physical_connection(tenant_id,endpoint_b_id,ci_id);
CREATE TRIGGER connection_identity_immutable BEFORE UPDATE OR DELETE ON cmdb.physical_connection FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
-- +goose StatementBegin
CREATE FUNCTION cmdb.check_connection_period() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE link cmdb.physical_connection;a cmdb.network_port_period;b cmdb.network_port_period;
BEGIN
 IF TG_OP='UPDATE' THEN
  IF OLD.recorded_to IS NOT NULL OR NEW.recorded_to IS NULL OR (to_jsonb(NEW)-'recorded_to') IS DISTINCT FROM (to_jsonb(OLD)-'recorded_to') THEN RAISE EXCEPTION 'only recorded range closure is allowed';END IF;
  UPDATE cmdb.connection_port_occupancy SET recorded_to=NEW.recorded_to WHERE period_id=NEW.period_id;
  RETURN NEW;
 END IF;
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'connection history is immutable';END IF;
 SELECT * INTO link FROM cmdb.physical_connection WHERE tenant_id=NEW.tenant_id AND ci_id=NEW.connection_id;
 IF link.cable_id IS DISTINCT FROM NEW.cable_id THEN RAISE EXCEPTION 'connection cable identity mismatch' USING ERRCODE='23514';END IF;
 SELECT * INTO a FROM cmdb.network_port_period WHERE tenant_id=NEW.tenant_id AND ci_id=link.physical_port_a_id AND tstzrange(valid_from,valid_to,'[)') @> NEW.valid_from AND tstzrange(recorded_from,recorded_to,'[)') @> NEW.recorded_from;
 SELECT * INTO b FROM cmdb.network_port_period WHERE tenant_id=NEW.tenant_id AND ci_id=link.physical_port_b_id AND tstzrange(valid_from,valid_to,'[)') @> NEW.valid_from AND tstzrange(recorded_from,recorded_to,'[)') @> NEW.recorded_from;
 IF a.ci_id IS NULL OR b.ci_id IS NULL OR a.owner_asset_id<>NEW.owner_asset_a_id OR b.owner_asset_id<>NEW.owner_asset_b_id OR a.port_kind NOT IN('ethernet','infiniband') OR a.port_kind<>b.port_kind OR a.port_kind<>link.technology OR (NEW.fact_state='observed' AND (a.fact_state<>'observed' OR b.fact_state<>'observed')) THEN RAISE EXCEPTION 'connection requires compatible evidenced physical endpoints' USING ERRCODE='23514';END IF;
 IF link.cable_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM cmdb.asset WHERE tenant_id=NEW.tenant_id AND ci_id=link.cable_id AND asset_type='cable') THEN RAISE EXCEPTION 'cable reference must be a cable asset' USING ERRCODE='23514';END IF;
 IF link.endpoint_a_id<>link.physical_port_a_id AND NOT EXISTS(SELECT 1 FROM cmdb.network_interface_period WHERE tenant_id=NEW.tenant_id AND ci_id=link.endpoint_a_id AND port_id=link.physical_port_a_id AND (NEW.fact_state<>'observed' OR fact_state='observed') AND tstzrange(valid_from,valid_to,'[)') @> NEW.valid_from AND tstzrange(recorded_from,recorded_to,'[)') @> NEW.recorded_from) THEN RAISE EXCEPTION 'interface A needs an explicit port mapping' USING ERRCODE='23514';END IF;
 IF link.endpoint_b_id<>link.physical_port_b_id AND NOT EXISTS(SELECT 1 FROM cmdb.network_interface_period WHERE tenant_id=NEW.tenant_id AND ci_id=link.endpoint_b_id AND port_id=link.physical_port_b_id AND (NEW.fact_state<>'observed' OR fact_state='observed') AND tstzrange(valid_from,valid_to,'[)') @> NEW.valid_from AND tstzrange(recorded_from,recorded_to,'[)') @> NEW.recorded_from) THEN RAISE EXCEPTION 'interface B needs an explicit port mapping' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER connection_period_guard BEFORE INSERT OR UPDATE OR DELETE ON cmdb.connection_period FOR EACH ROW EXECUTE FUNCTION cmdb.check_connection_period();
-- +goose StatementBegin
CREATE FUNCTION cmdb.occupy_connection_ports() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 INSERT INTO cmdb.connection_port_occupancy SELECT NEW.tenant_id,NEW.period_id,port,NEW.fact_state,NEW.valid_from,NEW.valid_to,NEW.recorded_from,NEW.recorded_to FROM cmdb.physical_connection c CROSS JOIN LATERAL (VALUES(c.physical_port_a_id),(c.physical_port_b_id)) AS endpoints(port) WHERE c.tenant_id=NEW.tenant_id AND c.ci_id=NEW.connection_id;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER connection_occupancy AFTER INSERT ON cmdb.connection_period FOR EACH ROW EXECUTE FUNCTION cmdb.occupy_connection_ports();
CREATE TRIGGER connection_occupancy_history BEFORE UPDATE OR DELETE ON cmdb.connection_port_occupancy FOR EACH ROW EXECUTE FUNCTION cmdb.protect_binding_period();
-- +goose StatementBegin
CREATE FUNCTION cmdb.check_endpoint_connection_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_TABLE_NAME='network_port_period' THEN
  IF EXISTS(SELECT 1 FROM cmdb.connection_port_occupancy o JOIN cmdb.connection_period p USING(tenant_id,period_id) JOIN cmdb.physical_connection c ON c.tenant_id=p.tenant_id AND c.ci_id=p.connection_id WHERE o.tenant_id=NEW.tenant_id AND o.port_id=NEW.ci_id AND c.technology<>NEW.port_kind AND tstzrange(o.valid_from,o.valid_to,'[)') && tstzrange(NEW.valid_from,NEW.valid_to,'[)') AND tstzrange(o.recorded_from,o.recorded_to,'[)') @> NEW.recorded_from) THEN RAISE EXCEPTION 'end affected connections before changing port technology' USING ERRCODE='23514';END IF;
 ELSE
  IF EXISTS(SELECT 1 FROM cmdb.physical_connection c JOIN cmdb.connection_period p ON p.tenant_id=c.tenant_id AND p.connection_id=c.ci_id WHERE c.tenant_id=NEW.tenant_id AND ((c.endpoint_a_id=NEW.ci_id AND c.physical_port_a_id IS DISTINCT FROM NEW.port_id) OR(c.endpoint_b_id=NEW.ci_id AND c.physical_port_b_id IS DISTINCT FROM NEW.port_id)) AND tstzrange(p.valid_from,p.valid_to,'[)') && tstzrange(NEW.valid_from,NEW.valid_to,'[)') AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> NEW.recorded_from) THEN RAISE EXCEPTION 'end affected connections before changing interface port mapping' USING ERRCODE='23514';END IF;
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER port_connection_guard BEFORE INSERT ON cmdb.network_port_period FOR EACH ROW EXECUTE FUNCTION cmdb.check_endpoint_connection_change();
CREATE TRIGGER interface_connection_guard BEFORE INSERT ON cmdb.network_interface_period FOR EACH ROW EXECUTE FUNCTION cmdb.check_endpoint_connection_change();
-- +goose Down
DROP TRIGGER port_connection_guard ON cmdb.network_port_period;
DROP TRIGGER interface_connection_guard ON cmdb.network_interface_period;
DROP FUNCTION cmdb.check_endpoint_connection_change();
DROP TABLE cmdb.connection_port_occupancy,cmdb.connection_period,cmdb.physical_connection;
DROP FUNCTION cmdb.occupy_connection_ports(),cmdb.check_connection_period();
