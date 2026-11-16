-- +goose Up
CREATE TABLE fabric.config_profile_revision(
 profile_id uuid NOT NULL,revision bigint NOT NULL,tenant_id uuid NOT NULL,project_id uuid NOT NULL,name text NOT NULL,domain text NOT NULL CHECK(domain IN('baseline','port','routing','roce')),adapter text NOT NULL,nos_version_prefix text NOT NULL,model_revision_ids uuid[] NOT NULL,roles text[] NOT NULL,port_defaults jsonb,target jsonb NOT NULL,change_note text NOT NULL,created_by uuid NOT NULL,created_at timestamptz NOT NULL DEFAULT now(),PRIMARY KEY(profile_id,revision),FOREIGN KEY(tenant_id,project_id)REFERENCES project.project(tenant_id,project_id)
);
CREATE INDEX fabric_config_profile_scope ON fabric.config_profile_revision(project_id,profile_id,revision DESC);
CREATE TRIGGER config_profile_immutable BEFORE UPDATE OR DELETE ON fabric.config_profile_revision FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
CREATE TABLE fabric.config_profile_publication(profile_id uuid NOT NULL,revision bigint NOT NULL,published_by uuid NOT NULL,published_at timestamptz NOT NULL DEFAULT now(),PRIMARY KEY(profile_id,revision),FOREIGN KEY(profile_id,revision)REFERENCES fabric.config_profile_revision);
CREATE TRIGGER config_publication_immutable BEFORE UPDATE OR DELETE ON fabric.config_profile_publication FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
CREATE TABLE fabric.configuration_changeset(
 changeset_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,project_id uuid NOT NULL,deployment_id uuid,workspace_id uuid NOT NULL,workspace_revision bigint NOT NULL,plan_revision bigint NOT NULL,profile_id uuid NOT NULL,profile_revision bigint NOT NULL,created_by uuid NOT NULL,approved_by uuid,launched_by uuid,created_at timestamptz NOT NULL DEFAULT now(),state text NOT NULL CHECK(state IN('preview','approved','submitted','verified','needs_attention')),
 binding_revision bigint NOT NULL,flow_id text NOT NULL,flow_revision integer NOT NULL,ssh_private_key_secret text NOT NULL,
 dry_run_actor_id uuid,dry_run_next_poll_at timestamptz NOT NULL DEFAULT now(),risk text NOT NULL CHECK(risk IN('low','high')),next_poll_at timestamptz NOT NULL DEFAULT now(),FOREIGN KEY(workspace_id,workspace_revision)REFERENCES fabric.input_snapshot,FOREIGN KEY(profile_id,profile_revision)REFERENCES fabric.config_profile_revision,CHECK(risk='low' OR approved_by IS NULL OR approved_by<>created_by)
);
CREATE INDEX fabric_changeset_scope ON fabric.configuration_changeset(project_id,deployment_id,created_at DESC,changeset_id DESC);
CREATE INDEX fabric_changeset_pending ON fabric.configuration_changeset(next_poll_at,changeset_id)WHERE state='submitted';
CREATE TABLE fabric.configuration_target(
 changeset_id uuid NOT NULL REFERENCES fabric.configuration_changeset,asset_id uuid NOT NULL REFERENCES cmdb.ci,display_name text NOT NULL,status text NOT NULL CHECK(status IN('ready','unchanged','unsupported','missing_information','pending','applied','failed','conflict')),message text,host text NOT NULL,port integer NOT NULL,username text NOT NULL,expected_serial text,expected_management_mac text,eligible boolean NOT NULL,port_names jsonb NOT NULL,configuration jsonb NOT NULL,commands jsonb NOT NULL,diff jsonb NOT NULL,execution_id uuid REFERENCES flows.execution(keel_execution_id),raw_result jsonb,PRIMARY KEY(changeset_id,asset_id)
);
CREATE TABLE fabric.configuration_dry_run(changeset_id uuid NOT NULL REFERENCES fabric.configuration_changeset,batch_index integer NOT NULL,execution_id uuid REFERENCES flows.execution(keel_execution_id),state text NOT NULL DEFAULT 'queued' CHECK(state IN('queued','running','success','failed')),message text,PRIMARY KEY(changeset_id,batch_index));
-- CMDB owns actual configuration. JSONB above is bounded Fabric intent/artifact;
-- canonical engineering facts below are typed temporal tables, never that artifact.
CREATE TABLE cmdb.network_baseline_period(
 period_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,asset_id uuid NOT NULL REFERENCES cmdb.ci,hostname text,dns_servers inet[],ntp_servers text[],timezone text,
 fact_state text NOT NULL DEFAULT 'observed' CHECK(fact_state='observed'),valid_from timestamptz NOT NULL,valid_to timestamptz,recorded_from timestamptz NOT NULL DEFAULT now(),recorded_to timestamptz,provenance jsonb NOT NULL,
 EXCLUDE USING gist(tenant_id WITH =,asset_id WITH =,tstzrange(valid_from,valid_to,'[)')WITH &&,tstzrange(recorded_from,recorded_to,'[)')WITH &&)
);
CREATE TABLE cmdb.network_port_configuration_period(
 period_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,asset_id uuid NOT NULL REFERENCES cmdb.ci,port_id uuid NOT NULL REFERENCES cmdb.ci,admin_state text CHECK(admin_state IN('up','down')),speed text,fec text,mtu integer CHECK(mtu>=576),breakout text,description text,bond_name text,
 fact_state text NOT NULL DEFAULT 'observed' CHECK(fact_state='observed'),valid_from timestamptz NOT NULL,valid_to timestamptz,recorded_from timestamptz NOT NULL DEFAULT now(),recorded_to timestamptz,provenance jsonb NOT NULL,
 EXCLUDE USING gist(tenant_id WITH =,port_id WITH =,tstzrange(valid_from,valid_to,'[)')WITH &&,tstzrange(recorded_from,recorded_to,'[)')WITH &&)
);
CREATE TABLE cmdb.network_routing_configuration_period(
 period_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,asset_id uuid NOT NULL REFERENCES cmdb.ci,vrf text NOT NULL,local_asn bigint NOT NULL CHECK(local_asn BETWEEN 1 AND 4294967295),router_id inet NOT NULL,ecmp_paths integer,
 fact_state text NOT NULL DEFAULT 'observed' CHECK(fact_state='observed'),valid_from timestamptz NOT NULL,valid_to timestamptz,recorded_from timestamptz NOT NULL DEFAULT now(),recorded_to timestamptz,provenance jsonb NOT NULL,
 EXCLUDE USING gist(tenant_id WITH =,asset_id WITH =,vrf WITH =,tstzrange(valid_from,valid_to,'[)')WITH &&,tstzrange(recorded_from,recorded_to,'[)')WITH &&)
);
CREATE TABLE cmdb.network_bgp_peer_configuration(routing_period_id uuid NOT NULL REFERENCES cmdb.network_routing_configuration_period,peer text NOT NULL,remote_asn bigint NOT NULL CHECK(remote_asn BETWEEN 1 AND 4294967295),bfd boolean,bfd_profile text,route_policy_in text,route_policy_out text,PRIMARY KEY(routing_period_id,peer));
CREATE TABLE cmdb.network_bfd_profile_configuration(routing_period_id uuid NOT NULL REFERENCES cmdb.network_routing_configuration_period,name text NOT NULL,detect_multiplier integer NOT NULL,min_tx_interval_ms integer NOT NULL,min_rx_interval_ms integer NOT NULL,PRIMARY KEY(routing_period_id,name));
CREATE TABLE cmdb.network_roce_configuration_period(
 period_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,asset_id uuid NOT NULL REFERENCES cmdb.ci,mode text NOT NULL CHECK(mode IN('lossless','lossless-single-ipool','lossy')),pfc_priorities integer[],ecn_enabled boolean,ecn_min_bytes bigint,ecn_max_bytes bigint,roce_queue integer,cnp_queue integer,buffer_pool text,buffer_bytes bigint,
 fact_state text NOT NULL DEFAULT 'observed' CHECK(fact_state='observed'),valid_from timestamptz NOT NULL,valid_to timestamptz,recorded_from timestamptz NOT NULL DEFAULT now(),recorded_to timestamptz,provenance jsonb NOT NULL,
 EXCLUDE USING gist(tenant_id WITH =,asset_id WITH =,tstzrange(valid_from,valid_to,'[)')WITH &&,tstzrange(recorded_from,recorded_to,'[)')WITH &&)
);
CREATE TABLE cmdb.network_roce_traffic_mapping(roce_period_id uuid NOT NULL REFERENCES cmdb.network_roce_configuration_period,priority integer NOT NULL CHECK(priority BETWEEN 0 AND 7),traffic_class integer NOT NULL CHECK(traffic_class BETWEEN 0 AND 7),PRIMARY KEY(roce_period_id,priority));
CREATE TABLE cmdb.network_roce_buffer_pool(roce_period_id uuid NOT NULL REFERENCES cmdb.network_roce_configuration_period,name text NOT NULL,allocation_unit text NOT NULL CHECK(allocation_unit IN('bytes','percent','unlimited','unknown')),allocation_value numeric,switch_priorities integer[],traffic_classes integer[],PRIMARY KEY(roce_period_id,name),CHECK(allocation_value>=0));
CREATE INDEX network_baseline_current ON cmdb.network_baseline_period(tenant_id,asset_id)WHERE recorded_to IS NULL AND valid_to IS NULL;
CREATE INDEX network_port_configuration_current ON cmdb.network_port_configuration_period(tenant_id,asset_id,port_id)WHERE recorded_to IS NULL AND valid_to IS NULL;
CREATE INDEX network_routing_configuration_current ON cmdb.network_routing_configuration_period(tenant_id,asset_id,vrf)WHERE recorded_to IS NULL AND valid_to IS NULL;
CREATE INDEX network_roce_configuration_current ON cmdb.network_roce_configuration_period(tenant_id,asset_id)WHERE recorded_to IS NULL AND valid_to IS NULL;

