-- +goose Up
ALTER TABLE platform.ai_model ADD COLUMN structured_output_mode text NOT NULL DEFAULT 'json_object' CHECK(structured_output_mode IN ('json_object','text'));
ALTER TABLE kickoff.job ALTER COLUMN tenant_id DROP NOT NULL;
ALTER TABLE kickoff.job ALTER COLUMN project_id DROP NOT NULL;
ALTER TABLE kickoff.job DROP CONSTRAINT job_kind_check;
ALTER TABLE kickoff.job ADD CONSTRAINT job_kind_check CHECK(kind IN ('import','projection','knowledge_ingest','knowledge_pack'));
ALTER TABLE kickoff.job ADD CONSTRAINT job_scope_check CHECK((kind IN ('import','projection') AND tenant_id IS NOT NULL AND project_id IS NOT NULL) OR (kind IN ('knowledge_ingest','knowledge_pack') AND tenant_id IS NULL AND project_id IS NULL));
CREATE UNIQUE INDEX knowledge_job_key ON kickoff.job(kind,idempotency_key) WHERE tenant_id IS NULL AND project_id IS NULL;
CREATE TABLE platform.knowledge_source (
 source_id uuid PRIMARY KEY,source_revision_id uuid NOT NULL UNIQUE,revision bigint NOT NULL DEFAULT 1,
 title text NOT NULL,publisher text NOT NULL,canonical_url text NOT NULL,document_version text NOT NULL,
 applicability text NOT NULL,domain_tags text[] NOT NULL,license_note text NOT NULL,
 filename text NOT NULL,mime_type text NOT NULL,object_key text NOT NULL UNIQUE,checksum text NOT NULL,size_bytes bigint NOT NULL,
 state text NOT NULL DEFAULT 'uploaded' CHECK(state IN ('uploaded','scan_pending','extracting','pending_review','approved','rejected','superseded','withdrawn','quarantined','scan_failed','extraction_failed')),created_by uuid NOT NULL REFERENCES iam.app_user,
 reviewed_by uuid REFERENCES iam.app_user,reviewed_at timestamptz,review_reason text,
 supersedes_revision_id uuid REFERENCES platform.knowledge_source(source_revision_id),
 failure_code text,worker_job_id uuid REFERENCES kickoff.job,created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX knowledge_sources_created ON platform.knowledge_source(source_id);
CREATE TABLE platform.knowledge_chunk (
 chunk_id uuid PRIMARY KEY,source_revision_id uuid NOT NULL REFERENCES platform.knowledge_source(source_revision_id),
 ordinal integer NOT NULL,text text NOT NULL,page integer,section text,content_hash text NOT NULL,
 search_vector tsvector GENERATED ALWAYS AS (to_tsvector('english',text)) STORED,
 UNIQUE(source_revision_id,ordinal)
);
CREATE INDEX knowledge_fts ON platform.knowledge_chunk USING gin(search_vector);
CREATE INDEX knowledge_trgm ON platform.knowledge_chunk USING gin(text gin_trgm_ops);
CREATE TABLE platform.knowledge_pack (
 revision_id uuid PRIMARY KEY,display_name text NOT NULL,source_revision_ids uuid[] NOT NULL,
 canonical_schema_version text NOT NULL,rule_revision_ids text[] NOT NULL,mapping_revision_ids uuid[] NOT NULL,
 retrieval_config_revision text NOT NULL,regression_dataset_revision text NOT NULL,content_hash text NOT NULL,
 state text NOT NULL DEFAULT 'building' CHECK(state IN ('building','regressing','passed','failed')),regression_results jsonb NOT NULL DEFAULT '[]',
 created_by uuid NOT NULL REFERENCES iam.app_user,worker_job_id uuid REFERENCES kickoff.job,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE platform.knowledge_active(singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),revision_id uuid REFERENCES platform.knowledge_pack);
INSERT INTO platform.knowledge_active(singleton) VALUES(true);
CREATE TABLE platform.knowledge_command (
 actor_id uuid NOT NULL,operation text NOT NULL,idempotency_key text NOT NULL,request_hash text NOT NULL,resource_id uuid NOT NULL,
 PRIMARY KEY(actor_id,operation,idempotency_key)
);
-- Original bytes and pack membership/version metadata are immutable; only lifecycle can change.
-- +goose StatementBegin
CREATE FUNCTION platform.knowledge_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_TABLE_NAME='knowledge_source' AND (to_jsonb(OLD)-ARRAY['state','revision','reviewed_by','reviewed_at','review_reason','failure_code','worker_job_id']) IS DISTINCT FROM (to_jsonb(NEW)-ARRAY['state','revision','reviewed_by','reviewed_at','review_reason','failure_code','worker_job_id']) THEN RAISE EXCEPTION 'immutable source revision'; END IF;
 IF TG_TABLE_NAME='knowledge_pack' AND (to_jsonb(OLD)-ARRAY['state','regression_results','worker_job_id']) IS DISTINCT FROM (to_jsonb(NEW)-ARRAY['state','regression_results','worker_job_id']) THEN RAISE EXCEPTION 'immutable knowledge pack'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER knowledge_source_immutable BEFORE UPDATE ON platform.knowledge_source FOR EACH ROW EXECUTE FUNCTION platform.knowledge_immutable();
CREATE TRIGGER knowledge_pack_immutable BEFORE UPDATE ON platform.knowledge_pack FOR EACH ROW EXECUTE FUNCTION platform.knowledge_immutable();
-- +goose StatementBegin
CREATE FUNCTION platform.knowledge_job_failed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.status IN ('failed','cancelled') AND OLD.status IS DISTINCT FROM NEW.status THEN
  UPDATE platform.knowledge_source SET state='extraction_failed',failure_code='WORKER_EXHAUSTED',revision=revision+1 WHERE worker_job_id=NEW.job_id AND state IN ('scan_pending','extracting');
  UPDATE platform.knowledge_pack SET state='failed',regression_results='[{"code":"WORKER_EXHAUSTED","passed":false}]' WHERE worker_job_id=NEW.job_id AND state IN ('building','regressing');
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER knowledge_job_failed AFTER UPDATE OF status ON kickoff.job FOR EACH ROW EXECUTE FUNCTION platform.knowledge_job_failed();
CREATE TABLE kickoff.skill_invocation (
 invocation_id uuid PRIMARY KEY,import_id uuid NOT NULL REFERENCES kickoff.import_job,
 section_id uuid NOT NULL REFERENCES kickoff.section,normalization_generation bigint NOT NULL,
 task_profile text NOT NULL,skill_version text NOT NULL,prompt_version text NOT NULL,
 knowledge_pack_revision uuid REFERENCES platform.knowledge_pack,provider_id uuid,model_id uuid,
 state text NOT NULL CHECK(state IN ('disabled','unavailable','awaiting_review')),
 failure_code text NOT NULL DEFAULT '',attempts integer NOT NULL,envelope jsonb,created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(import_id,section_id,normalization_generation)
);
-- +goose Down
ALTER TABLE platform.ai_model DROP COLUMN structured_output_mode;
DROP TABLE kickoff.skill_invocation;
DROP TRIGGER knowledge_job_failed ON kickoff.job;
DROP FUNCTION platform.knowledge_job_failed();
DROP TABLE platform.knowledge_command,platform.knowledge_active,platform.knowledge_pack,platform.knowledge_chunk,platform.knowledge_source;
DROP FUNCTION platform.knowledge_immutable();
DROP INDEX kickoff.knowledge_job_key;
DELETE FROM kickoff.job WHERE kind IN ('knowledge_ingest','knowledge_pack');
ALTER TABLE kickoff.job DROP CONSTRAINT job_scope_check;
ALTER TABLE kickoff.job DROP CONSTRAINT job_kind_check;
ALTER TABLE kickoff.job ADD CONSTRAINT job_kind_check CHECK(kind IN ('import','projection'));
ALTER TABLE kickoff.job ALTER COLUMN tenant_id SET NOT NULL;
ALTER TABLE kickoff.job ALTER COLUMN project_id SET NOT NULL;
