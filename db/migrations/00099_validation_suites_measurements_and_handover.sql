-- +goose Up
ALTER TABLE kickoff.job DROP CONSTRAINT job_kind_check, DROP CONSTRAINT job_scope_check;
ALTER TABLE kickoff.job ADD CONSTRAINT job_kind_check CHECK
    (kind IN ('import','projection','knowledge_ingest','knowledge_pack','fabric','provision_boot','lifecycle_comparison','lifecycle_suite'));
ALTER TABLE kickoff.job ADD CONSTRAINT job_scope_check CHECK
    ((kind IN ('import','projection','fabric','provision_boot','lifecycle_comparison','lifecycle_suite') AND tenant_id IS NOT NULL AND project_id IS NOT NULL)
    OR (kind IN ('knowledge_ingest','knowledge_pack') AND tenant_id IS NULL AND project_id IS NULL));
CREATE TABLE validation.professional_measurement (
    test_id uuid NOT NULL REFERENCES validation.professional_test(test_id) ON DELETE CASCADE,
    ordinal bigint NOT NULL,
    metric text NOT NULL,
    asset_id uuid,
    gpu_uuid text,
    peer_gpu_uuid text,
    unit text NOT NULL,
    diagnostic_status text,
    measured_at timestamptz,
    document jsonb NOT NULL,
    PRIMARY KEY (test_id, ordinal)
);
CREATE INDEX validation_professional_measurement_metric ON validation.professional_measurement (test_id, metric, ordinal);
CREATE INDEX validation_professional_measurement_time ON validation.professional_measurement (test_id, asset_id, gpu_uuid, measured_at);
CREATE INDEX validation_professional_measurement_pair ON validation.professional_measurement (test_id, gpu_uuid, peer_gpu_uuid, ordinal);
CREATE INDEX validation_professional_measurement_window ON validation.professional_measurement (test_id, metric, measured_at, ordinal);

CREATE TABLE validation.professional_suite_run (
    suite_id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL REFERENCES iam.tenant,
    project_id uuid NOT NULL REFERENCES project.project ON DELETE CASCADE,
    deployment_id uuid,
    actor_id uuid NOT NULL REFERENCES iam.app_user,
    job_id uuid NOT NULL REFERENCES kickoff.job ON DELETE CASCADE,
    request_key text NOT NULL,
    request_hash text NOT NULL,
    scope_key text NOT NULL,
    phase text NOT NULL,
    state text NOT NULL,
    document jsonb NOT NULL,
    FOREIGN KEY (project_id, deployment_id) REFERENCES project.deployment(project_id, deployment_id) ON DELETE CASCADE,
    UNIQUE NULLS NOT DISTINCT (tenant_id, project_id, deployment_id, actor_id, request_key)
);
CREATE INDEX validation_professional_suite_lookup ON validation.professional_suite_run (tenant_id, project_id, deployment_id, scope_key, phase, suite_id DESC);

CREATE TABLE validation.handover_record (
    handover_id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL REFERENCES iam.tenant,
    project_id uuid NOT NULL REFERENCES project.project ON DELETE CASCADE,
    deployment_id uuid,
    actor_id uuid NOT NULL REFERENCES iam.app_user,
    plan_id uuid NOT NULL REFERENCES validation.qualification_plan(plan_id) ON DELETE CASCADE,
    basis text NOT NULL,
    kind text NOT NULL,
    request_key text NOT NULL,
    request_hash text NOT NULL,
    document jsonb NOT NULL,
    FOREIGN KEY (project_id, deployment_id) REFERENCES project.deployment(project_id, deployment_id) ON DELETE CASCADE,
    UNIQUE NULLS NOT DISTINCT (tenant_id, project_id, deployment_id, actor_id, request_key)
);
CREATE INDEX validation_handover_basis ON validation.handover_record (tenant_id, project_id, deployment_id, plan_id, basis, kind, handover_id DESC);

-- +goose Down
DROP TABLE validation.handover_record;
DROP TABLE validation.professional_suite_run;
DROP TABLE validation.professional_measurement;
DELETE FROM kickoff.job WHERE kind = 'lifecycle_suite';
ALTER TABLE kickoff.job DROP CONSTRAINT job_kind_check, DROP CONSTRAINT job_scope_check;
ALTER TABLE kickoff.job ADD CONSTRAINT job_kind_check CHECK
    (kind IN ('import','projection','knowledge_ingest','knowledge_pack','fabric','provision_boot','lifecycle_comparison'));
ALTER TABLE kickoff.job ADD CONSTRAINT job_scope_check CHECK
    ((kind IN ('import','projection','fabric','provision_boot','lifecycle_comparison') AND tenant_id IS NOT NULL AND project_id IS NOT NULL)
    OR (kind IN ('knowledge_ingest','knowledge_pack') AND tenant_id IS NULL AND project_id IS NULL));
