-- Manufacturer HTTP is read-only. Model variants and revisions are published using the CMDB API.
BEGIN;
INSERT INTO cmdb.manufacturer(manufacturer_id,name,normalized_name,website) VALUES
 ('107b27a7-21ca-56ac-ba5a-2efc10b18f2c','DDN','ddn','https://www.ddn.com/'),
 ('ec59b54d-644e-560e-9a4b-66f7be900122','VAST Data','vast data','https://www.vastdata.com/'),
 ('f0d9a104-60e9-5ea0-81cc-3067bf74633d','Dell Technologies','dell technologies','https://www.dell.com/')
ON CONFLICT(normalized_name) DO NOTHING;
COMMIT;
