-- Reference manufacturer seed only: the current manufacturer contract is read-only.
-- Specifications, review and publication use the existing CMDB Domain APIs.
INSERT INTO cmdb.manufacturer(manufacturer_id,name,normalized_name,website)
VALUES('e643fd97-9557-57c1-8cf4-fd42cab34360','FS','fs','https://www.fs.com')
ON CONFLICT(normalized_name) DO NOTHING;
