-- +goose Up
ALTER TABLE cmdb.network_port_period
 ADD COLUMN planning_topology jsonb,
 ADD CONSTRAINT network_port_planning_topology CHECK (planning_topology IS NULL OR fact_state='planned');

-- +goose Down
ALTER TABLE cmdb.network_port_period DROP CONSTRAINT network_port_planning_topology, DROP COLUMN planning_topology;
