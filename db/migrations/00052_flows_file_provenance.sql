-- +goose Up
-- Reference metadata only. File bytes and revision lifecycle remain in Kestra Namespace Files.
CREATE TABLE flows.file_provenance (
 project_id uuid NOT NULL REFERENCES project.project,
 path text NOT NULL,
 revision integer NOT NULL CHECK(revision>0),
 sha256 text NOT NULL CHECK(sha256 ~ '^[a-f0-9]{64}$'),
 size_bytes bigint NOT NULL CHECK(size_bytes>=0),
 source text NOT NULL DEFAULT 'keel_upload',
 created_by uuid NOT NULL REFERENCES iam.app_user,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(project_id,path,revision)
);
-- +goose Down
DROP TABLE flows.file_provenance;
