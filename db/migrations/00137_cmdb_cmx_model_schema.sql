-- +goose Up
-- Keep the common catalog fields available on an independently qualified CMX chassis revision.
INSERT INTO cmdb.model_extension_schema(schema_id,name,version,catalog_scope,definition,source_ref)
SELECT 'cd616ff4-8dcc-4377-b296-814888aef381', 'CMX storage chassis', '1.0.0', 'global',
       jsonb_set(definition, '{properties}', (definition->'properties') || '{
         "cmx_usable_tb":{"type":"number","exclusiveMinimum":0,"description":"Published usable decimal TB per configured chassis after protection."},
         "cmx_sustained_io_gbps":{"type":"number","exclusiveMinimum":0,"description":"Documented sustained storage I/O per chassis in Gb/s."}
       }'::jsonb),
       'NCP #1151654 p.48; values for a specific chassis require OEM configuration evidence'
FROM cmdb.model_extension_schema WHERE schema_id='79087e0b-6468-491f-bd87-a87bfc0713c7';

-- +goose Down
-- Published model revisions may already refer to this immutable schema.
SELECT 1;
