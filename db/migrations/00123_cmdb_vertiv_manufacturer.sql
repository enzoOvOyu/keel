-- +goose Up
INSERT INTO cmdb.manufacturer (manufacturer_id, name, normalized_name, website)
VALUES ('7f1a47cc-12f9-4afa-bbcd-f3ccf8f7776f', 'Vertiv', 'vertiv', 'https://www.vertiv.com/')
ON CONFLICT (normalized_name) DO NOTHING;

-- +goose Down
DELETE FROM cmdb.manufacturer AS manufacturer
WHERE manufacturer_id = '7f1a47cc-12f9-4afa-bbcd-f3ccf8f7776f'
  AND NOT EXISTS (SELECT 1 FROM cmdb.product_model WHERE manufacturer_id = manufacturer.manufacturer_id)
  AND NOT EXISTS (SELECT 1 FROM cmdb.product_family WHERE manufacturer_id = manufacturer.manufacturer_id);
