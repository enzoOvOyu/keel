-- +goose Up
CREATE TABLE fabric.engineering_dispatch (
    dispatch_id uuid PRIMARY KEY,
    changeset_id uuid NOT NULL REFERENCES fabric.configuration_changeset,
    actor_id uuid NOT NULL REFERENCES iam.app_user,
    payload jsonb NOT NULL,
    flows_batch_id uuid REFERENCES flows.script_batch
);
CREATE INDEX engineering_dispatch_changeset ON fabric.engineering_dispatch(changeset_id);

-- +goose Down
DROP TABLE fabric.engineering_dispatch;
