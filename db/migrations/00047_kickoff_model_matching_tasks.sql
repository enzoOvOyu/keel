-- +goose Up
ALTER TABLE kickoff.review_task DROP CONSTRAINT review_task_action_check;
ALTER TABLE kickoff.review_task ADD CONSTRAINT review_task_action_check CHECK(action IN('accept','reject','confirm_inferences','match_models'));
-- +goose Down
-- Historical task actions remain readable; this additive capability is not erased.
SELECT 1;
