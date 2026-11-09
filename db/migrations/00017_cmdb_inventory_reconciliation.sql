-- +goose Up
INSERT INTO iam.permission(code,scope) VALUES('cmdb.sources.manage','project');
INSERT INTO iam.role_permission(role_id,permission_code) SELECT role_id,'cmdb.sources.manage' FROM iam.role WHERE protected AND name='DL';
-- Candidates reference immutable source assertions; proposals are never foreign keys to physical CI.
CREATE TABLE cmdb.identity_candidate (
 candidate_id uuid PRIMARY KEY REFERENCES cmdb.fact_observation(observation_id),
 tenant_id uuid NOT NULL, proposed_ci_id uuid NOT NULL, parent_ci_id uuid NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(tenant_id,candidate_id),
 FOREIGN KEY(tenant_id,parent_ci_id) REFERENCES cmdb.ci(tenant_id,ci_id)
);
-- Raw observations remain immutable; the explicit human decision is separate evidence.
CREATE TABLE cmdb.identity_decision (
 observation_id uuid PRIMARY KEY,
 tenant_id uuid NOT NULL, target_ci_id uuid,
 decision text NOT NULL CHECK(decision IN('same_ci','separate_ci','reject_candidate')),
 reason text NOT NULL CHECK(btrim(reason)<>''), evidence_refs text[] NOT NULL CHECK(cardinality(evidence_refs)>0),
 actor_id uuid NOT NULL REFERENCES iam.app_user, decided_at timestamptz NOT NULL DEFAULT now(),
 CHECK((decision='reject_candidate')=(target_ci_id IS NULL)),
 FOREIGN KEY(tenant_id,target_ci_id) REFERENCES cmdb.ci(tenant_id,ci_id),
 FOREIGN KEY(tenant_id,observation_id) REFERENCES cmdb.identity_candidate(tenant_id,candidate_id)
);
-- +goose StatementBegin
CREATE FUNCTION cmdb.check_identity_decision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM cmdb.fact_observation o WHERE o.observation_id=NEW.observation_id AND o.tenant_id=NEW.tenant_id AND o.field_path='hardware.inventory' AND o.status='candidate' AND o.value_state='VALUE') THEN
 RAISE EXCEPTION 'decision must reference an eligible inventory observation' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION cmdb.check_identity_candidate() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM cmdb.fact_observation o WHERE o.observation_id=NEW.candidate_id AND o.tenant_id=NEW.tenant_id AND o.ci_id=NEW.proposed_ci_id AND o.field_path='hardware.inventory' AND o.status='candidate' AND o.value_state='VALUE' AND o.assertion->'value'->>'parent_ci_id'=NEW.parent_ci_id::text AND jsonb_array_length(o.assertion->'value'->'external_refs')>0) THEN
 RAISE EXCEPTION 'candidate must reference eligible scoped inventory evidence' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER identity_candidate_scope BEFORE INSERT ON cmdb.identity_candidate FOR EACH ROW EXECUTE FUNCTION cmdb.check_identity_candidate();
CREATE TRIGGER identity_candidate_immutable BEFORE UPDATE OR DELETE ON cmdb.identity_candidate FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
CREATE TRIGGER identity_decision_scope BEFORE INSERT ON cmdb.identity_decision FOR EACH ROW EXECUTE FUNCTION cmdb.check_identity_decision();
CREATE TRIGGER identity_decision_immutable BEFORE UPDATE OR DELETE ON cmdb.identity_decision FOR EACH ROW EXECUTE FUNCTION cmdb.reject_history_mutation();
CREATE INDEX observation_inventory_parent ON cmdb.fact_observation(tenant_id,((assertion->'value'->>'parent_ci_id')),observation_id) WHERE field_path='hardware.inventory';
-- Existing append-only receipts become reviewable without altering their payloads or creating physical CIs.
INSERT INTO cmdb.identity_candidate(candidate_id,tenant_id,proposed_ci_id,parent_ci_id)
 SELECT observation_id,tenant_id,ci_id,(assertion->'value'->>'parent_ci_id')::uuid FROM cmdb.fact_observation
 WHERE field_path='hardware.inventory' AND value_state='VALUE' AND status='candidate'
 AND jsonb_array_length(assertion->'value'->'external_refs')>0;
-- +goose Down
DROP TABLE cmdb.identity_decision;
DROP TABLE cmdb.identity_candidate;
DROP FUNCTION cmdb.check_identity_candidate();
DROP FUNCTION cmdb.check_identity_decision();
DROP INDEX cmdb.observation_inventory_parent;
DELETE FROM iam.role_permission WHERE permission_code='cmdb.sources.manage';
DELETE FROM iam.permission WHERE code='cmdb.sources.manage';
