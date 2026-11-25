-- +goose Up
CREATE TABLE validation.qualification_plan (
    plan_id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL REFERENCES iam.tenant(tenant_id) ON DELETE CASCADE,
    project_id uuid NOT NULL REFERENCES project.project(project_id) ON DELETE CASCADE,
    deployment_id uuid,
    actor_id uuid NOT NULL REFERENCES iam.app_user,
    revision integer NOT NULL,
    request_key text NOT NULL,
    request_hash text NOT NULL,
    document jsonb NOT NULL,
    FOREIGN KEY (project_id, deployment_id) REFERENCES project.deployment(project_id, deployment_id) ON DELETE CASCADE,
    UNIQUE NULLS NOT DISTINCT (tenant_id, project_id, deployment_id, revision),
    UNIQUE NULLS NOT DISTINCT (tenant_id, project_id, deployment_id, actor_id, request_key)
);

CREATE TABLE validation.professional_test (
    test_id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL REFERENCES iam.tenant(tenant_id) ON DELETE CASCADE,
    project_id uuid NOT NULL REFERENCES project.project(project_id) ON DELETE CASCADE,
    deployment_id uuid,
    profile_id uuid NOT NULL,
    planning_revision_id uuid NOT NULL,
    actual_revision_id uuid NOT NULL,
    workspace text NOT NULL,
    target_ids uuid[] NOT NULL,
    document jsonb NOT NULL,
    completed boolean NOT NULL DEFAULT false,
    FOREIGN KEY (project_id, deployment_id) REFERENCES project.deployment(project_id, deployment_id) ON DELETE CASCADE
);
CREATE INDEX validation_professional_history_idx ON validation.professional_test
    (tenant_id, project_id, deployment_id, workspace, test_id DESC);
CREATE INDEX validation_professional_qualification_idx ON validation.professional_test
    (tenant_id, project_id, deployment_id, profile_id, planning_revision_id, actual_revision_id, test_id DESC);

CREATE TABLE validation.facility_observation (
    observation_id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL REFERENCES iam.tenant(tenant_id) ON DELETE CASCADE,
    project_id uuid NOT NULL REFERENCES project.project(project_id) ON DELETE CASCADE,
    deployment_id uuid,
    rack_id uuid NOT NULL,
    actual_revision_id uuid NOT NULL,
    reviewed_by uuid NOT NULL REFERENCES iam.app_user,
    request_key text NOT NULL,
    request_hash text NOT NULL,
    observed_at timestamptz NOT NULL,
    FOREIGN KEY (project_id, deployment_id) REFERENCES project.deployment(project_id, deployment_id) ON DELETE CASCADE,
    document jsonb NOT NULL,
    UNIQUE NULLS NOT DISTINCT (tenant_id, project_id, deployment_id, reviewed_by, request_key)
);
CREATE INDEX validation_delivery_followup_idx ON validation.comparison_run (previous_run_id, run_id DESC)
    WHERE previous_run_id IS NOT NULL AND state IN ('complete', 'partial');
CREATE INDEX validation_facility_lookup_idx ON validation.facility_observation
    (tenant_id, project_id, deployment_id, actual_revision_id, rack_id, observed_at DESC, observation_id DESC);

-- +goose Down
DROP INDEX validation.validation_delivery_followup_idx;
DROP TABLE validation.facility_observation;
DROP TABLE validation.professional_test;
DROP TABLE validation.qualification_plan;
