-- +goose Up
-- 全局目录命令不借用某个租户作为伪造的全局作用域。
ALTER TABLE cmdb.command_receipt DROP CONSTRAINT command_receipt_pkey;
ALTER TABLE cmdb.command_receipt ALTER COLUMN tenant_id DROP NOT NULL;
ALTER TABLE cmdb.command_receipt ADD COLUMN scope text NOT NULL DEFAULT 'tenant' CHECK(scope IN('tenant','global')),
 ADD COLUMN owner_scope uuid GENERATED ALWAYS AS(coalesce(tenant_id,'00000000-0000-0000-0000-000000000000'::uuid)) STORED,
 ADD CHECK((scope='tenant' AND tenant_id IS NOT NULL) OR(scope='global' AND tenant_id IS NULL)),
 ADD PRIMARY KEY(owner_scope,actor_id,operation,idempotency_key);
CREATE TABLE cmdb.manufacturer (
 manufacturer_id uuid PRIMARY KEY,name text NOT NULL,normalized_name text NOT NULL UNIQUE,website text
);
CREATE TABLE cmdb.product_family (
 family_id uuid PRIMARY KEY,manufacturer_id uuid NOT NULL REFERENCES cmdb.manufacturer,
 name text NOT NULL,catalog_scope text NOT NULL CHECK(catalog_scope IN('global','tenant')),tenant_id uuid REFERENCES iam.tenant,
 owner_scope uuid GENERATED ALWAYS AS(coalesce(tenant_id,'00000000-0000-0000-0000-000000000000'::uuid)) STORED,
 CHECK((catalog_scope='global' AND tenant_id IS NULL) OR(catalog_scope='tenant' AND tenant_id IS NOT NULL)),
 UNIQUE(owner_scope,manufacturer_id,name),UNIQUE(owner_scope,family_id)
);
CREATE TABLE cmdb.product_model (
 model_id uuid PRIMARY KEY,manufacturer_id uuid NOT NULL REFERENCES cmdb.manufacturer,family_id uuid,
 model_name text NOT NULL CHECK(btrim(model_name)<>''),description text NOT NULL DEFAULT '',
 catalog_scope text NOT NULL CHECK(catalog_scope IN('global','tenant')),tenant_id uuid REFERENCES iam.tenant,
 owner_scope uuid GENERATED ALWAYS AS(coalesce(tenant_id,'00000000-0000-0000-0000-000000000000'::uuid)) STORED,
 created_at timestamptz NOT NULL DEFAULT now(),
 CHECK((catalog_scope='global' AND tenant_id IS NULL) OR(catalog_scope='tenant' AND tenant_id IS NOT NULL)),
 UNIQUE(owner_scope,model_id),UNIQUE(owner_scope,manufacturer_id,model_name),
 FOREIGN KEY(owner_scope,family_id) REFERENCES cmdb.product_family(owner_scope,family_id)
);
CREATE TABLE cmdb.model_variant (
 variant_id uuid PRIMARY KEY,model_id uuid NOT NULL,name text NOT NULL CHECK(btrim(name)<>''),
 form_factor text,configuration_key text NOT NULL DEFAULT '',entity_scope text NOT NULL,
 catalog_scope text NOT NULL CHECK(catalog_scope IN('global','tenant')),tenant_id uuid REFERENCES iam.tenant,
 owner_scope uuid GENERATED ALWAYS AS(coalesce(tenant_id,'00000000-0000-0000-0000-000000000000'::uuid)) STORED,
 CHECK((catalog_scope='global' AND tenant_id IS NULL) OR(catalog_scope='tenant' AND tenant_id IS NOT NULL)),
 UNIQUE(owner_scope,model_id,variant_id),UNIQUE(model_id,name,configuration_key),
 FOREIGN KEY(owner_scope,model_id) REFERENCES cmdb.product_model(owner_scope,model_id)
);
CREATE TABLE cmdb.model_revision (
 model_revision_id uuid PRIMARY KEY,model_id uuid NOT NULL,variant_id uuid NOT NULL,revision_label text NOT NULL CHECK(btrim(revision_label)<>''),
 catalog_scope text NOT NULL CHECK(catalog_scope IN('global','tenant')),tenant_id uuid REFERENCES iam.tenant,
 owner_scope uuid GENERATED ALWAYS AS(coalesce(tenant_id,'00000000-0000-0000-0000-000000000000'::uuid)) STORED,
 state text NOT NULL DEFAULT 'draft' CHECK(state IN('draft','candidate','pending_review','published','deprecated')),
 u_height numeric CHECK(u_height>=0 AND mod(u_height,0.5)=0),width_mm numeric CHECK(width_mm>=0),height_mm numeric CHECK(height_mm>=0),depth_mm numeric CHECK(depth_mm>=0),weight_kg numeric CHECK(weight_kg>=0),power_w numeric CHECK(power_w>=0),
 gpu_memory_bytes bigint CHECK(gpu_memory_bytes>=0),gpu_form_factor text CHECK(gpu_form_factor IN('sxm','pcie','other')),mig_capable boolean,
 extensions jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(extensions)='object'),
 created_at timestamptz NOT NULL DEFAULT now(),created_by uuid REFERENCES iam.app_user,published_at timestamptz,published_by uuid REFERENCES iam.app_user,
 CHECK((catalog_scope='global' AND tenant_id IS NULL) OR(catalog_scope='tenant' AND tenant_id IS NOT NULL)),
 UNIQUE(owner_scope,model_revision_id),UNIQUE(model_id,variant_id,revision_label),
 FOREIGN KEY(owner_scope,model_id,variant_id) REFERENCES cmdb.model_variant(owner_scope,model_id,variant_id),
 CHECK(state<>'published' OR(published_at IS NOT NULL AND published_by IS NOT NULL))
);
CREATE INDEX model_catalog_search ON cmdb.product_model(owner_scope,model_name,model_id);
CREATE INDEX model_revision_order ON cmdb.model_revision(model_id,created_at DESC,model_revision_id);
CREATE TABLE cmdb.model_source_evidence (
 evidence_id uuid PRIMARY KEY,model_revision_id uuid NOT NULL REFERENCES cmdb.model_revision,
 catalog_scope text NOT NULL,tenant_id uuid REFERENCES iam.tenant,
 owner_scope uuid GENERATED ALWAYS AS(coalesce(tenant_id,'00000000-0000-0000-0000-000000000000'::uuid)) STORED,
 field_path text NOT NULL,source_url text NOT NULL,source_title text NOT NULL,source_revision text NOT NULL,
 applicable_variant_id uuid NOT NULL REFERENCES cmdb.model_variant,captured_at timestamptz NOT NULL,unit text,
 review_state text NOT NULL CHECK(review_state IN('draft','pending_review','approved','rejected')),
 reviewed_by uuid REFERENCES iam.app_user,reviewed_at timestamptz,
 CHECK((catalog_scope='global' AND tenant_id IS NULL) OR(catalog_scope='tenant' AND tenant_id IS NOT NULL)),
 FOREIGN KEY(owner_scope,model_revision_id) REFERENCES cmdb.model_revision(owner_scope,model_revision_id)
);
CREATE TABLE cmdb.component_template (
 model_revision_id uuid NOT NULL,template_path text NOT NULL,component_type text NOT NULL,
 component_model_revision_id uuid REFERENCES cmdb.model_revision,quantity integer NOT NULL CHECK(quantity>0),slot_template_ref text,
 catalog_scope text NOT NULL,tenant_id uuid REFERENCES iam.tenant,
 owner_scope uuid GENERATED ALWAYS AS(coalesce(tenant_id,'00000000-0000-0000-0000-000000000000'::uuid)) STORED,
 CHECK((catalog_scope='global' AND tenant_id IS NULL) OR(catalog_scope='tenant' AND tenant_id IS NOT NULL)),
 PRIMARY KEY(model_revision_id,template_path),FOREIGN KEY(owner_scope,model_revision_id) REFERENCES cmdb.model_revision(owner_scope,model_revision_id)
);
CREATE TABLE cmdb.slot_template (
 model_revision_id uuid NOT NULL,template_path text NOT NULL,slot_type text NOT NULL,slot_name text NOT NULL,capacity integer NOT NULL CHECK(capacity>0),supported_component_types text[] NOT NULL,
 catalog_scope text NOT NULL,tenant_id uuid REFERENCES iam.tenant,
 owner_scope uuid GENERATED ALWAYS AS(coalesce(tenant_id,'00000000-0000-0000-0000-000000000000'::uuid)) STORED,
 CHECK((catalog_scope='global' AND tenant_id IS NULL) OR(catalog_scope='tenant' AND tenant_id IS NOT NULL)),
 PRIMARY KEY(model_revision_id,template_path),FOREIGN KEY(owner_scope,model_revision_id) REFERENCES cmdb.model_revision(owner_scope,model_revision_id)
);
ALTER TABLE cmdb.component_template ADD FOREIGN KEY(model_revision_id,slot_template_ref) REFERENCES cmdb.slot_template(model_revision_id,template_path) DEFERRABLE INITIALLY DEFERRED;
CREATE TABLE cmdb.interface_template (
 model_revision_id uuid NOT NULL,template_path text NOT NULL,component_template_ref text,
 name text NOT NULL,interface_kind text NOT NULL,network_purpose text NOT NULL,
 catalog_scope text NOT NULL,tenant_id uuid REFERENCES iam.tenant,
 owner_scope uuid GENERATED ALWAYS AS(coalesce(tenant_id,'00000000-0000-0000-0000-000000000000'::uuid)) STORED,
 CHECK((catalog_scope='global' AND tenant_id IS NULL) OR(catalog_scope='tenant' AND tenant_id IS NOT NULL)),
 PRIMARY KEY(model_revision_id,template_path),FOREIGN KEY(owner_scope,model_revision_id) REFERENCES cmdb.model_revision(owner_scope,model_revision_id),
 FOREIGN KEY(model_revision_id,component_template_ref) REFERENCES cmdb.component_template(model_revision_id,template_path) DEFERRABLE INITIALLY DEFERRED
);
CREATE TABLE cmdb.port_template (
 model_revision_id uuid NOT NULL,template_path text NOT NULL,component_template_ref text,
 name text NOT NULL,port_kind text NOT NULL,supported_speed_bps bigint[] NOT NULL,
 catalog_scope text NOT NULL,tenant_id uuid REFERENCES iam.tenant,
 owner_scope uuid GENERATED ALWAYS AS(coalesce(tenant_id,'00000000-0000-0000-0000-000000000000'::uuid)) STORED,
 CHECK((catalog_scope='global' AND tenant_id IS NULL) OR(catalog_scope='tenant' AND tenant_id IS NOT NULL)),
 PRIMARY KEY(model_revision_id,template_path),FOREIGN KEY(owner_scope,model_revision_id) REFERENCES cmdb.model_revision(owner_scope,model_revision_id),
 FOREIGN KEY(model_revision_id,component_template_ref) REFERENCES cmdb.component_template(model_revision_id,template_path) DEFERRABLE INITIALLY DEFERRED
);
-- 发布后的规格/模板/来源均不可变。修改必须创建新 Revision。
-- +goose StatementBegin
CREATE FUNCTION cmdb.protect_model_revision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF OLD.state IN('published','deprecated') THEN RAISE EXCEPTION 'published model revision is immutable' USING ERRCODE='23514'; END IF;
 IF TG_OP='DELETE' THEN RETURN OLD; END IF;
 IF NEW.model_id<>OLD.model_id OR NEW.variant_id<>OLD.variant_id OR NEW.catalog_scope<>OLD.catalog_scope OR NEW.tenant_id IS DISTINCT FROM OLD.tenant_id THEN
 RAISE EXCEPTION 'model revision identity is immutable' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER model_revision_immutable BEFORE UPDATE OR DELETE ON cmdb.model_revision FOR EACH ROW EXECUTE FUNCTION cmdb.protect_model_revision();
