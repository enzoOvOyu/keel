-- +goose Up
-- A stable port can have overlapping planning and observed periods. Select the
-- connection fact layer explicitly before checking endpoint and media identity.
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
 WITH endpoint_versions AS MATERIALIZED (
  SELECT * FROM cmdb.network_port_period WHERE tenant_id=NEW.tenant_id AND ci_id=link.physical_port_a_id
 )
 SELECT * INTO a FROM endpoint_versions
 WHERE fact_state=NEW.fact_state
   AND tstzrange(valid_from,valid_to,'[)') @> NEW.valid_from
   AND tstzrange(recorded_from,recorded_to,'[)') @> NEW.recorded_from;
 WITH endpoint_versions AS MATERIALIZED (
  SELECT * FROM cmdb.network_port_period WHERE tenant_id=NEW.tenant_id AND ci_id=link.physical_port_b_id
 )
 SELECT * INTO b FROM endpoint_versions
 WHERE fact_state=NEW.fact_state
   AND tstzrange(valid_from,valid_to,'[)') @> NEW.valid_from
   AND tstzrange(recorded_from,recorded_to,'[)') @> NEW.recorded_from;
 IF a.ci_id IS NULL OR b.ci_id IS NULL OR a.owner_asset_id<>NEW.owner_asset_a_id OR b.owner_asset_id<>NEW.owner_asset_b_id OR NOT (
   (link.technology IN('ethernet','infiniband') AND a.port_kind=b.port_kind AND a.port_kind=link.technology)
   OR (NEW.fact_state='planned' AND link.technology='unknown' AND a.port_kind IN('unknown','ethernet','infiniband') AND b.port_kind IN('unknown','ethernet','infiniband') AND (a.port_kind='unknown' OR b.port_kind='unknown' OR a.port_kind=b.port_kind))
 ) OR (NEW.fact_state='observed' AND (link.technology='unknown' OR a.fact_state<>'observed' OR b.fact_state<>'observed')) THEN RAISE EXCEPTION 'connection requires compatible evidenced physical endpoints' USING ERRCODE='23514';END IF;
 IF link.cable_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM cmdb.asset WHERE tenant_id=NEW.tenant_id AND ci_id=link.cable_id AND asset_type='cable') THEN RAISE EXCEPTION 'cable reference must be a cable asset' USING ERRCODE='23514';END IF;
 IF link.endpoint_a_id<>link.physical_port_a_id AND NOT EXISTS(SELECT 1 FROM cmdb.network_interface_period WHERE tenant_id=NEW.tenant_id AND ci_id=link.endpoint_a_id AND port_id=link.physical_port_a_id AND fact_state=NEW.fact_state AND tstzrange(valid_from,valid_to,'[)') @> NEW.valid_from AND tstzrange(recorded_from,recorded_to,'[)') @> NEW.recorded_from) THEN RAISE EXCEPTION 'interface A needs an explicit port mapping' USING ERRCODE='23514';END IF;
 IF link.endpoint_b_id<>link.physical_port_b_id AND NOT EXISTS(SELECT 1 FROM cmdb.network_interface_period WHERE tenant_id=NEW.tenant_id AND ci_id=link.endpoint_b_id AND port_id=link.physical_port_b_id AND fact_state=NEW.fact_state AND tstzrange(valid_from,valid_to,'[)') @> NEW.valid_from AND tstzrange(recorded_from,recorded_to,'[)') @> NEW.recorded_from) THEN RAISE EXCEPTION 'interface B needs an explicit port mapping' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd

-- +goose Down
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
 WITH endpoint_versions AS MATERIALIZED (
  SELECT * FROM cmdb.network_port_period WHERE tenant_id=NEW.tenant_id AND ci_id=link.physical_port_a_id
 )
 SELECT * INTO a FROM endpoint_versions
 WHERE tstzrange(valid_from,valid_to,'[)') @> NEW.valid_from
   AND tstzrange(recorded_from,recorded_to,'[)') @> NEW.recorded_from;
 WITH endpoint_versions AS MATERIALIZED (
  SELECT * FROM cmdb.network_port_period WHERE tenant_id=NEW.tenant_id AND ci_id=link.physical_port_b_id
 )
 SELECT * INTO b FROM endpoint_versions
 WHERE tstzrange(valid_from,valid_to,'[)') @> NEW.valid_from
   AND tstzrange(recorded_from,recorded_to,'[)') @> NEW.recorded_from;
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
