-- +goose Up
CREATE SCHEMA cmdb;
-- 跨模块外键仅引用 Tenant/Project/Deployment/User 稳定身份，不写其他模块业务数据。
ALTER TABLE project.project ADD CONSTRAINT project_tenant_identity UNIQUE(tenant_id,project_id);
ALTER TABLE project.deployment ADD CONSTRAINT deployment_project_identity UNIQUE(project_id,deployment_id);
CREATE TABLE cmdb.ci (
 ci_id uuid PRIMARY KEY CHECK(ci_id <> '00000000-0000-0000-0000-000000000000'),
 tenant_id uuid NOT NULL REFERENCES iam.tenant,
 ci_type text NOT NULL CHECK(btrim(ci_type) <> ''),
 display_name text NOT NULL CHECK(btrim(display_name) <> ''),
 lifecycle_state text NOT NULL DEFAULT 'planned' CHECK(lifecycle_state IN('planned','ordered','received','inventoried','installed','commissioned','operational','maintenance','retired','replaced')),
 revision bigint NOT NULL DEFAULT 1 CHECK(revision > 0),
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(tenant_id,ci_id)
);
CREATE INDEX ci_tenant_name ON cmdb.ci(tenant_id,display_name,ci_id);
CREATE INDEX ci_tenant_updated ON cmdb.ci(tenant_id,updated_at,ci_id);
CREATE TABLE cmdb.asset (
 ci_id uuid PRIMARY KEY,
 tenant_id uuid NOT NULL,
 asset_type text NOT NULL CHECK(btrim(asset_type) <> ''),
 device_subtype text, fact_state text NOT NULL CHECK(fact_state IN('planned','expected','observed','verified')),
 planned_asset_key text NOT NULL CHECK(btrim(planned_asset_key) <> ''),
 provenance jsonb NOT NULL CHECK(jsonb_typeof(provenance)='array' AND jsonb_array_length(provenance)>0),
 attributes jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(attributes)='object'),
 FOREIGN KEY(tenant_id,ci_id) REFERENCES cmdb.ci(tenant_id,ci_id)
);
-- 待关联访问是一次性的授权元数据；不是物理资产的项目所有权。
CREATE TABLE cmdb.pending_asset_access (
 tenant_id uuid NOT NULL,ci_id uuid PRIMARY KEY,creator_id uuid NOT NULL REFERENCES iam.app_user,
 authorization_project_id uuid NOT NULL,authorization_deployment_id uuid,
 consumed_at timestamptz, planned_asset_key text NOT NULL,
 UNIQUE(tenant_id,authorization_project_id,planned_asset_key),
 FOREIGN KEY(tenant_id,ci_id) REFERENCES cmdb.ci(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,authorization_project_id) REFERENCES project.project(tenant_id,project_id),
 FOREIGN KEY(authorization_project_id,authorization_deployment_id) REFERENCES project.deployment(project_id,deployment_id)
);
CREATE TABLE cmdb.asset_version (
 tenant_id uuid NOT NULL,ci_id uuid NOT NULL,revision bigint NOT NULL,
 ci_type text NOT NULL,display_name text NOT NULL,lifecycle_state text NOT NULL,
 asset_type text NOT NULL,device_subtype text,fact_state text NOT NULL,
 planned_asset_key text NOT NULL,provenance jsonb NOT NULL,attributes jsonb NOT NULL,
 created_at timestamptz NOT NULL,updated_at timestamptz NOT NULL,
 PRIMARY KEY(ci_id,revision),UNIQUE(tenant_id,ci_id,revision),
 FOREIGN KEY(tenant_id,ci_id) REFERENCES cmdb.ci(tenant_id,ci_id)
);
CREATE TABLE cmdb.project_ci_assignment (
 assignment_id uuid NOT NULL CHECK(assignment_id <> '00000000-0000-0000-0000-000000000000'),
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>0), tenant_id uuid NOT NULL,
 ci_id uuid NOT NULL, project_id uuid NOT NULL, deployment_id uuid,
 assignment_role text NOT NULL DEFAULT 'engineering',reason text NOT NULL DEFAULT '',
 valid_from timestamptz NOT NULL,valid_to timestamptz,
 recorded_from timestamptz NOT NULL DEFAULT now(),recorded_to timestamptz,
 PRIMARY KEY(assignment_id,revision),UNIQUE(tenant_id,assignment_id,revision),
 FOREIGN KEY(tenant_id,ci_id) REFERENCES cmdb.ci(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,project_id) REFERENCES project.project(tenant_id,project_id),
 FOREIGN KEY(project_id,deployment_id) REFERENCES project.deployment(project_id,deployment_id),
 CHECK(valid_to IS NULL OR valid_to>valid_from),CHECK(recorded_to IS NULL OR recorded_to>recorded_from),
 -- 当前没有批准共享策略，显式禁止并发双重工程归属；不复制物理 CI。
 EXCLUDE USING gist(tenant_id WITH =,ci_id WITH =,
 tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&)
);
CREATE INDEX project_ci_scope ON cmdb.project_ci_assignment(tenant_id,project_id,deployment_id,ci_id);
CREATE TABLE cmdb.external_ref (
 external_ref_id uuid PRIMARY KEY CHECK(external_ref_id <> '00000000-0000-0000-0000-000000000000'),
 tenant_id uuid NOT NULL,ci_id uuid NOT NULL,
 provider text NOT NULL CHECK(btrim(provider)<>''),
 provider_instance text CHECK(provider_instance IS NULL OR btrim(provider_instance)<>''),
 entity_family text NOT NULL CHECK(btrim(entity_family)<>''),identifier_type text NOT NULL,
 normalized_value text NOT NULL CHECK(btrim(normalized_value)<>''),raw_value text NOT NULL,
 scope_ci_id uuid,generation text CHECK(generation IS NULL OR btrim(generation)<>''),parent_external_ref_id uuid,
 valid_from timestamptz NOT NULL,valid_to timestamptz,
 recorded_from timestamptz NOT NULL DEFAULT now(),recorded_to timestamptz,
 first_seen_at timestamptz NOT NULL,last_seen_at timestamptz NOT NULL,
 evidence_ref uuid,source_revision text,
 verification_state text NOT NULL DEFAULT 'unverified' CHECK(verification_state IN('unverified','candidate','verified','rejected')),
 match_method text CHECK(match_method IN('exact','scoped_exact','composite','manual')),
 UNIQUE(tenant_id,external_ref_id),
 FOREIGN KEY(tenant_id,ci_id) REFERENCES cmdb.ci(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,scope_ci_id) REFERENCES cmdb.ci(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,parent_external_ref_id) REFERENCES cmdb.external_ref(tenant_id,external_ref_id),
 CHECK(valid_to IS NULL OR valid_to>valid_from),CHECK(recorded_to IS NULL OR recorded_to>recorded_from),
 CHECK(identifier_type NOT IN('dcgm_entity_id','pci_bdf','mig_uuid','mig_gi_id','mig_ci_id') OR (scope_ci_id IS NOT NULL AND generation IS NOT NULL)),
 CHECK(identifier_type<>'dcgm_entity_id' OR provider_instance IS NOT NULL),
 CHECK(identifier_type<>'mig_ci_id' OR parent_external_ref_id IS NOT NULL),
 CHECK(identifier_type<>'ib_port_guid' OR scope_ci_id IS NOT NULL),
 EXCLUDE USING gist(tenant_id WITH =,provider WITH =,(coalesce(provider_instance,'')) WITH =,
 entity_family WITH =,identifier_type WITH =,normalized_value WITH =,
 (coalesce(scope_ci_id,'00000000-0000-0000-0000-000000000000'::uuid)) WITH =,
 (coalesce(parent_external_ref_id,'00000000-0000-0000-0000-000000000000'::uuid)) WITH =,
 (coalesce(generation,'')) WITH =,
 tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&),
 EXCLUDE USING gist(tenant_id WITH =,normalized_value WITH =,ci_id WITH <>,
 tstzrange(valid_from,valid_to,'[)') WITH &&,tstzrange(recorded_from,recorded_to,'[)') WITH &&)
 WHERE(identifier_type='gpu_uuid')
);
CREATE INDEX external_ref_lookup ON cmdb.external_ref(tenant_id,identifier_type,normalized_value);
CREATE INDEX external_ref_ci ON cmdb.external_ref(tenant_id,ci_id,external_ref_id);
CREATE TABLE cmdb.command_receipt (
 tenant_id uuid NOT NULL REFERENCES iam.tenant,actor_id uuid NOT NULL REFERENCES iam.app_user,
 operation text NOT NULL,idempotency_key text NOT NULL,request_hash bytea NOT NULL,
 resource_id uuid NOT NULL,response jsonb NOT NULL,status_code integer NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),PRIMARY KEY(tenant_id,actor_id,operation,idempotency_key)
);
CREATE TABLE cmdb.ci_change_event (
 event_id uuid PRIMARY KEY,tenant_id uuid NOT NULL,ci_id uuid NOT NULL,
 aggregate_revision bigint NOT NULL,event_type text NOT NULL,changed_fields text[] NOT NULL,
 actor_id uuid NOT NULL REFERENCES iam.app_user,recorded_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(tenant_id,ci_id) REFERENCES cmdb.ci(tenant_id,ci_id)
);
CREATE SCHEMA IF NOT EXISTS integration;
CREATE TABLE integration.outbox_event (
 event_id uuid PRIMARY KEY REFERENCES cmdb.ci_change_event(event_id),tenant_id uuid NOT NULL REFERENCES iam.tenant,
 aggregate_ci_id uuid NOT NULL,aggregate_revision bigint NOT NULL,event_type text NOT NULL,
 occurred_at timestamptz NOT NULL DEFAULT now(),delivery_state text NOT NULL DEFAULT 'pending' CHECK(delivery_state IN('pending','delivered','failed')),
 attempts integer NOT NULL DEFAULT 0,available_at timestamptz NOT NULL DEFAULT now(),delivered_at timestamptz,
 FOREIGN KEY(tenant_id,aggregate_ci_id) REFERENCES cmdb.ci(tenant_id,ci_id)
);
CREATE INDEX outbox_pending ON integration.outbox_event(available_at,event_id) WHERE delivery_state IN('pending','failed');
-- +goose StatementBegin
CREATE FUNCTION cmdb.protect_ci_identity() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.ci_id<>OLD.ci_id OR NEW.tenant_id<>OLD.tenant_id OR NEW.ci_type<>OLD.ci_type THEN
  RAISE EXCEPTION 'immutable CI identity' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER ci_identity_immutable BEFORE UPDATE ON cmdb.ci FOR EACH ROW EXECUTE FUNCTION cmdb.protect_ci_identity();
