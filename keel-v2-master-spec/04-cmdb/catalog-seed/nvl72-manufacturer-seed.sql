-- Official manufacturer reference identity only; model and revision writes use CMDB API.
BEGIN;
INSERT INTO cmdb.manufacturer(manufacturer_id,name,normalized_name,website) VALUES('bca0e267-ef41-5f05-9652-de34212e5871','Supermicro','supermicro','https://www.supermicro.com/') ON CONFLICT(normalized_name) DO NOTHING;
COMMIT;
