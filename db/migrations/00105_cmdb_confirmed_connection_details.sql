-- +goose Up
ALTER TABLE cmdb.connection_period
 ADD COLUMN planning_network_purpose text,
 ADD COLUMN planning_fabric_id uuid,
 ADD COLUMN planning_fabric_type text,
 ADD COLUMN planning_optical_assembly jsonb,
 ADD CONSTRAINT connection_confirmed_plan_details CHECK (
   fact_state='planned' OR (planning_network_purpose IS NULL AND planning_optical_assembly IS NULL AND planning_fabric_id IS NULL AND planning_fabric_type IS NULL)
 );

-- +goose Down
ALTER TABLE cmdb.connection_period
 DROP CONSTRAINT connection_confirmed_plan_details,
 DROP COLUMN planning_network_purpose,
 DROP COLUMN planning_fabric_id,
 DROP COLUMN planning_fabric_type,
 DROP COLUMN planning_optical_assembly;
