-- +goose Up
ALTER TABLE cmdb.connection_period ADD COLUMN planning_roce_version smallint
    CHECK (planning_roce_version IS NULL OR (planning_roce_version = 2 AND fact_state = 'planned'));

-- +goose Down
ALTER TABLE cmdb.connection_period DROP COLUMN planning_roce_version;
