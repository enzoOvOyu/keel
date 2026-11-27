-- +goose Up
ALTER TABLE cmdb.infrastructure_profile
 DROP CONSTRAINT infrastructure_profile_check4,
 ADD CONSTRAINT infrastructure_profile_rack_geometry_scope CHECK (
   category IN ('rack','rack_scale_system') OR (
     rack_height_u IS NULL AND mounting_width_inches IS NULL AND usable_depth_mm IS NULL
     AND rail_depth_min_mm IS NULL AND rail_depth_max_mm IS NULL
     AND static_load_kg IS NULL AND dynamic_load_kg IS NULL
   )
 );

-- +goose Down
ALTER TABLE cmdb.infrastructure_profile
 DROP CONSTRAINT infrastructure_profile_rack_geometry_scope,
 ADD CONSTRAINT infrastructure_profile_check4 CHECK (
   category='rack' OR (
     rack_height_u IS NULL AND mounting_width_inches IS NULL AND usable_depth_mm IS NULL
     AND rail_depth_min_mm IS NULL AND rail_depth_max_mm IS NULL
     AND static_load_kg IS NULL AND dynamic_load_kg IS NULL
   )
 ) NOT VALID;
