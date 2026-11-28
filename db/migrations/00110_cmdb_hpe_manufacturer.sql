-- +goose Up
INSERT INTO cmdb.manufacturer (manufacturer_id, name, normalized_name, website)
VALUES ('604cb162-9b29-4845-8ce7-45ea36f53960', 'Hewlett Packard Enterprise', 'hewlett packard enterprise', 'https://www.hpe.com/')
ON CONFLICT (normalized_name) DO NOTHING;

-- +goose Down
DELETE FROM cmdb.manufacturer AS manufacturer
WHERE manufacturer_id = '604cb162-9b29-4845-8ce7-45ea36f53960'
  AND NOT EXISTS (SELECT 1 FROM cmdb.product_model WHERE manufacturer_id = manufacturer.manufacturer_id)
  AND NOT EXISTS (SELECT 1 FROM cmdb.product_family WHERE manufacturer_id = manufacturer.manufacturer_id);
