-- +goose Up
INSERT INTO iam.permission(code,scope) VALUES('cmdb.ipam.read','project'),('cmdb.ipam.manage','project');
-- Network engineer baseline; other roles receive explicit grants through the existing RBAC workflow.
INSERT INTO iam.role_permission(role_id,permission_code) SELECT role_id,p.code FROM iam.role CROSS JOIN (VALUES('cmdb.ipam.read'),('cmdb.ipam.manage'))p(code) WHERE protected AND name='NE';
CREATE TABLE cmdb.ip_address_domain (
 address_domain_id uuid PRIMARY KEY,tenant_id uuid NOT NULL REFERENCES iam.tenant,
 scope_type text NOT NULL CHECK(scope_type IN('tenant','project','deployment')),
 project_id uuid,deployment_id uuid,name text NOT NULL CHECK(btrim(name)<>''),vrf_name text,description text NOT NULL DEFAULT '',
 revision bigint NOT NULL DEFAULT 1 CHECK(revision=1),created_at timestamptz NOT NULL DEFAULT now(),created_by uuid NOT NULL REFERENCES iam.app_user,
 UNIQUE(tenant_id,address_domain_id),
 FOREIGN KEY(tenant_id,project_id) REFERENCES project.project(tenant_id,project_id),
 FOREIGN KEY(project_id,deployment_id) REFERENCES project.deployment(project_id,deployment_id),
 CHECK((scope_type='tenant' AND project_id IS NULL AND deployment_id IS NULL) OR(scope_type='project' AND project_id IS NOT NULL AND deployment_id IS NULL) OR(scope_type='deployment' AND project_id IS NOT NULL AND deployment_id IS NOT NULL))
);
CREATE INDEX address_domain_project ON cmdb.ip_address_domain(tenant_id,project_id,address_domain_id);
CREATE TABLE cmdb.ip_prefix (
 prefix_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,address_domain_id uuid NOT NULL,prefix cidr NOT NULL,
 gateway_ip inet,description text NOT NULL DEFAULT '',valid_from timestamptz NOT NULL,revision bigint NOT NULL DEFAULT 1 CHECK(revision=1),
 created_at timestamptz NOT NULL DEFAULT now(),created_by uuid NOT NULL REFERENCES iam.app_user,
 UNIQUE(tenant_id,prefix_id),UNIQUE(tenant_id,address_domain_id,prefix),
 FOREIGN KEY(tenant_id,address_domain_id) REFERENCES cmdb.ip_address_domain(tenant_id,address_domain_id),
 CHECK(gateway_ip IS NULL OR (family(gateway_ip)=family(prefix) AND gateway_ip <<= prefix AND masklen(gateway_ip)=CASE family(gateway_ip) WHEN 4 THEN 32 ELSE 128 END))
);
CREATE INDEX ip_prefix_domain ON cmdb.ip_prefix(tenant_id,address_domain_id,prefix_id);
CREATE INDEX ip_prefix_network ON cmdb.ip_prefix USING gist(prefix inet_ops);
CREATE TRIGGER address_domain_identity_history BEFORE UPDATE OR DELETE ON cmdb.ip_address_domain FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
CREATE TRIGGER prefix_identity_history BEFORE UPDATE OR DELETE ON cmdb.ip_prefix FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
-- +goose Down
DROP TABLE cmdb.ip_prefix,cmdb.ip_address_domain;
DELETE FROM iam.role_permission WHERE permission_code IN('cmdb.ipam.read','cmdb.ipam.manage');
DELETE FROM iam.permission WHERE code IN('cmdb.ipam.read','cmdb.ipam.manage');
