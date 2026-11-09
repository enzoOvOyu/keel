-- +goose Up
CREATE SCHEMA iam;
CREATE TABLE iam.app_user (
 user_id uuid PRIMARY KEY, username text NOT NULL UNIQUE CHECK (username=lower(username)), display_name text NOT NULL,
 email text NOT NULL, password_hash text, status text NOT NULL DEFAULT 'active' CHECK(status IN ('active','inactive','invited')),
 must_change_password boolean NOT NULL DEFAULT false, revision bigint NOT NULL DEFAULT 1,
 created_at timestamptz NOT NULL DEFAULT now(), last_login_at timestamptz
);
CREATE TABLE iam.tenant(tenant_id uuid PRIMARY KEY,name text NOT NULL,code text NOT NULL UNIQUE,status text NOT NULL DEFAULT 'active' CHECK(status IN('active','suspended')),revision bigint NOT NULL DEFAULT 1,created_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE iam.membership(tenant_id uuid REFERENCES iam.tenant,user_id uuid REFERENCES iam.app_user,PRIMARY KEY(tenant_id,user_id));
CREATE TABLE iam.permission(code text PRIMARY KEY,scope text NOT NULL CHECK(scope IN('platform','tenant','project','deployment','reserved')));
CREATE TABLE iam.role(role_id uuid PRIMARY KEY,name text NOT NULL,scope text NOT NULL CHECK(scope IN('platform','tenant','project','deployment')),tenant_id uuid REFERENCES iam.tenant,protected boolean NOT NULL DEFAULT false,revision bigint NOT NULL DEFAULT 1,UNIQUE NULLS NOT DISTINCT(tenant_id,name),CHECK(tenant_id IS NULL OR scope<>'platform'));
CREATE TABLE iam.role_permission(role_id uuid REFERENCES iam.role,permission_code text REFERENCES iam.permission,PRIMARY KEY(role_id,permission_code));
CREATE TABLE iam.role_binding(binding_id uuid PRIMARY KEY,user_id uuid REFERENCES iam.app_user,role_id uuid REFERENCES iam.role,tenant_id uuid REFERENCES iam.tenant,project_id uuid,deployment_id uuid,UNIQUE NULLS NOT DISTINCT(user_id,role_id,tenant_id,project_id,deployment_id),CHECK(project_id IS NULL OR tenant_id IS NOT NULL),CHECK(deployment_id IS NULL OR project_id IS NOT NULL));
CREATE TABLE iam.session(session_id uuid PRIMARY KEY,user_id uuid NOT NULL REFERENCES iam.app_user,token_hash bytea NOT NULL UNIQUE,csrf_token text NOT NULL,tenant_id uuid REFERENCES iam.tenant,created_at timestamptz NOT NULL DEFAULT now(),expires_at timestamptz NOT NULL,last_seen_at timestamptz NOT NULL DEFAULT now());
CREATE INDEX session_by_user ON iam.session(user_id);
CREATE TABLE iam.invitation(invitation_id uuid PRIMARY KEY,user_id uuid NOT NULL REFERENCES iam.app_user,token_hash bytea NOT NULL UNIQUE,expires_at timestamptz NOT NULL,status text NOT NULL DEFAULT 'pending' CHECK(status IN('pending','accepted','expired','revoked')));
CREATE TABLE iam.rate_limit(bucket text PRIMARY KEY,attempts integer NOT NULL,window_start timestamptz NOT NULL);
CREATE TABLE iam.bootstrap_guard(singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),completed_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE platform.audit_event(event_id uuid PRIMARY KEY,tenant_id uuid,actor_user_id uuid,action text NOT NULL,target_type text NOT NULL,target_id text NOT NULL,scope text NOT NULL,occurred_at timestamptz NOT NULL DEFAULT now(),request_id text NOT NULL,outcome text NOT NULL,reason text NOT NULL DEFAULT '',before_summary jsonb NOT NULL DEFAULT '{}',after_summary jsonb NOT NULL DEFAULT '{}');
CREATE INDEX audit_time ON platform.audit_event(occurred_at DESC,event_id);
-- +goose StatementBegin
CREATE FUNCTION platform.immutable_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'audit events are immutable'; END $$;
-- +goose StatementEnd
CREATE TRIGGER audit_immutable BEFORE UPDATE OR DELETE OR TRUNCATE ON platform.audit_event FOR EACH STATEMENT EXECUTE FUNCTION platform.immutable_audit();
-- +goose Down
DROP TABLE platform.audit_event;
DROP FUNCTION platform.immutable_audit();
DROP SCHEMA iam CASCADE;
