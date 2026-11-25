-- +goose Up
CREATE TABLE validation.field_test_evidence (
 evidence_id uuid PRIMARY KEY,
 tenant_id uuid NOT NULL REFERENCES iam.tenant,
 project_id uuid NOT NULL REFERENCES project.project ON DELETE CASCADE,
 deployment_id uuid,
 planning_revision_id uuid NOT NULL,
 actual_revision_id uuid NOT NULL,
 reviewed_by uuid NOT NULL REFERENCES iam.app_user,
 request_key text NOT NULL,
 request_hash text NOT NULL,
 document jsonb NOT NULL,
 artifact_bytes bytea NOT NULL CHECK (octet_length(artifact_bytes) BETWEEN 1 AND 65536),
 reviewed_at timestamptz NOT NULL,
 FOREIGN KEY (project_id,deployment_id) REFERENCES project.deployment(project_id,deployment_id) ON DELETE CASCADE,
 UNIQUE NULLS NOT DISTINCT (tenant_id,project_id,deployment_id,reviewed_by,request_key)
);
CREATE INDEX validation_field_test_scope ON validation.field_test_evidence
 (tenant_id,project_id,deployment_id,planning_revision_id,evidence_id DESC);

-- +goose Down
DROP TABLE validation.field_test_evidence;
