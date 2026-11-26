-- +goose Up
ALTER TABLE cmdb.connection_period
 ADD COLUMN planning_network_group text,
 ADD COLUMN planning_plane text,
 ADD COLUMN planning_rail text,
 ADD COLUMN planning_bond_id uuid,
 ADD COLUMN planning_bond_owner_id uuid,
 ADD COLUMN planning_bond_member_count integer,
 ADD CONSTRAINT connection_planning_layer CHECK (
  fact_state='planned' OR (planning_network_group IS NULL AND planning_plane IS NULL AND planning_rail IS NULL AND planning_bond_id IS NULL)
 ),
 ADD CONSTRAINT connection_planning_bond CHECK (
  (planning_bond_id IS NULL AND planning_bond_owner_id IS NULL AND planning_bond_member_count IS NULL)
  OR (planning_bond_id IS NOT NULL AND planning_bond_owner_id IS NOT NULL
      AND planning_bond_owner_id IN(owner_asset_a_id,owner_asset_b_id)
      AND planning_bond_member_count IS NOT NULL AND planning_bond_member_count>=2)
 );

-- +goose Down
ALTER TABLE cmdb.connection_period
 DROP CONSTRAINT connection_planning_layer, DROP CONSTRAINT connection_planning_bond,
 DROP COLUMN planning_network_group, DROP COLUMN planning_plane, DROP COLUMN planning_rail,
 DROP COLUMN planning_bond_id, DROP COLUMN planning_bond_owner_id, DROP COLUMN planning_bond_member_count;