-- +goose StatementBegin
CREATE FUNCTION cmdb.protect_published_template() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE rev uuid; revision_state text;
BEGIN
 IF TG_OP='DELETE' THEN rev=OLD.model_revision_id; ELSE rev=NEW.model_revision_id; END IF;
 -- 与发布主记录的 UPDATE 串行，避免并发提交把模板追加到已发布版本。
 SELECT state INTO revision_state FROM cmdb.model_revision WHERE model_revision_id=rev FOR SHARE;
 IF revision_state IN('published','deprecated') THEN
 RAISE EXCEPTION 'published template is immutable' USING ERRCODE='23514'; END IF;
 IF TG_OP='UPDATE' AND OLD.model_revision_id<>NEW.model_revision_id THEN RAISE EXCEPTION 'template revision cannot be moved' USING ERRCODE='23514'; END IF;
 IF TG_OP='DELETE' THEN RETURN OLD; END IF;RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER source_immutable BEFORE INSERT OR UPDATE OR DELETE ON cmdb.model_source_evidence FOR EACH ROW EXECUTE FUNCTION cmdb.protect_published_template();
CREATE TRIGGER component_template_immutable BEFORE INSERT OR UPDATE OR DELETE ON cmdb.component_template FOR EACH ROW EXECUTE FUNCTION cmdb.protect_published_template();
CREATE TRIGGER slot_template_immutable BEFORE INSERT OR UPDATE OR DELETE ON cmdb.slot_template FOR EACH ROW EXECUTE FUNCTION cmdb.protect_published_template();
CREATE TRIGGER interface_template_immutable BEFORE INSERT OR UPDATE OR DELETE ON cmdb.interface_template FOR EACH ROW EXECUTE FUNCTION cmdb.protect_published_template();
CREATE TRIGGER port_template_immutable BEFORE INSERT OR UPDATE OR DELETE ON cmdb.port_template FOR EACH ROW EXECUTE FUNCTION cmdb.protect_published_template();
INSERT INTO iam.permission(code,scope) VALUES('platform.cmdb.models.manage','platform') ON CONFLICT DO NOTHING;
INSERT INTO iam.role_permission(role_id,permission_code) SELECT role_id,'platform.cmdb.models.manage' FROM iam.role WHERE protected AND name='Platform Admin' AND scope='platform' ON CONFLICT DO NOTHING;
INSERT INTO cmdb.manufacturer(manufacturer_id,name,normalized_name) VALUES
 ('8f8b27d8-b932-5bce-961f-06302b9c1ce2','NVIDIA','nvidia'),
 ('49c601c7-f2f0-510f-93e5-1c9fe9cf184c','Generic','generic');

