-- +goose Up
CREATE TABLE kickoff.scenario_provision (
 scenario_id uuid PRIMARY KEY, tenant_id uuid NOT NULL, project_id uuid NOT NULL,
 deployment_id uuid, revision bigint NOT NULL, scenario_revision_id uuid NOT NULL,
 readiness_id uuid, updated_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(tenant_id,project_id) REFERENCES project.project(tenant_id,project_id),
 FOREIGN KEY(project_id,deployment_id) REFERENCES project.deployment(project_id,deployment_id),
 UNIQUE NULLS NOT DISTINCT(tenant_id,project_id,deployment_id)
);
CREATE TABLE kickoff.scenario_provision_version (
 scenario_revision_id uuid PRIMARY KEY, scenario_id uuid NOT NULL REFERENCES kickoff.scenario_provision,
 preparation jsonb NOT NULL
);
CREATE TABLE kickoff.scenario_provision_check (
 readiness_id uuid PRIMARY KEY, scenario_revision_id uuid NOT NULL REFERENCES kickoff.scenario_provision_version,
 cmdb_revision_id uuid NOT NULL REFERENCES cmdb.revision,
 result jsonb NOT NULL, findings jsonb NOT NULL, resolved jsonb NOT NULL
);
CREATE TRIGGER provision_version_immutable BEFORE UPDATE OR DELETE ON kickoff.scenario_provision_version FOR EACH ROW EXECUTE FUNCTION kickoff.reject_review_mutation();
CREATE TRIGGER provision_check_immutable BEFORE UPDATE OR DELETE ON kickoff.scenario_provision_check FOR EACH ROW EXECUTE FUNCTION kickoff.reject_review_mutation();
ALTER TABLE kickoff.scenario_release DROP CONSTRAINT scenario_release_scenario_key_check;
ALTER TABLE kickoff.scenario_release ADD CHECK (scenario_key IN ('topology','fabric','provisioning'));

-- +goose StatementBegin
DO $migration$
DECLARE release_trigger text := pg_get_functiondef('kickoff.check_release_scenario()'::regprocedure);
 project_purge text := pg_get_functiondef('project.purge_project(uuid)'::regprocedure);
BEGIN
 EXECUTE replace(release_trigger, ' IF NEW.scenario_key=''topology'' THEN', $branch$
 IF NEW.scenario_key='provisioning' THEN
  IF NOT EXISTS(
   SELECT 1 FROM kickoff.scenario_provision_check c
   JOIN kickoff.scenario_provision_version v USING(scenario_revision_id)
   JOIN kickoff.scenario_provision s USING(scenario_id)
   WHERE c.readiness_id=NEW.readiness_id AND c.scenario_revision_id=NEW.scenario_revision_id
   AND c.cmdb_revision_id=NEW.cmdb_revision_id AND c.result->>'state'='ready'
   AND s.tenant_id=NEW.tenant_id AND s.project_id=NEW.project_id
   AND s.deployment_id IS NOT DISTINCT FROM NEW.deployment_id
  ) THEN RAISE EXCEPTION 'invalid provision release dependencies' USING ERRCODE='23503'; END IF;
 ELSIF NEW.scenario_key='topology' THEN$branch$);
 EXECUTE replace(replace(replace(replace(project_purge,
  '''cmdb.ci_change_event'',''cmdb.component_installation''', '''cmdb.ci_change_event'',''integration.outbox_event'',''cmdb.component_installation'''),
  '''kickoff.scenario_network'',''kickoff.scenario_release''',
  '''kickoff.scenario_network'',''kickoff.scenario_provision'',''kickoff.scenario_release'''),
  '''kickoff.scenario_network_check'',''kickoff.scenario_network_version''',
  '''kickoff.scenario_network_check'',''kickoff.scenario_network_version'',''kickoff.scenario_provision_check'',''kickoff.scenario_provision_version'''),
  'SELECT p_project UNION SELECT import_id', 'SELECT p_project UNION SELECT scenario_id FROM kickoff.scenario_provision WHERE project_id=p_project UNION SELECT c.readiness_id FROM kickoff.scenario_provision_check c JOIN kickoff.scenario_provision_version v USING(scenario_revision_id) JOIN kickoff.scenario_provision s USING(scenario_id) WHERE s.project_id=p_project UNION SELECT import_id');
END
$migration$;
-- +goose StatementEnd

-- +goose Down
ALTER TABLE kickoff.scenario_release DROP CONSTRAINT scenario_release_scenario_key_check;
ALTER TABLE kickoff.scenario_release ADD CHECK (scenario_key IN ('topology','fabric'));
-- +goose StatementBegin
DO $migration$
DECLARE project_purge text := pg_get_functiondef('project.purge_project(uuid)'::regprocedure);
BEGIN
 EXECUTE replace(replace(replace(replace(project_purge,
  ',''integration.outbox_event''', ''),
  ',''kickoff.scenario_provision'',''kickoff.scenario_release''', ',''kickoff.scenario_release'''),
  ',''kickoff.scenario_provision_check'',''kickoff.scenario_provision_version''', ''),
  ' UNION SELECT scenario_id FROM kickoff.scenario_provision WHERE project_id=p_project UNION SELECT c.readiness_id FROM kickoff.scenario_provision_check c JOIN kickoff.scenario_provision_version v USING(scenario_revision_id) JOIN kickoff.scenario_provision s USING(scenario_id) WHERE s.project_id=p_project', '');
END
$migration$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION kickoff.check_release_scenario() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.scenario_key='topology' THEN
  IF NOT EXISTS(SELECT 1 FROM kickoff.scenario_topology_check c JOIN kickoff.scenario_topology s USING(scenario_id) WHERE c.readiness_id=NEW.readiness_id AND c.scenario_revision_id=NEW.scenario_revision_id AND c.cmdb_revision_id=NEW.cmdb_revision_id AND s.tenant_id=NEW.tenant_id AND s.project_id=NEW.project_id AND s.deployment_id IS NOT DISTINCT FROM NEW.deployment_id) THEN RAISE EXCEPTION 'invalid topology release dependencies' USING ERRCODE='23503'; END IF;
 ELSE
  IF NOT EXISTS(SELECT 1 FROM kickoff.scenario_network_check c JOIN kickoff.scenario_network s USING(scenario_id) WHERE c.readiness_id=NEW.readiness_id AND c.scenario_revision_id=NEW.scenario_revision_id AND c.cmdb_revision_id=NEW.cmdb_revision_id AND s.tenant_id=NEW.tenant_id AND s.project_id=NEW.project_id AND s.deployment_id IS NOT DISTINCT FROM NEW.deployment_id) THEN RAISE EXCEPTION 'invalid network release dependencies' USING ERRCODE='23503'; END IF;
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
DROP TABLE kickoff.scenario_provision_check,kickoff.scenario_provision_version,kickoff.scenario_provision;
