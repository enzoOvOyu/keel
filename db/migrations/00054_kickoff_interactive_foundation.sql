-- +goose Up
ALTER TABLE kickoff.import_job ADD COLUMN origin_mode text NOT NULL DEFAULT 'source_import' CHECK(origin_mode IN ('source_import','interactive_engineering'));
ALTER TABLE kickoff.source_document ADD COLUMN source_kind text NOT NULL DEFAULT 'file' CHECK(source_kind IN ('file','planning_snapshot'));
CREATE TABLE kickoff.interactive_plan (
 plan_id uuid PRIMARY KEY REFERENCES kickoff.import_job(import_id),
 source_document_id uuid NOT NULL REFERENCES kickoff.source_document,
 input jsonb NOT NULL, input_hash text NOT NULL, proposal jsonb,
 proposal_revision bigint NOT NULL DEFAULT 0, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE kickoff.interactive_proposal_version (
 plan_id uuid NOT NULL REFERENCES kickoff.interactive_plan,revision bigint NOT NULL,
 proposal jsonb NOT NULL,metadata jsonb NOT NULL,created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(plan_id,revision)
);
CREATE TRIGGER interactive_proposal_immutable BEFORE UPDATE OR DELETE ON kickoff.interactive_proposal_version FOR EACH ROW EXECUTE FUNCTION kickoff.reject_review_mutation();
CREATE TABLE kickoff.scenario_release (
 release_id uuid PRIMARY KEY,tenant_id uuid NOT NULL REFERENCES iam.tenant,project_id uuid NOT NULL REFERENCES project.project,
 deployment_id uuid REFERENCES project.deployment,scenario_key text NOT NULL CHECK(scenario_key='topology'),
 scenario_revision_id uuid NOT NULL REFERENCES kickoff.scenario_topology_version,
 readiness_id uuid NOT NULL REFERENCES kickoff.scenario_topology_check,cmdb_revision_id uuid NOT NULL REFERENCES cmdb.revision,
 payload jsonb NOT NULL,created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(scenario_revision_id,readiness_id,cmdb_revision_id)
);
CREATE INDEX kickoff_release_scope ON kickoff.scenario_release(tenant_id,project_id,scenario_key,release_id);
CREATE TRIGGER scenario_release_immutable BEFORE UPDATE OR DELETE ON kickoff.scenario_release FOR EACH ROW EXECUTE FUNCTION kickoff.reject_review_mutation();
CREATE TABLE kickoff.consumer_receipt (
 receipt_id uuid PRIMARY KEY,release_id uuid NOT NULL REFERENCES kickoff.scenario_release,consumer_module text NOT NULL,
 idempotency_key text NOT NULL,payload jsonb NOT NULL,created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(release_id,consumer_module,idempotency_key)
);
CREATE TRIGGER consumer_receipt_immutable BEFORE UPDATE OR DELETE ON kickoff.consumer_receipt FOR EACH ROW EXECUTE FUNCTION kickoff.reject_review_mutation();
INSERT INTO platform.ai_task_profile(task_profile,requires_knowledge_pack,max_tokens,timeout_seconds,per_import_budget)
VALUES('kickoff.interactive_engineering_plan',true,8192,120,131072);
-- Reuse the existing explicitly configured Kickoff model; do not alter any old task route.
UPDATE platform.ai_task_profile n SET primary_model_id=o.primary_model_id,fallback_model_id=o.fallback_model_id
FROM platform.ai_task_profile o WHERE n.task_profile='kickoff.interactive_engineering_plan' AND o.task_profile='kickoff.document_semantics';
-- +goose Down
DELETE FROM platform.ai_usage WHERE task_profile='kickoff.interactive_engineering_plan';
DELETE FROM platform.ai_task_profile WHERE task_profile='kickoff.interactive_engineering_plan';
DROP TABLE kickoff.consumer_receipt,kickoff.scenario_release,kickoff.interactive_proposal_version,kickoff.interactive_plan;
ALTER TABLE kickoff.source_document DROP COLUMN source_kind;
ALTER TABLE kickoff.import_job DROP COLUMN origin_mode;
