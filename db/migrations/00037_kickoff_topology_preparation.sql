-- +goose Up
CREATE TABLE kickoff.scenario_topology (
 scenario_id uuid PRIMARY KEY, tenant_id uuid NOT NULL REFERENCES iam.tenant,
 project_id uuid NOT NULL REFERENCES project.project, deployment_id uuid REFERENCES project.deployment,
 revision bigint NOT NULL DEFAULT 1, scenario_revision_id uuid NOT NULL,
 asset_ids uuid[] NOT NULL DEFAULT '{}', view_scope text[] NOT NULL DEFAULT '{}',
 state text NOT NULL DEFAULT 'not_started', cmdb_revision_id uuid REFERENCES cmdb.revision,
 readiness_id uuid, updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE NULLS NOT DISTINCT(tenant_id,project_id,deployment_id)
);
CREATE TABLE kickoff.scenario_topology_version (
 scenario_revision_id uuid PRIMARY KEY, scenario_id uuid NOT NULL REFERENCES kickoff.scenario_topology,
 asset_ids uuid[] NOT NULL, view_scope text[] NOT NULL, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE kickoff.scenario_topology_check (
 readiness_id uuid PRIMARY KEY, scenario_id uuid NOT NULL REFERENCES kickoff.scenario_topology,
 scenario_revision_id uuid NOT NULL REFERENCES kickoff.scenario_topology_version,
 cmdb_revision_id uuid NOT NULL REFERENCES cmdb.revision, payload jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE kickoff.scenario_topology_issue (
 readiness_id uuid NOT NULL REFERENCES kickoff.scenario_topology_check,
 result_id uuid NOT NULL, payload jsonb NOT NULL, PRIMARY KEY(readiness_id,result_id)
);
CREATE TRIGGER scenario_topology_version_immutable BEFORE UPDATE OR DELETE ON kickoff.scenario_topology_version FOR EACH ROW EXECUTE FUNCTION kickoff.reject_review_mutation();
CREATE TRIGGER scenario_topology_check_immutable BEFORE UPDATE OR DELETE ON kickoff.scenario_topology_check FOR EACH ROW EXECUTE FUNCTION kickoff.reject_review_mutation();
CREATE TRIGGER scenario_topology_issue_immutable BEFORE UPDATE OR DELETE ON kickoff.scenario_topology_issue FOR EACH ROW EXECUTE FUNCTION kickoff.reject_review_mutation();
-- +goose Down
DROP TABLE kickoff.scenario_topology_issue,kickoff.scenario_topology_check,kickoff.scenario_topology_version,kickoff.scenario_topology;
