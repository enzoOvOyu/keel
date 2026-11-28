-- +goose Up
-- Keep the result available after the project and its membership have been removed.
CREATE TABLE project.deletion (
    project_id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    requested_by uuid NOT NULL,
    expected_revision bigint NOT NULL,
    request_id text NOT NULL,
    requested_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','succeeded','failed'))
);
CREATE INDEX project_deletion_pending ON project.deletion (requested_at, project_id) WHERE status='pending';

-- +goose Down
DROP TABLE project.deletion;
