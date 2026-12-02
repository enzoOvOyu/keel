-- +goose Up
CREATE TABLE cmdb.ip_plan_draft (
 draft_id uuid PRIMARY KEY, tenant_id uuid NOT NULL, project_id uuid NOT NULL, deployment_id uuid,
 address_domain_id uuid NOT NULL, source_import_id uuid, base_revision_id uuid REFERENCES cmdb.revision ON DELETE CASCADE,
 revision integer NOT NULL DEFAULT 1, state text NOT NULL DEFAULT 'draft' CHECK(state IN ('draft','validated','committed')),
 validation jsonb, committed_id uuid, created_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(tenant_id,project_id) REFERENCES project.project(tenant_id,project_id) ON DELETE CASCADE,
 FOREIGN KEY(tenant_id,address_domain_id) REFERENCES cmdb.ip_address_domain(tenant_id,address_domain_id) ON DELETE CASCADE
);
CREATE TABLE cmdb.ip_plan_draft_item (
 draft_id uuid NOT NULL REFERENCES cmdb.ip_plan_draft ON DELETE CASCADE,item_id text NOT NULL,
 item jsonb NOT NULL,PRIMARY KEY(draft_id,item_id)
);
CREATE TABLE cmdb.ip_assignment (
 assignment_id uuid PRIMARY KEY, tenant_id uuid NOT NULL, project_id uuid NOT NULL, deployment_id uuid, address_domain_id uuid NOT NULL,
 interface_id uuid NOT NULL, address inet NOT NULL, prefix_length integer NOT NULL, address_usage text NOT NULL,
 state text NOT NULL CHECK(state IN('reserved','planned','assigned','released')),fact_state text NOT NULL,
 provenance_ref text,source_import_id uuid,shared_group_id uuid, revision integer NOT NULL DEFAULT 1, revision_id uuid NOT NULL,
 FOREIGN KEY(tenant_id,address_domain_id) REFERENCES cmdb.ip_address_domain(tenant_id,address_domain_id) ON DELETE CASCADE,
 FOREIGN KEY(tenant_id,interface_id) REFERENCES cmdb.termination_point(tenant_id,ci_id) ON DELETE CASCADE,
 FOREIGN KEY(tenant_id,project_id) REFERENCES project.project(tenant_id,project_id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX ip_assignment_unicast ON cmdb.ip_assignment(address_domain_id,address) WHERE state<>'released' AND address_usage='unicast_exclusive';
CREATE UNIQUE INDEX ip_assignment_owner ON cmdb.ip_assignment(address_domain_id,address,interface_id) WHERE state<>'released';
CREATE INDEX ip_assignment_project ON cmdb.ip_assignment(tenant_id,project_id,interface_id);
CREATE TABLE cmdb.ip_plan_revision (
 revision_id uuid PRIMARY KEY, draft_id uuid NOT NULL UNIQUE REFERENCES cmdb.ip_plan_draft ON DELETE CASCADE,
 cmdb_revision_id uuid NOT NULL REFERENCES cmdb.revision ON DELETE CASCADE, snapshot_hash text NOT NULL, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE cmdb.ip_plan_revision_item (
 revision_id uuid NOT NULL REFERENCES cmdb.ip_plan_revision ON DELETE CASCADE,item_id text NOT NULL,
 assignment jsonb NOT NULL, asset_id uuid, attachment_id uuid, gateway inet, source_cidr cidr, route_table integer, rule_priority integer, PRIMARY KEY(revision_id,item_id)
);
CREATE TABLE cmdb.ip_attachment_interface (
 tenant_id uuid NOT NULL,asset_id uuid NOT NULL,attachment_id uuid NOT NULL,vlan_id integer NOT NULL DEFAULT 0,
 interface_id uuid NOT NULL REFERENCES cmdb.termination_point(ci_id) ON DELETE CASCADE,
 PRIMARY KEY(tenant_id,asset_id,attachment_id,vlan_id),
 FOREIGN KEY(tenant_id,asset_id) REFERENCES cmdb.asset(tenant_id,ci_id) ON DELETE CASCADE
);
-- A provisioning release may adopt additional domain commits after the original installation handoff.
-- +goose StatementBegin
DO $$
DECLARE key_name text;
BEGIN
 SELECT conname INTO STRICT key_name FROM pg_constraint WHERE conrelid='kickoff.scenario_release'::regclass AND contype='u' AND pg_get_constraintdef(oid)='UNIQUE (scenario_revision_id, readiness_id, cmdb_revision_id)';
 EXECUTE format('ALTER TABLE kickoff.scenario_release DROP CONSTRAINT %I',key_name);
END $$;
-- +goose StatementEnd
CREATE UNIQUE INDEX kickoff_release_fixed_input ON kickoff.scenario_release(scenario_revision_id,readiness_id,cmdb_revision_id,(md5(coalesce(payload#>'{payload,ip_plan_revision_ids}','[]'::jsonb)::text)));
-- 工程上下文、列表可见范围和单次操作共同消费此授权视图。平台身份单独不能取得项目权限。
CREATE VIEW iam.project_permission_grant AS
SELECT b.user_id,b.tenant_id,b.project_id,b.deployment_id,rp.permission_code
FROM iam.role_binding b JOIN iam.role r USING(role_id) JOIN iam.role_permission rp USING(role_id)
WHERE b.project_id IS NOT NULL AND r.scope IN ('project','deployment')
UNION ALL
SELECT b.user_id,b.tenant_id,b.project_id,b.deployment_id,ip.code
FROM iam.role_binding b JOIN iam.role r USING(role_id) JOIN iam.role_permission plan USING(role_id)
CROSS JOIN (VALUES ('cmdb.ipam.read'),('cmdb.ipam.manage')) ip(code)
WHERE b.project_id IS NOT NULL AND r.scope IN ('project','deployment') AND plan.permission_code='provision.plan.write'
AND EXISTS(SELECT 1 FROM iam.role_binding admin JOIN iam.role ar USING(role_id)
 WHERE admin.user_id=b.user_id AND admin.tenant_id IS NULL AND admin.project_id IS NULL AND ar.protected AND ar.scope='platform' AND ar.name='Platform Admin');
-- +goose Down
DROP VIEW iam.project_permission_grant;
DROP INDEX kickoff.kickoff_release_fixed_input;
ALTER TABLE kickoff.scenario_release ADD UNIQUE(scenario_revision_id,readiness_id,cmdb_revision_id);
DROP TABLE cmdb.ip_attachment_interface,cmdb.ip_plan_revision_item,cmdb.ip_plan_revision,cmdb.ip_assignment,cmdb.ip_plan_draft_item,cmdb.ip_plan_draft;
