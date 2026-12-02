-- +goose Up
CREATE TABLE provision.implementation_plan (
    plan_id uuid PRIMARY KEY,
    batch_id uuid NOT NULL REFERENCES provision.install_batch(batch_id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    groups jsonb NOT NULL
);
CREATE INDEX provision_implementation_plan_batch ON provision.implementation_plan(batch_id,created_at DESC);
CREATE TABLE provision.implementation_run (
    run_id uuid PRIMARY KEY,
    plan_id uuid NOT NULL REFERENCES provision.implementation_plan(plan_id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    request_hash text NOT NULL,
    flow_id uuid,
    script text NOT NULL,
    nodes jsonb NOT NULL
);
CREATE INDEX provision_implementation_run_plan ON provision.implementation_run(plan_id,created_at DESC);

-- +goose Down
DROP TABLE provision.implementation_run;
DROP TABLE provision.implementation_plan;
