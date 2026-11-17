-- +goose Up
-- Connection parameters belong to Fabric execution, not to the CMDB asset/IPAM model.
CREATE TABLE fabric.device_preparation (
 workspace_id uuid NOT NULL REFERENCES fabric.workspace(workspace_id),
 workspace_revision bigint NOT NULL,
 asset_id uuid NOT NULL REFERENCES cmdb.ci(ci_id),
 revision bigint NOT NULL DEFAULT 1,
 management_host text,
 ssh_username text,
 ssh_port integer CHECK(ssh_port BETWEEN 1 AND 65535),
 updated_by uuid NOT NULL REFERENCES iam.app_user(user_id),
 updated_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(workspace_id,workspace_revision,asset_id),
 FOREIGN KEY(workspace_id,workspace_revision) REFERENCES fabric.input_snapshot(workspace_id,revision)
);
-- +goose Down
DROP TABLE fabric.device_preparation;
