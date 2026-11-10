-- +goose Up
CREATE TABLE cmdb.asset_retirement (
    tenant_id uuid NOT NULL,
    asset_id uuid NOT NULL,
    aggregate_revision bigint NOT NULL,
    previous_state text NOT NULL,
    reason text NOT NULL CHECK (btrim(reason) <> ''),
    effective_at timestamptz NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT now(),
    actor_id uuid NOT NULL REFERENCES iam.app_user(user_id),
    PRIMARY KEY (tenant_id, asset_id),
    FOREIGN KEY (tenant_id, asset_id) REFERENCES cmdb.asset(tenant_id,ci_id),
    CHECK (effective_at <= recorded_at)
);
-- +goose StatementBegin
CREATE FUNCTION cmdb.preserve_asset_retirement() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'Asset retirement evidence is immutable' USING ERRCODE='23514';
END $$;
-- +goose StatementEnd
CREATE TRIGGER preserve_asset_retirement BEFORE UPDATE OR DELETE ON cmdb.asset_retirement
FOR EACH ROW EXECUTE FUNCTION cmdb.preserve_asset_retirement();

-- +goose Down
DO $$ BEGIN RAISE EXCEPTION 'Retirement evidence must not be discarded'; END $$;
