-- +goose Up
ALTER TABLE kickoff.review_task ADD COLUMN inference_count integer NOT NULL DEFAULT 0;
ALTER TABLE kickoff.review_task DROP CONSTRAINT review_task_action_check;
ALTER TABLE kickoff.review_task ADD CONSTRAINT review_task_action_check CHECK(action IN('accept','reject','confirm_inferences'));
-- +goose Down
ALTER TABLE kickoff.review_task DROP CONSTRAINT review_task_action_check;
ALTER TABLE kickoff.review_task DROP COLUMN inference_count;
ALTER TABLE kickoff.review_task ADD CONSTRAINT review_task_action_check CHECK(action IN('accept','reject'));
