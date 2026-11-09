-- +goose Up
CREATE SCHEMA project;
CREATE TABLE project.project (
 project_id uuid PRIMARY KEY,tenant_id uuid NOT NULL REFERENCES iam.tenant,code text NOT NULL CHECK(code ~ '^[a-z][a-z0-9_-]{1,62}$'),name text NOT NULL,
 customer_name text NOT NULL DEFAULT '',customer_reference text NOT NULL DEFAULT '',description text NOT NULL DEFAULT '',
 owner_user_id uuid NOT NULL REFERENCES iam.app_user,status text NOT NULL DEFAULT 'draft' CHECK(status IN('draft','active','on_hold','completed','archived')),
 revision bigint NOT NULL DEFAULT 1,created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now(),archived_at timestamptz,
 UNIQUE(tenant_id,code)
);
CREATE TABLE project.member(member_id uuid PRIMARY KEY,project_id uuid NOT NULL REFERENCES project.project,user_id uuid NOT NULL REFERENCES iam.app_user,status text NOT NULL DEFAULT 'active' CHECK(status IN('active','inactive')),joined_at timestamptz NOT NULL DEFAULT now(),invited_by uuid NOT NULL REFERENCES iam.app_user,UNIQUE(project_id,user_id));
CREATE TABLE project.deployment(deployment_id uuid PRIMARY KEY,project_id uuid NOT NULL REFERENCES project.project,code text NOT NULL CHECK(code ~ '^[a-z][a-z0-9_-]{1,62}$'),name text NOT NULL,deployment_type text NOT NULL DEFAULT '',target_architecture text NOT NULL DEFAULT '',site_id uuid,start_at timestamptz,end_at timestamptz,status text NOT NULL DEFAULT 'draft' CHECK(status IN('draft','active','on_hold','completed','archived')),revision bigint NOT NULL DEFAULT 1,created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now(),archived_at timestamptz,UNIQUE(project_id,code),CHECK(end_at IS NULL OR start_at IS NULL OR end_at>=start_at));
ALTER TABLE iam.session ADD COLUMN project_id uuid REFERENCES project.project,ADD COLUMN deployment_id uuid REFERENCES project.deployment,ADD COLUMN context_revision bigint NOT NULL DEFAULT 1;
ALTER TABLE platform.audit_event ADD COLUMN project_id uuid,ADD COLUMN deployment_id uuid;
CREATE INDEX audit_project_time ON platform.audit_event(project_id,occurred_at DESC);
UPDATE iam.permission SET scope='tenant' WHERE code='project.create';
DELETE FROM iam.role_permission WHERE permission_code='project.create';
INSERT INTO iam.role_permission SELECT role_id,'project.create' FROM iam.role WHERE protected AND name IN('Platform Admin','Tenant Admin');
-- +goose Down
ALTER TABLE platform.audit_event DROP COLUMN project_id,DROP COLUMN deployment_id;
ALTER TABLE iam.session DROP COLUMN project_id,DROP COLUMN deployment_id,DROP COLUMN context_revision;
DROP SCHEMA project CASCADE;
DELETE FROM iam.role_permission WHERE permission_code='project.create';
UPDATE iam.permission SET scope='project' WHERE code='project.create';
INSERT INTO iam.role_permission SELECT role_id,'project.create' FROM iam.role WHERE protected AND name='DL';
