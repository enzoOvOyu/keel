-- +goose Up
-- Project-scoped ZTP intent; native Kea remains the DHCP/lease authority.
CREATE TABLE fabric.ztp_environment (
 workspace_id uuid PRIMARY KEY REFERENCES fabric.workspace(workspace_id),
 revision bigint NOT NULL CHECK(revision>0),
 settings jsonb NOT NULL CHECK(jsonb_typeof(settings)='object'),
 updated_at timestamptz NOT NULL DEFAULT now()
);
-- +goose Down
DROP TABLE fabric.ztp_environment;