-- +goose StatementBegin
CREATE FUNCTION cmdb.reject_history_mutation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'immutable CMDB history' USING ERRCODE='23514'; END $$;
-- +goose StatementEnd
CREATE TRIGGER asset_version_immutable BEFORE UPDATE OR DELETE ON cmdb.asset_version FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
CREATE TRIGGER ci_event_immutable BEFORE UPDATE OR DELETE ON cmdb.ci_change_event FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
CREATE TABLE cmdb.field_authority_policy(revision_id uuid PRIMARY KEY,policy jsonb NOT NULL,created_at timestamptz NOT NULL DEFAULT now());
INSERT INTO cmdb.field_authority_policy(revision_id,policy) VALUES('14ec8826-7a61-5f34-8d75-d6847ed5d260','{"authority_policy_revision":"14ec8826-7a61-5f34-8d75-d6847ed5d260","schema_version":"cmdb.authority.v1","fields":[{"field_path":"identity.external_ref","allowed_sources":["fabric","provision","redfish","dcgm","nvml","manual"],"manual_lock_allowed":true,"clear_allowed":false,"auto_accept":false,"freshness_ttl_seconds":null,"required_evidence":["evidence_ref"],"conflict_policy":"candidate","verification_required":true},{"field_path":"hardware.inventory","allowed_sources":["provision","redfish","dcgm","nvml","manual"],"manual_lock_allowed":true,"clear_allowed":false,"auto_accept":false,"freshness_ttl_seconds":null,"required_evidence":["evidence_ref"],"conflict_policy":"candidate","verification_required":true},{"field_path":"gpu.mig_hierarchy","allowed_sources":["dcgm","nvml","manual"],"manual_lock_allowed":true,"clear_allowed":false,"auto_accept":false,"freshness_ttl_seconds":null,"required_evidence":["evidence_ref"],"conflict_policy":"candidate","verification_required":true},{"field_path":"topology.relationship","allowed_sources":["fabric","provision","redfish","dcgm","nvml","manual"],"manual_lock_allowed":true,"clear_allowed":false,"auto_accept":false,"freshness_ttl_seconds":null,"required_evidence":["evidence_ref"],"conflict_policy":"candidate","verification_required":true},{"field_path":"network.adjacency","allowed_sources":["fabric","lldp","manual"],"manual_lock_allowed":true,"clear_allowed":false,"auto_accept":false,"freshness_ttl_seconds":null,"required_evidence":["evidence_ref"],"conflict_policy":"candidate","verification_required":true},{"field_path":"network.interface_state","allowed_sources":["fabric","provision","redfish","manual"],"manual_lock_allowed":true,"clear_allowed":false,"auto_accept":false,"freshness_ttl_seconds":null,"required_evidence":["evidence_ref"],"conflict_policy":"candidate","verification_required":true},{"field_path":"network.switch_software","allowed_sources":["fabric","manual"],"manual_lock_allowed":true,"clear_allowed":false,"auto_accept":false,"freshness_ttl_seconds":null,"required_evidence":["evidence_ref"],"conflict_policy":"candidate","verification_required":true},{"field_path":"software.installed","allowed_sources":["provision","redfish","manual"],"manual_lock_allowed":true,"clear_allowed":false,"auto_accept":false,"freshness_ttl_seconds":null,"required_evidence":["evidence_ref"],"conflict_policy":"candidate","verification_required":true},{"field_path":"runtime.allocation","allowed_sources":["kubernetes","slurm"],"manual_lock_allowed":false,"clear_allowed":false,"auto_accept":false,"freshness_ttl_seconds":null,"required_evidence":["evidence_ref"],"conflict_policy":"candidate","verification_required":true},{"field_path":"health.summary","allowed_sources":[],"manual_lock_allowed":true,"clear_allowed":false,"auto_accept":false,"freshness_ttl_seconds":null,"required_evidence":["evidence_ref"],"conflict_policy":"candidate","verification_required":true}],"next_cursor":null,"has_more":false}');
CREATE TRIGGER authority_policy_immutable BEFORE UPDATE OR DELETE ON cmdb.field_authority_policy FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
-- +goose Down
-- 仅供新工程空库建表验证；已含业务数据时拒绝破坏性撤销。
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM cmdb.ci) THEN RAISE EXCEPTION 'CMDB contains facts; schema downgrade refused'; END IF;
END $$;
-- +goose StatementEnd
DROP TABLE integration.outbox_event;
DROP SCHEMA cmdb CASCADE;
ALTER TABLE project.deployment DROP CONSTRAINT deployment_project_identity;
ALTER TABLE project.project DROP CONSTRAINT project_tenant_identity;
