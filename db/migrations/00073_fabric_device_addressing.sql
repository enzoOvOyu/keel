-- +goose Up
-- Fabric-owned typed configuration goals; not a second IPAM allocation registry.
ALTER TABLE fabric.device_preparation ADD COLUMN addressing jsonb CHECK(addressing IS NULL OR jsonb_typeof(addressing)='array');
ALTER TABLE fabric.task_target ADD COLUMN engineering_result jsonb CHECK(engineering_result IS NULL OR jsonb_typeof(engineering_result)='object');
-- +goose Down
ALTER TABLE fabric.task_target DROP COLUMN engineering_result;
ALTER TABLE fabric.device_preparation DROP COLUMN addressing;
