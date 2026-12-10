-- +goose Up
INSERT INTO cmdb.manufacturer (manufacturer_id, name, normalized_name, website)
VALUES ('db516826-69f3-4e17-b93f-e64443a57c14', 'NADDOD', 'naddod', 'https://www.naddod.com/')
ON CONFLICT (normalized_name) DO NOTHING;

-- +goose Down
DELETE FROM cmdb.manufacturer AS manufacturer
WHERE manufacturer_id = 'db516826-69f3-4e17-b93f-e64443a57c14'
  AND NOT EXISTS (SELECT 1 FROM cmdb.product_model WHERE manufacturer_id = manufacturer.manufacturer_id)
  AND NOT EXISTS (SELECT 1 FROM cmdb.product_family WHERE manufacturer_id = manufacturer.manufacturer_id);