CREATE TRIGGER baseline_configuration_history BEFORE UPDATE OR DELETE ON cmdb.network_baseline_period FOR EACH ROW EXECUTE FUNCTION cmdb.protect_binding_period();
CREATE TRIGGER port_configuration_history BEFORE UPDATE OR DELETE ON cmdb.network_port_configuration_period FOR EACH ROW EXECUTE FUNCTION cmdb.protect_binding_period();
CREATE TRIGGER routing_configuration_history BEFORE UPDATE OR DELETE ON cmdb.network_routing_configuration_period FOR EACH ROW EXECUTE FUNCTION cmdb.protect_binding_period();
CREATE TRIGGER roce_configuration_history BEFORE UPDATE OR DELETE ON cmdb.network_roce_configuration_period FOR EACH ROW EXECUTE FUNCTION cmdb.protect_binding_period();
INSERT INTO cmdb.field_authority_policy(revision_id,policy)
 SELECT '38dc690a-e8b5-4bd8-81e4-8ea92454d510',jsonb_set(jsonb_set(policy,'{authority_policy_revision}','"38dc690a-e8b5-4bd8-81e4-8ea92454d510"'),'{fields}',(policy->'fields')||'[{"field_path":"network.device_configuration","allowed_sources":["fabric"],"manual_lock_allowed":true,"clear_allowed":false,"auto_accept":false,"freshness_ttl_seconds":null,"required_evidence":["evidence_ref"],"conflict_policy":"candidate","verification_required":true}]'::jsonb)
 FROM cmdb.field_authority_policy WHERE revision_id='14ec8826-7a61-5f34-8d75-d6847ed5d260';
-- +goose Down
DROP TABLE cmdb.network_roce_buffer_pool,cmdb.network_bfd_profile_configuration,cmdb.network_roce_traffic_mapping,cmdb.network_roce_configuration_period,cmdb.network_bgp_peer_configuration,cmdb.network_routing_configuration_period,cmdb.network_port_configuration_period,cmdb.network_baseline_period;
DROP TABLE fabric.configuration_dry_run,fabric.configuration_target,fabric.configuration_changeset,fabric.config_profile_publication,fabric.config_profile_revision;
