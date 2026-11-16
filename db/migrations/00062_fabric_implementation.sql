-- +goose Up
-- Planned and observed are independent facts on one stable endpoint identity.
-- Preserve the existing within-layer temporal/owner-name exclusions.
-- +goose StatementBegin
DO $$ DECLARE c record; BEGIN
 FOR c IN SELECT conrelid::regclass AS tbl,conname,pg_get_constraintdef(oid) AS definition FROM pg_constraint WHERE contype='x' AND conrelid IN('cmdb.network_port_period'::regclass,'cmdb.network_interface_period'::regclass)
 LOOP
  EXECUTE format('ALTER TABLE %s DROP CONSTRAINT %I',c.tbl,c.conname);
  EXECUTE format('ALTER TABLE %s ADD CONSTRAINT %I %s',c.tbl,c.conname,replace(c.definition,'EXCLUDE USING gist (','EXCLUDE USING gist (fact_state WITH =, '));
 END LOOP;
END $$;
-- +goose StatementEnd
CREATE INDEX network_port_exact_current ON cmdb.network_port_period(tenant_id,owner_asset_id,name,fact_state) WHERE recorded_to IS NULL AND valid_to IS NULL;
CREATE INDEX network_interface_exact_current ON cmdb.network_interface_period(tenant_id,owner_asset_id,name,fact_state) WHERE recorded_to IS NULL AND valid_to IS NULL;
CREATE TABLE fabric.implementation_task (
 task_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,project_id uuid NOT NULL,deployment_id uuid,
 workspace_id uuid NOT NULL,workspace_revision bigint NOT NULL,plan_revision bigint NOT NULL,
 task_key text NOT NULL, input_schema_version text NOT NULL,parameters jsonb NOT NULL CHECK(jsonb_typeof(parameters)='object'),
 flow_id text NOT NULL,flow_revision integer NOT NULL,binding_revision bigint NOT NULL,
 state text NOT NULL DEFAULT 'preview' CHECK(state IN('preview','submitted','reconciled','needs_attention')),
 actor_id uuid NOT NULL REFERENCES iam.app_user,request_key text NOT NULL,request_hash text NOT NULL,message text,
 created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now(),next_poll_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(workspace_id,workspace_revision) REFERENCES fabric.input_snapshot(workspace_id,revision),
 FOREIGN KEY(tenant_id,project_id) REFERENCES project.project(tenant_id,project_id),
 FOREIGN KEY(project_id,deployment_id) REFERENCES project.deployment(project_id,deployment_id),
 UNIQUE(project_id,actor_id,request_key)
);
CREATE INDEX fabric_task_scope ON fabric.implementation_task(project_id,deployment_id,created_at DESC,task_id DESC);
CREATE INDEX fabric_task_pending ON fabric.implementation_task(next_poll_at,task_id) WHERE state='submitted';
CREATE TABLE fabric.task_batch (
 batch_id uuid PRIMARY KEY,task_id uuid NOT NULL REFERENCES fabric.implementation_task,target_assets uuid[] NOT NULL,
 execution_id uuid REFERENCES flows.execution(keel_execution_id),UNIQUE(task_id,batch_id)
);
CREATE TABLE fabric.task_target (
 task_id uuid NOT NULL REFERENCES fabric.implementation_task,asset_id uuid NOT NULL REFERENCES cmdb.ci,
 status text NOT NULL DEFAULT 'pending' CHECK(status IN('pending','collected','failed','identity_conflict','unsupported')),
 message text,observed_at timestamptz,evidence_ref text,fact_count integer NOT NULL DEFAULT 0,onboarding_record_id uuid,
 PRIMARY KEY(task_id,asset_id)
);
CREATE TABLE fabric.device_progress_record (
 record_id uuid PRIMARY KEY,source_version bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 tenant_id uuid NOT NULL,project_id uuid NOT NULL,deployment_id uuid,asset_id uuid NOT NULL,
 workspace_id uuid NOT NULL,workspace_revision bigint NOT NULL,plan_revision bigint NOT NULL,
 task_id uuid NOT NULL REFERENCES fabric.implementation_task,execution_id uuid NOT NULL REFERENCES flows.execution,
 state text NOT NULL CHECK(state IN('network_implementing','network_complete')),
 evidence_ref text NOT NULL,occurred_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(tenant_id,asset_id) REFERENCES cmdb.ci(tenant_id,ci_id),
 FOREIGN KEY(workspace_id,workspace_revision) REFERENCES fabric.input_snapshot,
 UNIQUE(task_id,asset_id,state)
);
CREATE INDEX fabric_progress_scope ON fabric.device_progress_record(tenant_id,project_id,deployment_id,asset_id,source_version DESC);
CREATE TRIGGER fabric_progress_history BEFORE UPDATE OR DELETE ON fabric.device_progress_record FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
CREATE TABLE fabric.plan_import (
 import_id uuid PRIMARY KEY,workspace_id uuid NOT NULL,workspace_revision bigint NOT NULL,
 filename text NOT NULL,sha256 text NOT NULL,source_key text NOT NULL,rows_key text NOT NULL,row_count integer NOT NULL,
 headers text[] NOT NULL,preview jsonb NOT NULL,created_by uuid NOT NULL REFERENCES iam.app_user,created_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(workspace_id,workspace_revision) REFERENCES fabric.input_snapshot
);
-- Canonical actual values are typed temporal records, not an observation EAV current store.
CREATE TABLE cmdb.network_software_period (
 period_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,asset_id uuid NOT NULL,software_family text NOT NULL,version text NOT NULL,
 fact_state text NOT NULL DEFAULT 'observed' CHECK(fact_state='observed'),
 valid_from timestamptz NOT NULL,valid_to timestamptz,recorded_from timestamptz NOT NULL,recorded_to timestamptz,provenance jsonb NOT NULL,
 FOREIGN KEY(tenant_id,asset_id) REFERENCES cmdb.asset(tenant_id,ci_id),
 EXCLUDE USING gist(tenant_id WITH =,asset_id WITH =,software_family WITH =,tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&)
);
CREATE TABLE cmdb.network_interface_state_period (
 period_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,interface_id uuid NOT NULL,
 mac_address macaddr,oper_state text NOT NULL CHECK(oper_state IN('up','down','unknown')),oper_speed_bps bigint CHECK(oper_speed_bps>=0),
 fact_state text NOT NULL DEFAULT 'observed' CHECK(fact_state='observed'),
 valid_from timestamptz NOT NULL,valid_to timestamptz,recorded_from timestamptz NOT NULL,recorded_to timestamptz,provenance jsonb NOT NULL,
 FOREIGN KEY(tenant_id,interface_id) REFERENCES cmdb.termination_point(tenant_id,ci_id),
 EXCLUDE USING gist(tenant_id WITH =,interface_id WITH =,tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&)
);
CREATE TABLE cmdb.network_adjacency_period (
 period_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,local_port_id uuid NOT NULL,remote_port_id uuid NOT NULL,
 protocol text NOT NULL CHECK(protocol IN('lldp','ib_discovery')),fact_state text NOT NULL DEFAULT 'observed' CHECK(fact_state='observed'),
 valid_from timestamptz NOT NULL,valid_to timestamptz,recorded_from timestamptz NOT NULL,recorded_to timestamptz,provenance jsonb NOT NULL,
 FOREIGN KEY(tenant_id,local_port_id) REFERENCES cmdb.termination_point(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,remote_port_id) REFERENCES cmdb.termination_point(tenant_id,ci_id),
 EXCLUDE USING gist(tenant_id WITH =,local_port_id WITH =,remote_port_id WITH =,protocol WITH =,tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&)
);
CREATE TRIGGER network_software_history BEFORE UPDATE OR DELETE ON cmdb.network_software_period FOR EACH ROW EXECUTE FUNCTION cmdb.protect_binding_period();
CREATE TRIGGER interface_state_history BEFORE UPDATE OR DELETE ON cmdb.network_interface_state_period FOR EACH ROW EXECUTE FUNCTION cmdb.protect_binding_period();
CREATE TRIGGER adjacency_history BEFORE UPDATE OR DELETE ON cmdb.network_adjacency_period FOR EACH ROW EXECUTE FUNCTION cmdb.protect_binding_period();
ALTER TABLE cmdb.fact_observation DROP CONSTRAINT fact_observation_status_check;
ALTER TABLE cmdb.fact_observation ADD CHECK(status IN('candidate','historical','rejected','conflict','accepted'));
-- +goose Down
DROP INDEX cmdb.network_port_exact_current,cmdb.network_interface_exact_current;
-- +goose StatementBegin
DO $$ DECLARE c record; BEGIN
 FOR c IN SELECT conrelid::regclass AS tbl,conname,pg_get_constraintdef(oid) AS definition FROM pg_constraint WHERE contype='x' AND conrelid IN('cmdb.network_port_period'::regclass,'cmdb.network_interface_period'::regclass)
 LOOP
  EXECUTE format('ALTER TABLE %s DROP CONSTRAINT %I',c.tbl,c.conname);
  EXECUTE format('ALTER TABLE %s ADD CONSTRAINT %I %s',c.tbl,c.conname,replace(c.definition,'fact_state WITH =, ',''));
 END LOOP;
END $$;
-- +goose StatementEnd
DROP TABLE cmdb.network_adjacency_period,cmdb.network_interface_state_period,cmdb.network_software_period;
ALTER TABLE cmdb.fact_observation DROP CONSTRAINT fact_observation_status_check;
ALTER TABLE cmdb.fact_observation ADD CHECK(status IN('candidate','historical','rejected','conflict'));
DROP TABLE fabric.plan_import,fabric.device_progress_record,fabric.task_target,fabric.task_batch,fabric.implementation_task;
