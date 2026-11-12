-- +goose Up
-- Incomplete source specifications are allowed only for planned, evidenced
-- connections. Identity, temporal occupancy and observed compatibility remain enforced.
ALTER TABLE cmdb.physical_connection DROP CONSTRAINT physical_connection_technology_check;
ALTER TABLE cmdb.physical_connection ADD CONSTRAINT physical_connection_technology_check CHECK(technology IN('ethernet','infiniband','unknown'));
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cmdb.check_connection_period() RETURNS trigger LANGUAGE plpgsql AS $$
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
 IF a.ci_id IS NULL OR b.ci_id IS NULL OR a.owner_asset_id<>NEW.owner_asset_a_id OR b.owner_asset_id<>NEW.owner_asset_b_id OR NOT (
   (link.technology IN('ethernet','infiniband') AND a.port_kind=b.port_kind AND a.port_kind=link.technology)
   OR (NEW.fact_state='planned' AND link.technology='unknown' AND a.port_kind IN('unknown','ethernet','infiniband') AND b.port_kind IN('unknown','ethernet','infiniband') AND (a.port_kind='unknown' OR b.port_kind='unknown' OR a.port_kind=b.port_kind))
 ) OR (NEW.fact_state='observed' AND (link.technology='unknown' OR a.fact_state<>'observed' OR b.fact_state<>'observed')) THEN RAISE EXCEPTION 'connection requires compatible evidenced physical endpoints' USING ERRCODE='23514';END IF;
 IF link.cable_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM cmdb.asset WHERE tenant_id=NEW.tenant_id AND ci_id=link.cable_id AND asset_type='cable') THEN RAISE EXCEPTION 'cable reference must be a cable asset' USING ERRCODE='23514';END IF;
 IF link.endpoint_a_id<>link.physical_port_a_id AND NOT EXISTS(SELECT 1 FROM cmdb.network_interface_period WHERE tenant_id=NEW.tenant_id AND ci_id=link.endpoint_a_id AND port_id=link.physical_port_a_id AND (NEW.fact_state<>'observed' OR fact_state='observed') AND tstzrange(valid_from,valid_to,'[)') @> NEW.valid_from AND tstzrange(recorded_from,recorded_to,'[)') @> NEW.recorded_from) THEN RAISE EXCEPTION 'interface A needs an explicit port mapping' USING ERRCODE='23514';END IF;
 IF link.endpoint_b_id<>link.physical_port_b_id AND NOT EXISTS(SELECT 1 FROM cmdb.network_interface_period WHERE tenant_id=NEW.tenant_id AND ci_id=link.endpoint_b_id AND port_id=link.physical_port_b_id AND (NEW.fact_state<>'observed' OR fact_state='observed') AND tstzrange(valid_from,valid_to,'[)') @> NEW.valid_from AND tstzrange(recorded_from,recorded_to,'[)') @> NEW.recorded_from) THEN RAISE EXCEPTION 'interface B needs an explicit port mapping' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cmdb.check_endpoint_connection_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_TABLE_NAME='network_port_period' THEN
  IF EXISTS(SELECT 1 FROM cmdb.connection_port_occupancy o JOIN cmdb.connection_period p USING(tenant_id,period_id) JOIN cmdb.physical_connection c ON c.tenant_id=p.tenant_id AND c.ci_id=p.connection_id WHERE o.tenant_id=NEW.tenant_id AND o.port_id=NEW.ci_id AND c.technology<>NEW.port_kind AND NOT (
 c.technology='unknown' AND p.fact_state='planned' AND NEW.port_kind IN('unknown','ethernet','infiniband')
 AND EXISTS(SELECT 1 FROM cmdb.network_port_period other WHERE other.tenant_id=NEW.tenant_id AND other.ci_id=CASE WHEN c.physical_port_a_id=NEW.ci_id THEN c.physical_port_b_id ELSE c.physical_port_a_id END AND (other.port_kind='unknown' OR NEW.port_kind='unknown' OR other.port_kind=NEW.port_kind) AND tstzrange(other.valid_from,other.valid_to,'[)') @> NEW.valid_from AND tstzrange(other.recorded_from,other.recorded_to,'[)') @> NEW.recorded_from)
 ) AND tstzrange(o.valid_from,o.valid_to,'[)') && tstzrange(NEW.valid_from,NEW.valid_to,'[)') AND tstzrange(o.recorded_from,o.recorded_to,'[)') @> NEW.recorded_from) THEN RAISE EXCEPTION 'end affected connections before changing port technology' USING ERRCODE='23514';END IF;
 ELSE
  IF EXISTS(SELECT 1 FROM cmdb.physical_connection c JOIN cmdb.connection_period p ON p.tenant_id=c.tenant_id AND p.connection_id=c.ci_id WHERE c.tenant_id=NEW.tenant_id AND ((c.endpoint_a_id=NEW.ci_id AND c.physical_port_a_id IS DISTINCT FROM NEW.port_id) OR(c.endpoint_b_id=NEW.ci_id AND c.physical_port_b_id IS DISTINCT FROM NEW.port_id)) AND tstzrange(p.valid_from,p.valid_to,'[)') && tstzrange(NEW.valid_from,NEW.valid_to,'[)') AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> NEW.recorded_from) THEN RAISE EXCEPTION 'end affected connections before changing interface port mapping' USING ERRCODE='23514';END IF;
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
-- +goose Down
-- Existing unknown planning facts must be explicitly resolved before downgrade.
ALTER TABLE cmdb.physical_connection DROP CONSTRAINT physical_connection_technology_check;
ALTER TABLE cmdb.physical_connection ADD CONSTRAINT physical_connection_technology_check CHECK(technology IN('ethernet','infiniband'));
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cmdb.check_connection_period() RETURNS trigger LANGUAGE plpgsql AS $$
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
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cmdb.check_endpoint_connection_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_TABLE_NAME='network_port_period' THEN
  IF EXISTS(SELECT 1 FROM cmdb.connection_port_occupancy o JOIN cmdb.connection_period p USING(tenant_id,period_id) JOIN cmdb.physical_connection c ON c.tenant_id=p.tenant_id AND c.ci_id=p.connection_id WHERE o.tenant_id=NEW.tenant_id AND o.port_id=NEW.ci_id AND c.technology<>NEW.port_kind AND tstzrange(o.valid_from,o.valid_to,'[)') && tstzrange(NEW.valid_from,NEW.valid_to,'[)') AND tstzrange(o.recorded_from,o.recorded_to,'[)') @> NEW.recorded_from) THEN RAISE EXCEPTION 'end affected connections before changing port technology' USING ERRCODE='23514';END IF;
 ELSE
  IF EXISTS(SELECT 1 FROM cmdb.physical_connection c JOIN cmdb.connection_period p ON p.tenant_id=c.tenant_id AND p.connection_id=c.ci_id WHERE c.tenant_id=NEW.tenant_id AND ((c.endpoint_a_id=NEW.ci_id AND c.physical_port_a_id IS DISTINCT FROM NEW.port_id) OR(c.endpoint_b_id=NEW.ci_id AND c.physical_port_b_id IS DISTINCT FROM NEW.port_id)) AND tstzrange(p.valid_from,p.valid_to,'[)') && tstzrange(NEW.valid_from,NEW.valid_to,'[)') AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> NEW.recorded_from) THEN RAISE EXCEPTION 'end affected connections before changing interface port mapping' USING ERRCODE='23514';END IF;
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
