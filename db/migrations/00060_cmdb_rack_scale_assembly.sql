-- +goose Up
ALTER TABLE cmdb.infrastructure_profile ADD COLUMN compute_platform text CHECK(compute_platform IN('h100','h200','b200','b300','gb200','gb300'));
CREATE TABLE cmdb.assembly_template (
 model_revision_id uuid NOT NULL REFERENCES cmdb.model_revision,
 template_path text NOT NULL CHECK(btrim(template_path)<>''),
 asset_type text NOT NULL CHECK(asset_type IN('compute_tray','switch_tray','power_shelf','switch','other')),
 quantity integer NOT NULL CHECK(quantity BETWEEN 1 AND 10000),
 member_model_revision_id uuid REFERENCES cmdb.model_revision,
 port_template_prefix text,
 external_network_purposes text[] NOT NULL DEFAULT '{}',
 u_start numeric, u_step numeric, u_height numeric, mounting_face text,
 PRIMARY KEY(model_revision_id,template_path),
 CHECK(u_start IS NULL OR (u_start>=1 AND mod(u_start,.5)=0)),
 CHECK(u_step IS NULL OR (u_step>=.5 AND mod(u_step,.5)=0)),
 CHECK(u_height IS NULL OR (u_height>=.5 AND mod(u_height,.5)=0)),
 CHECK(mounting_face IS NULL OR mounting_face IN('front','rear','both'))
);
CREATE TRIGGER assembly_template_immutable BEFORE INSERT OR UPDATE OR DELETE ON cmdb.assembly_template FOR EACH ROW EXECUTE FUNCTION cmdb.protect_published_template();
ALTER TABLE cmdb.asset ADD COLUMN parent_asset_id uuid, ADD COLUMN assembly_template_path text;
ALTER TABLE cmdb.asset ADD CONSTRAINT asset_tenant_ci_unique UNIQUE(tenant_id,ci_id);
ALTER TABLE cmdb.asset ADD CONSTRAINT asset_parent_scope_fk FOREIGN KEY(tenant_id,parent_asset_id) REFERENCES cmdb.asset(tenant_id,ci_id);
ALTER TABLE cmdb.asset ADD CONSTRAINT asset_assembly_path CHECK((parent_asset_id IS NULL AND assembly_template_path IS NULL) OR(parent_asset_id IS NOT NULL AND assembly_template_path IS NOT NULL AND btrim(assembly_template_path)<>''));
ALTER TABLE cmdb.asset_version ADD COLUMN parent_asset_id uuid, ADD COLUMN assembly_template_path text;
CREATE INDEX asset_assembly_parent ON cmdb.asset(tenant_id,parent_asset_id,ci_id) WHERE parent_asset_id IS NOT NULL;
-- +goose StatementBegin
CREATE FUNCTION cmdb.check_asset_assembly() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.parent_asset_id IS NULL THEN RETURN NEW; END IF;
 -- 同租户装配变更串行，避免两个并发写入各自建立半条循环。
 PERFORM pg_advisory_xact_lock(hashtextextended('cmdb.assembly:'||NEW.tenant_id::text,0));
 IF NEW.parent_asset_id=NEW.ci_id OR EXISTS (
 WITH RECURSIVE parents AS (
 SELECT ci_id,parent_asset_id FROM cmdb.asset WHERE tenant_id=NEW.tenant_id AND ci_id=NEW.parent_asset_id
 UNION SELECT a.ci_id,a.parent_asset_id FROM cmdb.asset a JOIN parents p ON p.parent_asset_id=a.ci_id WHERE a.tenant_id=NEW.tenant_id
 ) SELECT 1 FROM parents WHERE ci_id=NEW.ci_id) THEN
 RAISE EXCEPTION 'asset assembly cycle' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER asset_assembly_invariant BEFORE INSERT OR UPDATE OF parent_asset_id ON cmdb.asset FOR EACH ROW EXECUTE FUNCTION cmdb.check_asset_assembly();

-- +goose Down
DROP TRIGGER asset_assembly_invariant ON cmdb.asset;
DROP FUNCTION cmdb.check_asset_assembly();
ALTER TABLE cmdb.asset_version DROP COLUMN parent_asset_id, DROP COLUMN assembly_template_path;
ALTER TABLE cmdb.asset DROP COLUMN parent_asset_id, DROP COLUMN assembly_template_path;
DROP TABLE cmdb.assembly_template;
ALTER TABLE cmdb.asset DROP CONSTRAINT asset_tenant_ci_unique;
ALTER TABLE cmdb.infrastructure_profile DROP COLUMN compute_platform;
