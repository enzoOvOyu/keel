-- +goose Up
-- Extend the existing shared field. Do not create a parallel classification or alter CI/Revision identities.
ALTER TABLE cmdb.product_model DROP CONSTRAINT product_model_model_type_check;
ALTER TABLE cmdb.product_model ADD CONSTRAINT product_model_model_type_check CHECK(model_type IN('server','switch','rack','gpu','baseboard','rack_scale_system','pdu','ups','storage','cable','optic','adapter','power_shelf','patch_panel','cpu','memory','nic','hca','dpu','nvswitch','pcie_switch','drive','storage_controller','psu','fan','board','tray_module','other'));
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cmdb.enforce_model_category() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE category text; expected_scope text;
BEGIN
 IF TG_TABLE_NAME='product_model' THEN
  IF NEW.model_type<>OLD.model_type THEN RAISE EXCEPTION 'Model category is immutable'; END IF; RETURN NEW;
 END IF;
 IF TG_TABLE_NAME='model_variant' THEN
  SELECT model_type INTO category FROM cmdb.product_model WHERE model_id=NEW.model_id;
  expected_scope:=CASE category WHEN 'server' THEN 'server_system' WHEN 'gpu' THEN 'gpu_component' WHEN 'switch' THEN 'switch_system' ELSE category END;
  IF category<>'other' AND NEW.entity_scope<>expected_scope THEN RAISE EXCEPTION 'Configuration category must inherit model category'; END IF;
 ELSE
  SELECT m.model_type INTO category FROM cmdb.product_model m JOIN cmdb.model_revision r USING(model_id) WHERE r.model_revision_id=NEW.model_revision_id;
  IF category IN('storage','cable','optic','adapter','power_shelf','patch_panel','cpu','memory','nic','hca','dpu','nvswitch','pcie_switch','drive','storage_controller','psu','fan','board','tray_module') THEN category:='other'; END IF;
  IF category<>'other' AND NEW.category<>category THEN RAISE EXCEPTION 'Profile category must inherit model category'; END IF;
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
-- One-time correction from explicit scopes/product kinds only. Ambiguous products stay other.
ALTER TABLE cmdb.product_model DISABLE TRIGGER product_model_category;
WITH facts AS (
 SELECT m.model_id,count(DISTINCT kind) AS kinds,min(kind) AS kind FROM cmdb.product_model m
 JOIN cmdb.model_variant v ON v.model_id=m.model_id
 LEFT JOIN LATERAL(SELECT extensions FROM cmdb.model_revision WHERE variant_id=v.variant_id ORDER BY created_at DESC,model_revision_id DESC LIMIT 1) r ON true
 CROSS JOIN LATERAL(SELECT CASE WHEN v.entity_scope IN('cable','optic','adapter','storage','power_shelf','patch_panel','cpu','memory','nic','hca','dpu','nvswitch','pcie_switch','drive','storage_controller','psu','fan','board','tray_module') THEN v.entity_scope
 WHEN r.extensions->>'product_kind' IN('cable','optic','adapter') AND v.entity_scope IN('other',r.extensions->>'product_kind') THEN r.extensions->>'product_kind' ELSE 'other' END AS kind) k
 WHERE m.model_type='other' GROUP BY m.model_id
)
UPDATE cmdb.product_model m SET model_type=f.kind FROM facts f WHERE m.model_id=f.model_id AND f.kinds=1;
ALTER TABLE cmdb.product_model ENABLE TRIGGER product_model_category;
CREATE INDEX model_catalog_model_type ON cmdb.product_model(model_type,model_name,model_id);

-- +goose Down
DROP INDEX cmdb.model_catalog_model_type;
ALTER TABLE cmdb.product_model DISABLE TRIGGER product_model_category;
UPDATE cmdb.product_model SET model_type='other' WHERE model_type IN('storage','cable','optic','adapter','power_shelf','patch_panel','cpu','memory','nic','hca','dpu','nvswitch','pcie_switch','drive','storage_controller','psu','fan','board','tray_module');
ALTER TABLE cmdb.product_model ENABLE TRIGGER product_model_category;
ALTER TABLE cmdb.product_model DROP CONSTRAINT product_model_model_type_check;
ALTER TABLE cmdb.product_model ADD CONSTRAINT product_model_model_type_check CHECK(model_type IN('server','switch','rack','gpu','baseboard','rack_scale_system','pdu','ups','other'));
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cmdb.enforce_model_category() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE category text; expected_scope text;
BEGIN
 IF TG_TABLE_NAME='product_model' THEN
  IF NEW.model_type<>OLD.model_type THEN RAISE EXCEPTION 'Model category is immutable'; END IF; RETURN NEW;
 END IF;
 IF TG_TABLE_NAME='model_variant' THEN
  SELECT model_type INTO category FROM cmdb.product_model WHERE model_id=NEW.model_id;
  expected_scope:=CASE category WHEN 'server' THEN 'server_system' WHEN 'gpu' THEN 'gpu_component' WHEN 'switch' THEN 'switch_system' ELSE category END;
  IF category<>'other' AND NEW.entity_scope<>expected_scope THEN RAISE EXCEPTION 'Configuration category must inherit model category'; END IF;
 ELSE
  SELECT m.model_type INTO category FROM cmdb.product_model m JOIN cmdb.model_revision r USING(model_id) WHERE r.model_revision_id=NEW.model_revision_id;
  IF category<>'other' AND NEW.category<>category THEN RAISE EXCEPTION 'Profile category must inherit model category'; END IF;
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
