-- Controlled catalog reference identity only; no asset/model/revision writes.
-- Existing manufacturer HTTP contract is read-only. Apply once before API publication.
-- Source: https://www.eaton.com/ ; catalog governance §9.
BEGIN;
INSERT INTO cmdb.manufacturer(manufacturer_id,name,normalized_name,website)
VALUES ('baf45336-90f0-52c1-b8a3-1082571f5bbc','Eaton','eaton','https://www.eaton.com/')
ON CONFLICT (normalized_name) DO NOTHING;
COMMIT;
