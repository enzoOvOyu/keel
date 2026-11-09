-- +goose Up
ALTER TABLE cmdb.product_model ADD COLUMN model_type text NOT NULL DEFAULT 'other' CHECK(model_type IN('server','switch','rack','gpu','baseboard','rack_scale_system','pdu','ups','other'));
UPDATE cmdb.product_model m SET model_type=c.category FROM(SELECT model_id,min(CASE entity_scope WHEN 'server_system' THEN 'server' WHEN 'gpu_component' THEN 'gpu' WHEN 'switch_system' THEN 'switch' WHEN 'baseboard' THEN 'baseboard' WHEN 'rack_scale_system' THEN 'rack_scale_system' WHEN 'rack' THEN 'rack' WHEN 'pdu' THEN 'pdu' WHEN 'ups' THEN 'ups' ELSE 'other' END) category FROM cmdb.model_variant GROUP BY model_id HAVING count(DISTINCT entity_scope)=1)c WHERE c.model_id=m.model_id;
ALTER TABLE cmdb.infrastructure_profile DROP CONSTRAINT infrastructure_profile_category_check;
ALTER TABLE cmdb.infrastructure_profile ADD CONSTRAINT infrastructure_profile_category_check CHECK(category IN('server','switch','rack','gpu','baseboard','rack_scale_system','pdu','ups','other'));
-- +goose StatementBegin
CREATE FUNCTION cmdb.enforce_model_category() RETURNS trigger LANGUAGE plpgsql AS $$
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
CREATE TRIGGER product_model_category BEFORE UPDATE ON cmdb.product_model FOR EACH ROW EXECUTE FUNCTION cmdb.enforce_model_category();
CREATE TRIGGER model_variant_category BEFORE INSERT OR UPDATE ON cmdb.model_variant FOR EACH ROW EXECUTE FUNCTION cmdb.enforce_model_category();
CREATE TRIGGER infrastructure_model_category BEFORE INSERT OR UPDATE ON cmdb.infrastructure_profile FOR EACH ROW EXECUTE FUNCTION cmdb.enforce_model_category();
-- +goose Down
DROP TRIGGER infrastructure_model_category ON cmdb.infrastructure_profile;
DROP TRIGGER model_variant_category ON cmdb.model_variant;
DROP TRIGGER product_model_category ON cmdb.product_model;
DROP FUNCTION cmdb.enforce_model_category();
ALTER TABLE cmdb.product_model DROP COLUMN model_type;
