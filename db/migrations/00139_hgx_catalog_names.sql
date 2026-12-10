-- +goose Up
-- Product identities survive reference updates. The program and adapter SKU belong to the variant/revision.
UPDATE cmdb.product_model
SET model_name = regexp_replace(model_name, ' (· RA-11859 reference server|NCP Reference Server)$', '')
WHERE catalog_scope = 'global' AND model_type = 'server'
  AND model_name IN ('NVIDIA HGX H100 NVL8 · RA-11859 reference server',
                     'NVIDIA HGX H200 NVL8 · RA-11859 reference server',
                     'NVIDIA HGX B200 NVL8 · RA-11859 reference server',
                     'NVIDIA HGX B300 NVL8 NCP Reference Server');

-- +goose Down
UPDATE cmdb.product_model
SET model_name = model_name || CASE WHEN model_name = 'NVIDIA HGX B300 NVL8'
                                    THEN ' NCP Reference Server' ELSE ' · RA-11859 reference server' END
WHERE model_id IN ('d37e237f-99de-4f5a-ab81-82d2ff650210', '443cc03b-e987-496d-affd-41bc08d32e66',
                   '7ba40b05-2c52-40a2-a249-f6cc41bcf069', '314de043-1fc8-4e8d-b375-2da513cc7d8c')
  AND model_name IN ('NVIDIA HGX H100 NVL8', 'NVIDIA HGX H200 NVL8', 'NVIDIA HGX B200 NVL8', 'NVIDIA HGX B300 NVL8');
