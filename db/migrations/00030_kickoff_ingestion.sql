-- +goose Up
CREATE TABLE kickoff.source_document (
 source_document_id uuid PRIMARY KEY, tenant_id uuid NOT NULL REFERENCES iam.tenant,
 project_id uuid NOT NULL REFERENCES project.project, deployment_id uuid REFERENCES project.deployment,
 created_by uuid NOT NULL REFERENCES iam.app_user, filename text NOT NULL, mime_type text NOT NULL,
 size_bytes bigint NOT NULL CHECK(size_bytes BETWEEN 1 AND 67108864), checksum text NOT NULL,
 object_key text NOT NULL UNIQUE, scan_state text NOT NULL DEFAULT 'pending', parse_state text NOT NULL DEFAULT 'not_started',
 revision bigint NOT NULL DEFAULT 1, failure jsonb, created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(source_document_id,tenant_id,project_id)
);
CREATE TABLE kickoff.import_job (
 import_id uuid PRIMARY KEY,tenant_id uuid NOT NULL REFERENCES iam.tenant,project_id uuid NOT NULL REFERENCES project.project,
 deployment_id uuid REFERENCES project.deployment,created_by uuid NOT NULL REFERENCES iam.app_user,
 display_name text NOT NULL,mode text NOT NULL CHECK(mode IN ('initial','incremental','reconcile','correction')),
 state text NOT NULL DEFAULT 'uploaded',revision bigint NOT NULL DEFAULT 1, versions jsonb NOT NULL,
 requested_intents jsonb NOT NULL DEFAULT '[]',active_stage text,failure jsonb,worker_job_id uuid REFERENCES kickoff.job,
 created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(import_id,tenant_id,project_id)
);
CREATE INDEX kickoff_import_scope ON kickoff.import_job(tenant_id,project_id,created_at DESC,import_id);
CREATE TABLE kickoff.import_file (
 import_id uuid NOT NULL,source_document_id uuid NOT NULL,tenant_id uuid NOT NULL,project_id uuid NOT NULL,
 state text NOT NULL DEFAULT 'pending',failure jsonb,PRIMARY KEY(import_id,source_document_id),
 FOREIGN KEY(import_id,tenant_id,project_id) REFERENCES kickoff.import_job(import_id,tenant_id,project_id),
 FOREIGN KEY(source_document_id,tenant_id,project_id) REFERENCES kickoff.source_document(source_document_id,tenant_id,project_id)
);
CREATE TABLE kickoff.mapping_profile (
 profile_id uuid PRIMARY KEY,tenant_id uuid NOT NULL REFERENCES iam.tenant,project_id uuid NOT NULL REFERENCES project.project,
 display_name text NOT NULL,revision bigint NOT NULL DEFAULT 1,created_by uuid NOT NULL REFERENCES iam.app_user
);
CREATE TABLE kickoff.mapping_revision (
 mapping_revision_id uuid PRIMARY KEY,profile_id uuid NOT NULL REFERENCES kickoff.mapping_profile,
 revision bigint NOT NULL,intent text NOT NULL,fields jsonb NOT NULL,reason text NOT NULL DEFAULT '',created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(profile_id,revision)
);
CREATE TABLE kickoff.section (
 section_id uuid PRIMARY KEY,import_id uuid NOT NULL REFERENCES kickoff.import_job,source_document_id uuid NOT NULL REFERENCES kickoff.source_document,
 name text NOT NULL,intent text,headers jsonb NOT NULL,metadata jsonb NOT NULL DEFAULT '{}',row_count integer NOT NULL DEFAULT 0,
 UNIQUE(import_id,source_document_id,name)
);
CREATE TABLE kickoff.chunk_run (
 chunk_id uuid PRIMARY KEY,import_id uuid NOT NULL REFERENCES kickoff.import_job,source_document_id uuid NOT NULL REFERENCES kickoff.source_document,
 section_id uuid REFERENCES kickoff.section,stage text NOT NULL,state text NOT NULL,attempt integer NOT NULL DEFAULT 1,
 normalization_revision text NOT NULL,row_start integer NOT NULL,row_count integer NOT NULL,checkpoint_revision bigint NOT NULL DEFAULT 1,failure jsonb,
 started_at timestamptz NOT NULL DEFAULT now(),finished_at timestamptz,
 UNIQUE(import_id,section_id,row_start,normalization_revision)
);
CREATE TABLE kickoff.evidence (
 evidence_id uuid PRIMARY KEY,import_id uuid NOT NULL REFERENCES kickoff.import_job,source_document_id uuid NOT NULL REFERENCES kickoff.source_document,
 locator jsonb NOT NULL,raw_value jsonb,normalized_value jsonb,normalization_rule_revision text NOT NULL
);
CREATE TABLE kickoff.candidate (
 candidate_id uuid PRIMARY KEY,import_id uuid NOT NULL REFERENCES kickoff.import_job,source_document_id uuid NOT NULL REFERENCES kickoff.source_document,
 chunk_id uuid NOT NULL REFERENCES kickoff.chunk_run,revision bigint NOT NULL DEFAULT 1,review_state text NOT NULL,
 change_kind text NOT NULL DEFAULT 'unresolved',content jsonb NOT NULL,risk text NOT NULL DEFAULT 'low',rule_results jsonb NOT NULL DEFAULT '[]',
 issue_type text NOT NULL,created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX kickoff_candidate_queue ON kickoff.candidate(import_id,issue_type,candidate_id);
CREATE INDEX kickoff_evidence_import ON kickoff.evidence(import_id,evidence_id);
CREATE TABLE kickoff.command_receipt (
 tenant_id uuid NOT NULL,actor_id uuid NOT NULL,operation text NOT NULL,idempotency_key text NOT NULL,
 request_hash text NOT NULL,resource_id uuid NOT NULL,created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(tenant_id,actor_id,operation,idempotency_key)
);
CREATE TABLE kickoff.stage_run (
 stage_run_id uuid PRIMARY KEY,import_id uuid NOT NULL REFERENCES kickoff.import_job,
 source_document_id uuid NOT NULL REFERENCES kickoff.source_document, worker_job_id uuid NOT NULL REFERENCES kickoff.job,
 stage text NOT NULL,state text NOT NULL CHECK(state IN ('running','succeeded','failed','cancelled')),
 attempt integer NOT NULL,output_rows integer NOT NULL DEFAULT 0,source_bytes bigint NOT NULL,
 started_at timestamptz NOT NULL DEFAULT now(),finished_at timestamptz,failure jsonb,
 UNIQUE(worker_job_id,source_document_id,stage,attempt)
);
CREATE INDEX kickoff_stage_import ON kickoff.stage_run(import_id,started_at);
ALTER TABLE kickoff.import_job ADD COLUMN normalization_generation bigint NOT NULL DEFAULT 1;
ALTER TABLE kickoff.import_job ADD COLUMN source_fingerprint text;
ALTER TABLE kickoff.import_job ADD COLUMN reprocess_of_import_id uuid REFERENCES kickoff.import_job;
CREATE INDEX kickoff_import_fingerprint ON kickoff.import_job(tenant_id,project_id,source_fingerprint);
-- +goose StatementBegin
CREATE FUNCTION kickoff.finish_ingestion_worker() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.status IN ('failed','cancelled') THEN
  UPDATE kickoff.import_job SET state=NEW.status,active_stage=NULL,revision=revision+1,updated_at=now(),
   failure=jsonb_build_object('code',CASE WHEN NEW.status='cancelled' THEN 'IMPORT_CANCELLED' ELSE 'WORKER_ATTEMPTS_EXHAUSTED' END,'message','Import processing stopped','retryable',true,'stage','ingestion','chunk_id',NULL,'evidence_refs','[]'::jsonb,'request_id',NEW.job_id)
   WHERE worker_job_id=NEW.job_id AND state IN ('scanning','extracting','inspecting','normalizing');
  UPDATE kickoff.stage_run SET state=NEW.status,finished_at=now() WHERE worker_job_id=NEW.job_id AND state='running';
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER kickoff_worker_finished AFTER UPDATE OF status ON kickoff.job FOR EACH ROW EXECUTE FUNCTION kickoff.finish_ingestion_worker();

-- +goose Down
DROP TRIGGER kickoff_worker_finished ON kickoff.job;
DROP FUNCTION kickoff.finish_ingestion_worker();
DROP TABLE kickoff.stage_run;
DROP TABLE kickoff.command_receipt,kickoff.candidate,kickoff.evidence,kickoff.chunk_run,kickoff.section,kickoff.mapping_revision,kickoff.mapping_profile,kickoff.import_file,kickoff.import_job,kickoff.source_document;