-- Supplied catalog seed: 34fd3faa26a68bc7c21ce43735748f422a9c78eb434c2cfc16d31cba09322e77
-- 只导入来源明确的目录身份与直接可映射的字段，全部 draft；原文件是其余原始事实的证据。
INSERT INTO cmdb.product_family(family_id,manufacturer_id,name,catalog_scope) VALUES('10d98047-790c-5c21-992e-58614684e744','8f8b27d8-b932-5bce-961f-06302b9c1ce2','H200','global');
INSERT INTO cmdb.product_model(model_id,manufacturer_id,family_id,model_name,description,catalog_scope) VALUES('9d856060-0c27-5ba5-84cb-9f66d5d81292','8f8b27d8-b932-5bce-961f-06302b9c1ce2','10d98047-790c-5c21-992e-58614684e744','H200 Tensor Core GPU','GPU product facts only; not a complete server BOM.','global');
INSERT INTO cmdb.model_variant(variant_id,model_id,name,entity_scope,catalog_scope) VALUES('6fce6ac0-8cb1-5694-91ec-a8131b75bad3','9d856060-0c27-5ba5-84cb-9f66d5d81292','SXM','gpu_component','global');
INSERT INTO cmdb.model_revision(model_revision_id,model_id,variant_id,revision_label,catalog_scope,gpu_form_factor) VALUES('a7ff6748-6137-5b33-9e3c-666760586887','9d856060-0c27-5ba5-84cb-9f66d5d81292','6fce6ac0-8cb1-5694-91ec-a8131b75bad3','seed-34fd3faa26a6','global','sxm');
INSERT INTO cmdb.model_source_evidence(evidence_id,model_revision_id,catalog_scope,field_path,source_url,source_title,source_revision,applicable_variant_id,review_state,unit,captured_at) VALUES('67f827ee-419e-5792-9d4a-5a1312d924f2','a7ff6748-6137-5b33-9e3c-666760586887','global','identity.model','https://resources.nvidia.com/en-us-gpu-resources/hpc-datasheet-sc23','NVIDIA H200 GPU Datasheet','sha256:34fd3faa26a68bc7c21ce43735748f422a9c78eb434c2cfc16d31cba09322e77','6fce6ac0-8cb1-5694-91ec-a8131b75bad3','draft',NULL,now());
INSERT INTO cmdb.model_source_evidence(evidence_id,model_revision_id,catalog_scope,field_path,source_url,source_title,source_revision,applicable_variant_id,review_state,unit,captured_at) VALUES('36760f17-bd76-5133-a510-0bec0b0aca61','a7ff6748-6137-5b33-9e3c-666760586887','global','identity.variant','https://resources.nvidia.com/en-us-gpu-resources/hpc-datasheet-sc23','NVIDIA H200 GPU Datasheet','sha256:34fd3faa26a68bc7c21ce43735748f422a9c78eb434c2cfc16d31cba09322e77','6fce6ac0-8cb1-5694-91ec-a8131b75bad3','draft',NULL,now());
INSERT INTO cmdb.model_source_evidence(evidence_id,model_revision_id,catalog_scope,field_path,source_url,source_title,source_revision,applicable_variant_id,review_state,unit,captured_at) VALUES('c993bde7-3fcb-5cc0-a4fe-ae40dc551634','a7ff6748-6137-5b33-9e3c-666760586887','global','specification.gpu_form_factor','https://resources.nvidia.com/en-us-gpu-resources/hpc-datasheet-sc23','NVIDIA H200 GPU Datasheet','sha256:34fd3faa26a68bc7c21ce43735748f422a9c78eb434c2cfc16d31cba09322e77','6fce6ac0-8cb1-5694-91ec-a8131b75bad3','draft',NULL,now());
INSERT INTO cmdb.model_variant(variant_id,model_id,name,entity_scope,catalog_scope) VALUES('62d924ed-b6ff-5aee-ab14-2f4da7d359df','9d856060-0c27-5ba5-84cb-9f66d5d81292','NVL (PCIe)','gpu_component','global');
INSERT INTO cmdb.model_revision(model_revision_id,model_id,variant_id,revision_label,catalog_scope,gpu_form_factor) VALUES('6b837098-927c-5933-bcf1-a4918ffd81ea','9d856060-0c27-5ba5-84cb-9f66d5d81292','62d924ed-b6ff-5aee-ab14-2f4da7d359df','seed-34fd3faa26a6','global','pcie');
INSERT INTO cmdb.model_source_evidence(evidence_id,model_revision_id,catalog_scope,field_path,source_url,source_title,source_revision,applicable_variant_id,review_state,unit,captured_at) VALUES('0ee3fa45-b281-51e8-9e0e-a2d123071b69','6b837098-927c-5933-bcf1-a4918ffd81ea','global','identity.model','https://resources.nvidia.com/en-us-gpu-resources/hpc-datasheet-sc23','NVIDIA H200 GPU Datasheet','sha256:34fd3faa26a68bc7c21ce43735748f422a9c78eb434c2cfc16d31cba09322e77','62d924ed-b6ff-5aee-ab14-2f4da7d359df','draft',NULL,now());
INSERT INTO cmdb.model_source_evidence(evidence_id,model_revision_id,catalog_scope,field_path,source_url,source_title,source_revision,applicable_variant_id,review_state,unit,captured_at) VALUES('2425ca9e-bcb2-578f-8819-14753aa0e1e4','6b837098-927c-5933-bcf1-a4918ffd81ea','global','identity.variant','https://resources.nvidia.com/en-us-gpu-resources/hpc-datasheet-sc23','NVIDIA H200 GPU Datasheet','sha256:34fd3faa26a68bc7c21ce43735748f422a9c78eb434c2cfc16d31cba09322e77','62d924ed-b6ff-5aee-ab14-2f4da7d359df','draft',NULL,now());
INSERT INTO cmdb.model_source_evidence(evidence_id,model_revision_id,catalog_scope,field_path,source_url,source_title,source_revision,applicable_variant_id,review_state,unit,captured_at) VALUES('e53e1e7a-2fb5-57e2-823d-08cfbeac9746','6b837098-927c-5933-bcf1-a4918ffd81ea','global','specification.gpu_form_factor','https://resources.nvidia.com/en-us-gpu-resources/hpc-datasheet-sc23','NVIDIA H200 GPU Datasheet','sha256:34fd3faa26a68bc7c21ce43735748f422a9c78eb434c2cfc16d31cba09322e77','62d924ed-b6ff-5aee-ab14-2f4da7d359df','draft',NULL,now());
INSERT INTO cmdb.product_family(family_id,manufacturer_id,name,catalog_scope) VALUES('4c0068ac-fe1c-5a82-9b68-bcaaeffc8e1b','8f8b27d8-b932-5bce-961f-06302b9c1ce2','GB200','global');
INSERT INTO cmdb.product_model(model_id,manufacturer_id,family_id,model_name,description,catalog_scope) VALUES('e1225982-5eda-52e5-853b-8b6e37320a63','8f8b27d8-b932-5bce-961f-06302b9c1ce2','4c0068ac-fe1c-5a82-9b68-bcaaeffc8e1b','DGX GB200 NVL72','Documented DGX GB200 NVL72 reference configuration; do not assume all OEM rack variants are identical.','global');
INSERT INTO cmdb.model_variant(variant_id,model_id,name,entity_scope,catalog_scope) VALUES('7c9749cf-7d25-50ee-a96e-e3ca34a90d65','e1225982-5eda-52e5-853b-8b6e37320a63','NVL72 reference rack','rack_scale_system','global');
INSERT INTO cmdb.model_revision(model_revision_id,model_id,variant_id,revision_label,catalog_scope,gpu_form_factor) VALUES('99b6d629-8fe1-5715-9a10-94108cac7354','e1225982-5eda-52e5-853b-8b6e37320a63','7c9749cf-7d25-50ee-a96e-e3ca34a90d65','seed-34fd3faa26a6','global',NULL);
INSERT INTO cmdb.model_source_evidence(evidence_id,model_revision_id,catalog_scope,field_path,source_url,source_title,source_revision,applicable_variant_id,review_state,unit,captured_at) VALUES('09162f77-52af-56d7-8822-27ed78e723df','99b6d629-8fe1-5715-9a10-94108cac7354','global','identity.model','https://docs.nvidia.com/dgx/dgxgb200-user-guide/hardware.html','NVIDIA DGX GB Rack Scale Systems User Guide — Hardware','sha256:34fd3faa26a68bc7c21ce43735748f422a9c78eb434c2cfc16d31cba09322e77','7c9749cf-7d25-50ee-a96e-e3ca34a90d65','draft',NULL,now());
INSERT INTO cmdb.model_source_evidence(evidence_id,model_revision_id,catalog_scope,field_path,source_url,source_title,source_revision,applicable_variant_id,review_state,unit,captured_at) VALUES('ba9ca394-1619-575b-8189-0dfec988bff5','99b6d629-8fe1-5715-9a10-94108cac7354','global','identity.variant','https://docs.nvidia.com/dgx/dgxgb200-user-guide/hardware.html','NVIDIA DGX GB Rack Scale Systems User Guide — Hardware','sha256:34fd3faa26a68bc7c21ce43735748f422a9c78eb434c2cfc16d31cba09322e77','7c9749cf-7d25-50ee-a96e-e3ca34a90d65','draft',NULL,now());
INSERT INTO cmdb.product_family(family_id,manufacturer_id,name,catalog_scope) VALUES('7fb5a79d-2f59-5e04-950b-5f152981abd5','8f8b27d8-b932-5bce-961f-06302b9c1ce2','GB300','global');
INSERT INTO cmdb.product_model(model_id,manufacturer_id,family_id,model_name,description,catalog_scope) VALUES('55edc5af-bdd8-5c4c-8e25-fdebe6c5647c','8f8b27d8-b932-5bce-961f-06302b9c1ce2','7fb5a79d-2f59-5e04-950b-5f152981abd5','GB300 NVL72','Reference architecture facts; exact rack/OEM revision and power/cooling variants must be checked against delivered BOM.','global');
INSERT INTO cmdb.model_variant(variant_id,model_id,name,entity_scope,catalog_scope) VALUES('9a0bd277-f837-5e1e-af9b-83adb754df40','55edc5af-bdd8-5c4c-8e25-fdebe6c5647c','NVL72 reference rack','rack_scale_system','global');
INSERT INTO cmdb.model_revision(model_revision_id,model_id,variant_id,revision_label,catalog_scope,gpu_form_factor) VALUES('a5439c80-1a48-5938-8548-72b9307b2137','55edc5af-bdd8-5c4c-8e25-fdebe6c5647c','9a0bd277-f837-5e1e-af9b-83adb754df40','seed-34fd3faa26a6','global',NULL);
INSERT INTO cmdb.model_source_evidence(evidence_id,model_revision_id,catalog_scope,field_path,source_url,source_title,source_revision,applicable_variant_id,review_state,unit,captured_at) VALUES('f5e8ba4c-566a-5ebf-b6b6-9ac921ac1dc0','a5439c80-1a48-5938-8548-72b9307b2137','global','identity.model','https://docs.nvidia.com/dsx/ncp/software-reference-guide/data-center-architecture','NVIDIA DSX Data Center Architecture and GB300 NVL72 System Components','sha256:34fd3faa26a68bc7c21ce43735748f422a9c78eb434c2cfc16d31cba09322e77','9a0bd277-f837-5e1e-af9b-83adb754df40','draft',NULL,now());
INSERT INTO cmdb.model_source_evidence(evidence_id,model_revision_id,catalog_scope,field_path,source_url,source_title,source_revision,applicable_variant_id,review_state,unit,captured_at) VALUES('81956ab7-8a1e-5007-b0f2-b3f72bb48bf1','a5439c80-1a48-5938-8548-72b9307b2137','global','identity.variant','https://docs.nvidia.com/dsx/ncp/software-reference-guide/data-center-architecture','NVIDIA DSX Data Center Architecture and GB300 NVL72 System Components','sha256:34fd3faa26a68bc7c21ce43735748f422a9c78eb434c2cfc16d31cba09322e77','9a0bd277-f837-5e1e-af9b-83adb754df40','draft',NULL,now());
INSERT INTO cmdb.product_family(family_id,manufacturer_id,name,catalog_scope) VALUES('f6eda44d-ace3-5290-99c7-9ee52b8cb0f4','8f8b27d8-b932-5bce-961f-06302b9c1ce2','HGX B300','global');
INSERT INTO cmdb.product_model(model_id,manufacturer_id,family_id,model_name,description,catalog_scope) VALUES('877a582b-5ba2-5997-ae45-16f8e58e00ec','8f8b27d8-b932-5bce-961f-06302b9c1ce2','f6eda44d-ace3-5290-99c7-9ee52b8cb0f4','HGX B300 Baseboard','Baseboard-level facts only; does not define complete OEM server chassis, CPU, memory, PSU or slot BOM.','global');
INSERT INTO cmdb.model_variant(variant_id,model_id,name,entity_scope,catalog_scope) VALUES('c2492c48-0224-5f5c-8e43-f2886737676c','877a582b-5ba2-5997-ae45-16f8e58e00ec','8-GPU SXM baseboard','baseboard','global');
INSERT INTO cmdb.model_revision(model_revision_id,model_id,variant_id,revision_label,catalog_scope,gpu_form_factor) VALUES('9cf2fae4-07aa-5e7e-86dd-574534f55552','877a582b-5ba2-5997-ae45-16f8e58e00ec','c2492c48-0224-5f5c-8e43-f2886737676c','seed-34fd3faa26a6','global',NULL);
INSERT INTO cmdb.model_source_evidence(evidence_id,model_revision_id,catalog_scope,field_path,source_url,source_title,source_revision,applicable_variant_id,review_state,unit,captured_at) VALUES('3566f92f-7d25-5670-b48e-52d582785387','9cf2fae4-07aa-5e7e-86dd-574534f55552','global','identity.model','https://docs.nvidia.com/enterprise-reference-architectures/whitepaper/hgx-servers-and-spectrum-x.pdf','NVIDIA HGX Servers and Spectrum-X Enterprise Reference Architecture','sha256:34fd3faa26a68bc7c21ce43735748f422a9c78eb434c2cfc16d31cba09322e77','c2492c48-0224-5f5c-8e43-f2886737676c','draft',NULL,now());
INSERT INTO cmdb.model_source_evidence(evidence_id,model_revision_id,catalog_scope,field_path,source_url,source_title,source_revision,applicable_variant_id,review_state,unit,captured_at) VALUES('8a49e661-5892-502c-b74d-8b39d163d033','9cf2fae4-07aa-5e7e-86dd-574534f55552','global','identity.variant','https://docs.nvidia.com/enterprise-reference-architectures/whitepaper/hgx-servers-and-spectrum-x.pdf','NVIDIA HGX Servers and Spectrum-X Enterprise Reference Architecture','sha256:34fd3faa26a68bc7c21ce43735748f422a9c78eb434c2cfc16d31cba09322e77','c2492c48-0224-5f5c-8e43-f2886737676c','draft',NULL,now());
INSERT INTO cmdb.product_family(family_id,manufacturer_id,name,catalog_scope) VALUES('a2843acd-2ded-579b-8f14-c69d55ccaafd','8f8b27d8-b932-5bce-961f-06302b9c1ce2','HGX B200','global');
INSERT INTO cmdb.product_model(model_id,manufacturer_id,family_id,model_name,description,catalog_scope) VALUES('d3944ba0-c16d-589a-a2d5-61ac6daf3f73','8f8b27d8-b932-5bce-961f-06302b9c1ce2','a2843acd-2ded-579b-8f14-c69d55ccaafd','HGX B200 Baseboard','Baseboard reference facts; does not define all OEM chassis and server components.','global');
INSERT INTO cmdb.model_variant(variant_id,model_id,name,entity_scope,catalog_scope) VALUES('135f1105-b872-5dbd-b418-ba4696b3705a','d3944ba0-c16d-589a-a2d5-61ac6daf3f73','8-GPU SXM baseboard','baseboard','global');
INSERT INTO cmdb.model_revision(model_revision_id,model_id,variant_id,revision_label,catalog_scope,gpu_form_factor) VALUES('2a7e7ca1-6a6c-587b-bca4-a0023c280762','d3944ba0-c16d-589a-a2d5-61ac6daf3f73','135f1105-b872-5dbd-b418-ba4696b3705a','seed-34fd3faa26a6','global',NULL);
INSERT INTO cmdb.model_source_evidence(evidence_id,model_revision_id,catalog_scope,field_path,source_url,source_title,source_revision,applicable_variant_id,review_state,unit,captured_at) VALUES('97758a4d-0576-58bd-9208-e9f71f95adf1','2a7e7ca1-6a6c-587b-bca4-a0023c280762','global','identity.model','https://docs.nvidia.com/enterprise-reference-architectures/hgx-ai-factory-h100-h200-b200/latest/components.html','NVIDIA HGX AI Factory H100/H200/B200 — Components','sha256:34fd3faa26a68bc7c21ce43735748f422a9c78eb434c2cfc16d31cba09322e77','135f1105-b872-5dbd-b418-ba4696b3705a','draft',NULL,now());
INSERT INTO cmdb.model_source_evidence(evidence_id,model_revision_id,catalog_scope,field_path,source_url,source_title,source_revision,applicable_variant_id,review_state,unit,captured_at) VALUES('7b408af8-2e38-542d-96e1-ca7973ee763a','2a7e7ca1-6a6c-587b-bca4-a0023c280762','global','identity.variant','https://docs.nvidia.com/enterprise-reference-architectures/hgx-ai-factory-h100-h200-b200/latest/components.html','NVIDIA HGX AI Factory H100/H200/B200 — Components','sha256:34fd3faa26a68bc7c21ce43735748f422a9c78eb434c2cfc16d31cba09322e77','135f1105-b872-5dbd-b418-ba4696b3705a','draft',NULL,now());
INSERT INTO cmdb.product_family(family_id,manufacturer_id,name,catalog_scope) VALUES('f69cb003-a9da-5739-867d-9d83e1748c7f','8f8b27d8-b932-5bce-961f-06302b9c1ce2','DGX B200','global');
INSERT INTO cmdb.product_model(model_id,manufacturer_id,family_id,model_name,description,catalog_scope) VALUES('7b904901-3919-5db1-bf5d-418190ac78cb','8f8b27d8-b932-5bce-961f-06302b9c1ce2','f69cb003-a9da-5739-867d-9d83e1748c7f','DGX B200 System','Specific DGX B200 configuration only. Do not apply to third-party HGX B200 servers.','global');
INSERT INTO cmdb.model_variant(variant_id,model_id,name,entity_scope,catalog_scope) VALUES('76794870-a7ad-51d8-8cac-d755776fe3e3','7b904901-3919-5db1-bf5d-418190ac78cb','DGX B200 reference system','server_system','global');
INSERT INTO cmdb.model_revision(model_revision_id,model_id,variant_id,revision_label,catalog_scope,gpu_form_factor) VALUES('af9fe97f-17fd-5f43-8587-930fa6a637c4','7b904901-3919-5db1-bf5d-418190ac78cb','76794870-a7ad-51d8-8cac-d755776fe3e3','seed-34fd3faa26a6','global',NULL);
INSERT INTO cmdb.model_source_evidence(evidence_id,model_revision_id,catalog_scope,field_path,source_url,source_title,source_revision,applicable_variant_id,review_state,unit,captured_at) VALUES('1fdd931c-598b-53ef-893d-cf79d8188fde','af9fe97f-17fd-5f43-8587-930fa6a637c4','global','identity.model','https://docs.nvidia.com/dgx/dgxb200-user-guide/introduction-to-dgxb200.html','NVIDIA DGX B200 User Guide — Hardware Overview','sha256:34fd3faa26a68bc7c21ce43735748f422a9c78eb434c2cfc16d31cba09322e77','76794870-a7ad-51d8-8cac-d755776fe3e3','draft',NULL,now());
INSERT INTO cmdb.model_source_evidence(evidence_id,model_revision_id,catalog_scope,field_path,source_url,source_title,source_revision,applicable_variant_id,review_state,unit,captured_at) VALUES('43636daa-4bf6-5b2b-9363-e1782f9e5de3','af9fe97f-17fd-5f43-8587-930fa6a637c4','global','identity.variant','https://docs.nvidia.com/dgx/dgxb200-user-guide/introduction-to-dgxb200.html','NVIDIA DGX B200 User Guide — Hardware Overview','sha256:34fd3faa26a68bc7c21ce43735748f422a9c78eb434c2cfc16d31cba09322e77','76794870-a7ad-51d8-8cac-d755776fe3e3','draft',NULL,now());
INSERT INTO cmdb.product_family(family_id,manufacturer_id,name,catalog_scope) VALUES('676b3e64-9ad1-5014-82b0-65d5c48b86ae','8f8b27d8-b932-5bce-961f-06302b9c1ce2','HGX H200','global');
INSERT INTO cmdb.product_model(model_id,manufacturer_id,family_id,model_name,description,catalog_scope) VALUES('e2e10cc6-73f2-51d6-b7bf-def26095378f','8f8b27d8-b932-5bce-961f-06302b9c1ce2','676b3e64-9ad1-5014-82b0-65d5c48b86ae','HGX H200 Baseboard','Baseboard reference facts only; exact OEM server CPU, memory, chassis, NIC/DPU and power configuration must come from the OEM system BOM.','global');
INSERT INTO cmdb.model_variant(variant_id,model_id,name,entity_scope,catalog_scope) VALUES('f031c1ec-fa75-5961-a9f1-bf95a0725100','e2e10cc6-73f2-51d6-b7bf-def26095378f','8-GPU SXM baseboard reference','baseboard','global');
INSERT INTO cmdb.model_revision(model_revision_id,model_id,variant_id,revision_label,catalog_scope,gpu_form_factor) VALUES('3d39f962-57a1-558e-883c-7115ec5c945e','e2e10cc6-73f2-51d6-b7bf-def26095378f','f031c1ec-fa75-5961-a9f1-bf95a0725100','seed-34fd3faa26a6','global',NULL);
INSERT INTO cmdb.model_source_evidence(evidence_id,model_revision_id,catalog_scope,field_path,source_url,source_title,source_revision,applicable_variant_id,review_state,unit,captured_at) VALUES('8cf47388-9a24-501c-a781-707091d334c8','3d39f962-57a1-558e-883c-7115ec5c945e','global','identity.model','https://docs.nvidia.com/enterprise-reference-architectures/hgx-ai-factory-h100-h200-b200/latest/components.html','NVIDIA HGX AI Factory H100/H200/B200 — Components','sha256:34fd3faa26a68bc7c21ce43735748f422a9c78eb434c2cfc16d31cba09322e77','f031c1ec-fa75-5961-a9f1-bf95a0725100','draft',NULL,now());
INSERT INTO cmdb.model_source_evidence(evidence_id,model_revision_id,catalog_scope,field_path,source_url,source_title,source_revision,applicable_variant_id,review_state,unit,captured_at) VALUES('75a6477a-de42-5242-8739-7e5dee374589','3d39f962-57a1-558e-883c-7115ec5c945e','global','identity.variant','https://docs.nvidia.com/enterprise-reference-architectures/hgx-ai-factory-h100-h200-b200/latest/components.html','NVIDIA HGX AI Factory H100/H200/B200 — Components','sha256:34fd3faa26a68bc7c21ce43735748f422a9c78eb434c2cfc16d31cba09322e77','f031c1ec-fa75-5961-a9f1-bf95a0725100','draft',NULL,now());
INSERT INTO cmdb.product_family(family_id,manufacturer_id,name,catalog_scope) VALUES('580df9b8-099f-5495-9967-59ea977dd3cf','8f8b27d8-b932-5bce-961f-06302b9c1ce2','DGX H200','global');
INSERT INTO cmdb.product_model(model_id,manufacturer_id,family_id,model_name,description,catalog_scope) VALUES('2aa16539-7bf5-57ab-b5bc-947fb2c1fb08','8f8b27d8-b932-5bce-961f-06302b9c1ce2','580df9b8-099f-5495-9967-59ea977dd3cf','NVIDIA DGX H200 System','Specific DGX H200 system reference only. Do not generalize CPU, NIC, storage or PSU configuration to OEM HGX H200 systems.','global');
INSERT INTO cmdb.model_variant(variant_id,model_id,name,entity_scope,catalog_scope) VALUES('0dbb7bef-fde0-526f-b849-b6ac708143d5','2aa16539-7bf5-57ab-b5bc-947fb2c1fb08','DGX H200 reference system','server_system','global');
INSERT INTO cmdb.model_revision(model_revision_id,model_id,variant_id,revision_label,catalog_scope,gpu_form_factor) VALUES('06d170f3-0ccd-5814-9a20-8f513aede37c','2aa16539-7bf5-57ab-b5bc-947fb2c1fb08','0dbb7bef-fde0-526f-b849-b6ac708143d5','seed-34fd3faa26a6','global',NULL);
INSERT INTO cmdb.model_source_evidence(evidence_id,model_revision_id,catalog_scope,field_path,source_url,source_title,source_revision,applicable_variant_id,review_state,unit,captured_at) VALUES('0229198e-d227-5199-8c18-b51c3c562919','06d170f3-0ccd-5814-9a20-8f513aede37c','global','identity.model','https://docs.nvidia.com/dgx/dgxh100-user-guide/introduction-to-dgxh100.html','NVIDIA DGX H100/H200 User Guide — Hardware Overview','sha256:34fd3faa26a68bc7c21ce43735748f422a9c78eb434c2cfc16d31cba09322e77','0dbb7bef-fde0-526f-b849-b6ac708143d5','draft',NULL,now());
INSERT INTO cmdb.model_source_evidence(evidence_id,model_revision_id,catalog_scope,field_path,source_url,source_title,source_revision,applicable_variant_id,review_state,unit,captured_at) VALUES('e7a17293-00d5-5ffc-9dd5-c423d1f97083','06d170f3-0ccd-5814-9a20-8f513aede37c','global','identity.variant','https://docs.nvidia.com/dgx/dgxh100-user-guide/introduction-to-dgxh100.html','NVIDIA DGX H100/H200 User Guide — Hardware Overview','sha256:34fd3faa26a68bc7c21ce43735748f422a9c78eb434c2cfc16d31cba09322e77','0dbb7bef-fde0-526f-b849-b6ac708143d5','draft',NULL,now());
-- +goose Down
-- 新工程空库版本撤销不删除实际目录事实。
-- +goose StatementBegin
DO $$ BEGIN IF EXISTS(SELECT 1 FROM cmdb.product_model) THEN RAISE EXCEPTION 'Catalog contains models'; END IF; END $$;
-- +goose StatementEnd
DROP TABLE cmdb.port_template,cmdb.interface_template,cmdb.component_template,cmdb.slot_template,cmdb.model_source_evidence,cmdb.model_revision,cmdb.model_variant,cmdb.product_model,cmdb.product_family,cmdb.manufacturer;
DROP FUNCTION cmdb.protect_published_template(),cmdb.protect_model_revision();
DELETE FROM iam.role_permission WHERE permission_code='platform.cmdb.models.manage';
DELETE FROM iam.permission WHERE code='platform.cmdb.models.manage';

ALTER TABLE cmdb.command_receipt DROP CONSTRAINT command_receipt_pkey;
ALTER TABLE cmdb.command_receipt DROP COLUMN owner_scope,DROP COLUMN scope;
ALTER TABLE cmdb.command_receipt ALTER COLUMN tenant_id SET NOT NULL;
ALTER TABLE cmdb.command_receipt ADD PRIMARY KEY(tenant_id,actor_id,operation,idempotency_key);
