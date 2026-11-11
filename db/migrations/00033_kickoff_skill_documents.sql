-- +goose Up
ALTER TABLE kickoff.section ADD COLUMN mapping_suggestion jsonb;
CREATE TABLE kickoff.parsed_artifact (
 chunk_id uuid PRIMARY KEY REFERENCES kickoff.chunk_run(chunk_id),
 object_key text NOT NULL,
 sha256 text NOT NULL CHECK(length(sha256)=64),
 byte_size bigint NOT NULL CHECK(byte_size>=0),
 parser_revision text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
-- Project structure semantics needs canonical rules and project evidence, not vendor claims.
-- Preserve explicitly customized profiles.
UPDATE platform.ai_task_profile SET requires_knowledge_pack=false, revision=revision+1
 WHERE task_profile='kickoff.document_semantics' AND revision=1 AND requires_knowledge_pack;
-- +goose Down
DROP TABLE kickoff.parsed_artifact;
ALTER TABLE kickoff.section DROP COLUMN mapping_suggestion;
