-- +goose Up
ALTER TABLE kickoff.job DROP CONSTRAINT job_kind_check, DROP CONSTRAINT job_scope_check;
ALTER TABLE kickoff.job ADD CONSTRAINT job_kind_check CHECK
    (kind IN ('import','projection','knowledge_ingest','knowledge_pack','fabric','provision_boot','provision_baseline','provision_implementation','lifecycle_comparison','lifecycle_suite'));
ALTER TABLE kickoff.job ADD CONSTRAINT job_scope_check CHECK
    ((kind IN ('import','projection','fabric','provision_boot','provision_baseline','provision_implementation','lifecycle_comparison','lifecycle_suite') AND tenant_id IS NOT NULL AND project_id IS NOT NULL)
    OR (kind IN ('knowledge_ingest','knowledge_pack') AND tenant_id IS NULL AND project_id IS NULL));

-- NULL runtime denotes a historical, single-dispatch task.
ALTER TABLE provision.implementation_run ADD COLUMN runtime jsonb, ADD COLUMN generation bigint NOT NULL DEFAULT 0;
CREATE TABLE provision.implementation_round (
    round_id uuid PRIMARY KEY,
    run_id uuid NOT NULL REFERENCES provision.implementation_run(run_id) ON DELETE CASCADE,
    stage text NOT NULL,
    round_number int NOT NULL,
    phase text NOT NULL,
    attempt int NOT NULL,
    targets uuid[] NOT NULL,
    flow_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    ended_at timestamptz,
    results jsonb NOT NULL DEFAULT '{}'::jsonb
);
CREATE INDEX provision_round_run_time ON provision.implementation_round(run_id,created_at,round_id);
CREATE TABLE provision.implementation_active_host (
    asset_id uuid PRIMARY KEY,
    run_id uuid NOT NULL REFERENCES provision.implementation_run(run_id) ON DELETE CASCADE
);

-- +goose Down
DROP TABLE provision.implementation_active_host,provision.implementation_round;
ALTER TABLE provision.implementation_run DROP COLUMN runtime, DROP COLUMN generation;
ALTER TABLE kickoff.job DROP CONSTRAINT job_kind_check,DROP CONSTRAINT job_scope_check;
ALTER TABLE kickoff.job ADD CONSTRAINT job_kind_check CHECK
    (kind IN ('import','projection','knowledge_ingest','knowledge_pack','fabric','provision_boot','provision_baseline','lifecycle_comparison','lifecycle_suite'));
ALTER TABLE kickoff.job ADD CONSTRAINT job_scope_check CHECK
    ((kind IN ('import','projection','fabric','provision_boot','provision_baseline','lifecycle_comparison','lifecycle_suite') AND tenant_id IS NOT NULL AND project_id IS NOT NULL)
    OR (kind IN ('knowledge_ingest','knowledge_pack') AND tenant_id IS NULL AND project_id IS NULL));
