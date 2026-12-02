-- +goose Up
-- These values share the exact immutable interface-state observation period.
-- NULL preserves the distinction between an unavailable probe and an empty kernel result.
ALTER TABLE cmdb.network_interface_state_period
 ADD COLUMN observed_cidrs inet[],
 ADD COLUMN observed_routes jsonb CHECK (jsonb_typeof(observed_routes)='array');
-- +goose Down
ALTER TABLE cmdb.network_interface_state_period DROP COLUMN observed_routes, DROP COLUMN observed_cidrs;
