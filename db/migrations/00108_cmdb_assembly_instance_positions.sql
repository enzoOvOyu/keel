-- +goose Up
ALTER TABLE cmdb.assembly_template
  ADD COLUMN u_positions real[],
  ADD CONSTRAINT assembly_template_instance_positions CHECK (
    u_positions IS NULL OR (
      cardinality(u_positions) = quantity AND u_start IS NULL AND u_step IS NULL
      AND u_height IS NOT NULL AND array_position(u_positions, NULL) IS NULL
    )
  );

-- +goose Down
ALTER TABLE cmdb.assembly_template DROP COLUMN u_positions;
