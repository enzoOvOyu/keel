-- +goose Up
-- Immutable references only: facts remain in their existing typed CMDB periods.
CREATE TABLE cmdb.revision_network_member (
 tenant_id uuid NOT NULL,revision_id uuid NOT NULL,section text NOT NULL,object_id uuid NOT NULL,version_ref uuid NOT NULL,content_hash text NOT NULL,
 software_ref uuid REFERENCES cmdb.network_software_period,
 interface_state_ref uuid REFERENCES cmdb.network_interface_state_period,
 adjacency_ref uuid REFERENCES cmdb.network_adjacency_period,
 baseline_ref uuid REFERENCES cmdb.network_baseline_period,
 port_config_ref uuid REFERENCES cmdb.network_port_configuration_period,
 routing_ref uuid REFERENCES cmdb.network_routing_configuration_period,
 roce_ref uuid REFERENCES cmdb.network_roce_configuration_period,
 PRIMARY KEY(revision_id,section,version_ref),
 FOREIGN KEY(tenant_id,revision_id)REFERENCES cmdb.revision(tenant_id,revision_id)DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,object_id)REFERENCES cmdb.asset(tenant_id,ci_id),
 CHECK(num_nonnulls(software_ref,interface_state_ref,adjacency_ref,baseline_ref,port_config_ref,routing_ref,roce_ref)=1),
 CHECK((section='network_software'AND software_ref=version_ref)OR(section='network_interface_states'AND interface_state_ref=version_ref)OR(section='network_adjacencies'AND adjacency_ref=version_ref)OR(section='network_baselines'AND baseline_ref=version_ref)OR(section='network_port_configurations'AND port_config_ref=version_ref)OR(section='network_routing'AND routing_ref=version_ref)OR(section='network_roce'AND roce_ref=version_ref))
);
CREATE INDEX revision_network_asset ON cmdb.revision_network_member(revision_id,object_id,section);
-- +goose StatementBegin
CREATE FUNCTION cmdb.seal_network_revision_member() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF EXISTS(SELECT 1 FROM cmdb.revision WHERE revision_id=NEW.revision_id)THEN RAISE EXCEPTION 'revision membership is sealed' USING ERRCODE='23514';END IF;RETURN NEW;END $$;
-- +goose StatementEnd
CREATE TRIGGER revision_network_seal BEFORE INSERT ON cmdb.revision_network_member FOR EACH ROW EXECUTE FUNCTION cmdb.seal_network_revision_member();
CREATE TRIGGER revision_network_immutable BEFORE UPDATE OR DELETE ON cmdb.revision_network_member FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
CREATE TABLE fabric.delivery (
 delivery_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,project_id uuid NOT NULL,deployment_id uuid,
 workspace_id uuid NOT NULL,workspace_revision bigint NOT NULL,plan_revision bigint NOT NULL,
 planning_release_id uuid NOT NULL,planning_cmdb_revision_id uuid NOT NULL,
 cmdb_revision jsonb NOT NULL,changeset_ids uuid[] NOT NULL,asset_ids uuid[] NOT NULL,
 request_key text NOT NULL,request_hash text NOT NULL,reason text NOT NULL,created_by uuid NOT NULL REFERENCES iam.app_user,created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(tenant_id,project_id,delivery_id),UNIQUE(tenant_id,project_id,created_by,request_key),
 FOREIGN KEY(workspace_id,workspace_revision)REFERENCES fabric.input_snapshot(workspace_id,revision),
 FOREIGN KEY(workspace_id,plan_revision)REFERENCES fabric.plan_revision(workspace_id,revision)
);
CREATE INDEX fabric_delivery_scope ON fabric.delivery(tenant_id,project_id,deployment_id,created_at DESC,delivery_id);
CREATE TRIGGER fabric_delivery_immutable BEFORE UPDATE OR DELETE ON fabric.delivery FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
ALTER TABLE fabric.device_progress_record ADD COLUMN delivery_id uuid REFERENCES fabric.delivery;
ALTER TABLE fabric.device_progress_record ALTER COLUMN task_id DROP NOT NULL;
ALTER TABLE fabric.device_progress_record ALTER COLUMN execution_id DROP NOT NULL;
-- +goose StatementBegin
DO $$ DECLARE v record; BEGIN FOR v IN SELECT conname FROM pg_constraint WHERE conrelid='fabric.device_progress_record'::regclass AND contype='c' AND pg_get_constraintdef(oid) LIKE '%task_id%' LOOP EXECUTE format('ALTER TABLE fabric.device_progress_record DROP CONSTRAINT %I',v.conname);END LOOP;END $$;
-- +goose StatementEnd
ALTER TABLE fabric.device_progress_record ADD CHECK((task_id IS NOT NULL AND execution_id IS NOT NULL)OR ztp_batch_id IS NOT NULL OR delivery_id IS NOT NULL);
-- +goose Down
ALTER TABLE fabric.device_progress_record DROP COLUMN delivery_id;
DROP TABLE fabric.delivery;
DROP TABLE cmdb.revision_network_member;
DROP FUNCTION cmdb.seal_network_revision_member();
