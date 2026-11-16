-- +goose Up
CREATE TABLE kickoff.scenario_network (
 scenario_id uuid PRIMARY KEY,tenant_id uuid NOT NULL REFERENCES iam.tenant,
 project_id uuid NOT NULL REFERENCES project.project,deployment_id uuid REFERENCES project.deployment,
 revision bigint NOT NULL DEFAULT 1,scenario_revision_id uuid NOT NULL,device_ids uuid[] NOT NULL DEFAULT '{}',
 preparation jsonb NOT NULL,cmdb_revision_id uuid REFERENCES cmdb.revision,readiness_id uuid,state text NOT NULL DEFAULT 'not_started',
 updated_at timestamptz NOT NULL DEFAULT now(),UNIQUE NULLS NOT DISTINCT(tenant_id,project_id,deployment_id)
);
CREATE TABLE kickoff.scenario_network_version (
 scenario_revision_id uuid PRIMARY KEY,scenario_id uuid NOT NULL REFERENCES kickoff.scenario_network,
 device_ids uuid[] NOT NULL,preparation jsonb NOT NULL,created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE kickoff.scenario_network_check (
 readiness_id uuid PRIMARY KEY,scenario_id uuid NOT NULL REFERENCES kickoff.scenario_network,
 scenario_revision_id uuid NOT NULL REFERENCES kickoff.scenario_network_version,
 cmdb_revision_id uuid NOT NULL REFERENCES cmdb.revision,device_ids uuid[] NOT NULL,device_set_hash text NOT NULL,
 payload jsonb NOT NULL,created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TRIGGER network_version_immutable BEFORE UPDATE OR DELETE ON kickoff.scenario_network_version FOR EACH ROW EXECUTE FUNCTION kickoff.reject_review_mutation();
CREATE TRIGGER network_check_immutable BEFORE UPDATE OR DELETE ON kickoff.scenario_network_check FOR EACH ROW EXECUTE FUNCTION kickoff.reject_review_mutation();
ALTER TABLE kickoff.scenario_release DROP CONSTRAINT scenario_release_scenario_key_check;
ALTER TABLE kickoff.scenario_release ADD CHECK(scenario_key IN ('topology','fabric'));
ALTER TABLE kickoff.scenario_release DROP CONSTRAINT scenario_release_scenario_revision_id_fkey;
ALTER TABLE kickoff.scenario_release DROP CONSTRAINT scenario_release_readiness_id_fkey;
-- +goose StatementBegin
CREATE FUNCTION kickoff.check_release_scenario() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.scenario_key='topology' THEN
  IF NOT EXISTS(SELECT 1 FROM kickoff.scenario_topology_check c JOIN kickoff.scenario_topology s USING(scenario_id) WHERE c.readiness_id=NEW.readiness_id AND c.scenario_revision_id=NEW.scenario_revision_id AND c.cmdb_revision_id=NEW.cmdb_revision_id AND s.tenant_id=NEW.tenant_id AND s.project_id=NEW.project_id AND s.deployment_id IS NOT DISTINCT FROM NEW.deployment_id) THEN RAISE EXCEPTION 'invalid topology release dependencies' USING ERRCODE='23503'; END IF;
 ELSE
  IF NOT EXISTS(SELECT 1 FROM kickoff.scenario_network_check c JOIN kickoff.scenario_network s USING(scenario_id) WHERE c.readiness_id=NEW.readiness_id AND c.scenario_revision_id=NEW.scenario_revision_id AND c.cmdb_revision_id=NEW.cmdb_revision_id AND s.tenant_id=NEW.tenant_id AND s.project_id=NEW.project_id AND s.deployment_id IS NOT DISTINCT FROM NEW.deployment_id) THEN RAISE EXCEPTION 'invalid network release dependencies' USING ERRCODE='23503'; END IF;
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER release_scenario_check BEFORE INSERT ON kickoff.scenario_release FOR EACH ROW EXECUTE FUNCTION kickoff.check_release_scenario();
CREATE SCHEMA fabric;
CREATE TABLE fabric.workspace (
 workspace_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,project_id uuid NOT NULL,deployment_id uuid,
 kickoff_release_id uuid NOT NULL REFERENCES kickoff.scenario_release,cmdb_revision_id uuid NOT NULL REFERENCES cmdb.revision,
 ip_plan_revision_id uuid,snapshot_hash text NOT NULL,device_set_hash text NOT NULL,revision bigint NOT NULL DEFAULT 1,
 created_by uuid NOT NULL REFERENCES iam.app_user,created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(tenant_id,project_id) REFERENCES project.project(tenant_id,project_id),
 FOREIGN KEY(project_id,deployment_id) REFERENCES project.deployment(project_id,deployment_id),
 UNIQUE NULLS NOT DISTINCT(project_id,deployment_id)
);
CREATE TABLE fabric.input_snapshot (
 workspace_id uuid NOT NULL REFERENCES fabric.workspace,revision bigint NOT NULL,
 kickoff_release_id uuid NOT NULL REFERENCES kickoff.scenario_release,cmdb_revision_id uuid NOT NULL REFERENCES cmdb.revision,
 ip_plan_revision_id uuid,snapshot_hash text NOT NULL,device_set_hash text NOT NULL,
 accepted_by uuid NOT NULL REFERENCES iam.app_user,accepted_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(workspace_id,revision)
);
CREATE TRIGGER fabric_input_immutable BEFORE UPDATE OR DELETE ON fabric.input_snapshot FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
CREATE TABLE fabric.plan_revision (
 workspace_id uuid NOT NULL REFERENCES fabric.workspace,revision bigint NOT NULL,workspace_revision bigint NOT NULL,
 payload jsonb NOT NULL,created_by uuid NOT NULL REFERENCES iam.app_user,created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(workspace_id,revision),
 FOREIGN KEY(workspace_id,workspace_revision) REFERENCES fabric.input_snapshot(workspace_id,revision)
);
CREATE TRIGGER fabric_plan_immutable BEFORE UPDATE OR DELETE ON fabric.plan_revision FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
INSERT INTO platform.ai_task_profile(task_profile,requires_knowledge_pack,max_tokens,timeout_seconds,per_import_budget,allowed_data_classes)
VALUES('fabric.planning',false,8192,120,131072,ARRAY['project_evidence','canonical_rules','approved_knowledge']),('fabric.diagnostics',false,8192,120,131072,ARRAY['project_evidence','canonical_rules','approved_knowledge']);
-- Reuse the operator's tested Flows model as the initial independent Fabric route.
-- Existing task profiles are untouched; each Fabric route can subsequently be changed or unbound.
UPDATE platform.ai_task_profile n SET primary_model_id=o.primary_model_id,fallback_model_id=o.fallback_model_id
FROM platform.ai_task_profile o JOIN platform.ai_model m ON m.model_id=o.primary_model_id JOIN platform.ai_provider p USING(provider_id)
WHERE n.task_profile IN('fabric.planning','fabric.diagnostics') AND o.task_profile='flows.authoring'
AND m.enabled AND p.enabled AND m.test_status='passed' AND p.test_status='passed' AND m.tested_provider_revision=p.revision;
UPDATE iam.permission SET scope='project' WHERE code IN('fabric.read','fabric.blueprint.write','fabric.configure','fabric.deploy','fabric.approve');
INSERT INTO iam.role_permission(role_id,permission_code) SELECT r.role_id,p.code FROM iam.role r CROSS JOIN iam.permission p WHERE r.protected AND ((r.name='DL' AND p.code IN('fabric.read','fabric.blueprint.write','fabric.approve')) OR(r.name='NE' AND p.code IN('fabric.read','fabric.blueprint.write','fabric.configure','fabric.deploy')) OR(r.name IN('OPS','Observer') AND p.code='fabric.read')) ON CONFLICT DO NOTHING;
-- +goose Down
DELETE FROM platform.ai_usage WHERE task_profile IN('fabric.planning','fabric.diagnostics');
DELETE FROM platform.ai_task_profile WHERE task_profile IN('fabric.planning','fabric.diagnostics');
DROP SCHEMA fabric CASCADE;
DROP TRIGGER release_scenario_check ON kickoff.scenario_release;
DROP FUNCTION kickoff.check_release_scenario();
-- Existing published network releases must be explicitly retained; never destroy them on rollback.
ALTER TABLE kickoff.scenario_release DROP CONSTRAINT scenario_release_scenario_key_check;
ALTER TABLE kickoff.scenario_release ADD CHECK(scenario_key='topology');
ALTER TABLE kickoff.scenario_release ADD FOREIGN KEY(scenario_revision_id) REFERENCES kickoff.scenario_topology_version;
ALTER TABLE kickoff.scenario_release ADD FOREIGN KEY(readiness_id) REFERENCES kickoff.scenario_topology_check;
DROP TABLE kickoff.scenario_network_check,kickoff.scenario_network_version,kickoff.scenario_network;
