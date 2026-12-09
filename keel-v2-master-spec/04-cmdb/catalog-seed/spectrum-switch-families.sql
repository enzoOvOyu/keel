-- Run after publish-spectrum-switches.py. Reclassify the existing global models
-- in place so saved device bindings and BOM references retain their identities.
BEGIN;
CREATE TEMP TABLE spectrum_model_classification ON COMMIT DROP AS
SELECT DISTINCT m.model_id,m.manufacturer_id,i.switch_asic AS family
FROM cmdb.product_model m
JOIN cmdb.manufacturer vendor USING (manufacturer_id)
JOIN cmdb.model_revision r USING (model_id)
JOIN cmdb.infrastructure_profile i USING (model_revision_id)
WHERE vendor.name='NVIDIA' AND m.catalog_scope='global' AND m.model_type='switch'
  AND r.state='published' AND r.revision_label IN ('Spectrum 平台与参考端口 · 2026.12','Spectrum-6 ASIC 与端口规格 · 2026.12')
  AND i.switch_asic IN ('NVIDIA Spectrum-6','NVIDIA Spectrum-4','NVIDIA Spectrum-3','NVIDIA Spectrum-1');
INSERT INTO cmdb.product_family(family_id,manufacturer_id,name,catalog_scope)
SELECT gen_random_uuid(),manufacturer_id,family,'global'
FROM (SELECT DISTINCT manufacturer_id,family FROM spectrum_model_classification) f
ON CONFLICT (owner_scope,manufacturer_id,name) DO NOTHING;
UPDATE cmdb.product_model m SET family_id=f.family_id
FROM spectrum_model_classification c JOIN cmdb.product_family f
 ON f.manufacturer_id=c.manufacturer_id AND f.name=c.family AND f.catalog_scope='global'
WHERE m.model_id=c.model_id AND m.family_id IS DISTINCT FROM f.family_id;
COMMIT;
