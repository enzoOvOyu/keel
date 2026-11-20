-- Official H3C reference identity; manufacturer HTTP is read-only. Models and revisions use CMDB API.
BEGIN;
INSERT INTO cmdb.manufacturer(manufacturer_id,name,normalized_name,website) VALUES('6cded2a6-2930-55a2-849e-6db030186b9e','H3C','h3c','https://www.h3c.com/') ON CONFLICT(normalized_name) DO NOTHING;
COMMIT;
