-- +goose Up
INSERT INTO cmdb.manufacturer (manufacturer_id, name, normalized_name, website)
VALUES ('a4a1b14b-822b-44ec-91ed-1446508d30b5', 'Corning', 'corning', 'https://www.corning.com/')
ON CONFLICT (normalized_name) DO NOTHING;

-- +goose Down
DELETE FROM cmdb.manufacturer AS manufacturer
WHERE manufacturer_id = 'a4a1b14b-822b-44ec-91ed-1446508d30b5'
  AND NOT EXISTS (SELECT 1 FROM cmdb.product_model WHERE manufacturer_id = manufacturer.manufacturer_id)
  AND NOT EXISTS (SELECT 1 FROM cmdb.product_family WHERE manufacturer_id = manufacturer.manufacturer_id);
