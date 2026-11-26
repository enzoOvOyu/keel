-- +goose Up
ALTER TABLE cmdb.connection_period
 ADD COLUMN planning_unit text,
 ADD COLUMN planning_compute_pod text,
 ADD COLUMN planning_line_rate_bps bigint,
 ADD COLUMN planning_endpoint_a_affinity jsonb,
 ADD CONSTRAINT connection_compute_planning_check CHECK (
   (planning_line_rate_bps IS NULL OR planning_line_rate_bps > 0)
   AND (fact_state='planned' OR
     (planning_unit IS NULL AND planning_compute_pod IS NULL AND planning_line_rate_bps IS NULL AND planning_endpoint_a_affinity IS NULL))
 );

-- +goose Down
ALTER TABLE cmdb.connection_period
 DROP CONSTRAINT connection_compute_planning_check,
 DROP COLUMN planning_unit,
 DROP COLUMN planning_compute_pod,
 DROP COLUMN planning_line_rate_bps,
 DROP COLUMN planning_endpoint_a_affinity;
