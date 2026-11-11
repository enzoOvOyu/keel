-- +goose Up
ALTER TABLE kickoff.candidate ADD COLUMN model_enrichment jsonb;
CREATE TABLE kickoff.review_task (
 task_id uuid PRIMARY KEY, import_id uuid NOT NULL REFERENCES kickoff.import_job,
 actor_id uuid NOT NULL REFERENCES iam.app_user, worker_job_id uuid NOT NULL REFERENCES kickoff.job,
 state text NOT NULL DEFAULT 'preparing' CHECK(state IN('preparing','ready','running','succeeded')),
 action text CHECK(action IN('accept','reject')), reason text NOT NULL DEFAULT '',
 total integer NOT NULL DEFAULT 0, prepared integer NOT NULL DEFAULT 0,
 processed integer NOT NULL DEFAULT 0, accepted integer NOT NULL DEFAULT 0,
 skipped integer NOT NULL DEFAULT 0, ready integer NOT NULL DEFAULT 0,
 model_matched integer NOT NULL DEFAULT 0, model_unmatched integer NOT NULL DEFAULT 0,
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX review_task_import_idx ON kickoff.review_task(import_id,task_id DESC);
CREATE TABLE kickoff.review_task_item (
 task_id uuid NOT NULL REFERENCES kickoff.review_task ON DELETE CASCADE,
 candidate_id uuid NOT NULL REFERENCES kickoff.candidate,
 candidate_revision bigint NOT NULL,
 state text NOT NULL DEFAULT 'pending' CHECK(state IN('pending','prepared','done','skipped')),
 PRIMARY KEY(task_id,candidate_id)
);
-- +goose Down
DROP TABLE kickoff.review_task_item,kickoff.review_task;
ALTER TABLE kickoff.candidate DROP COLUMN model_enrichment;
