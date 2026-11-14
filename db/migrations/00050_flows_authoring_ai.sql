-- +goose Up
INSERT INTO platform.ai_task_profile(task_profile,requires_knowledge_pack,max_tokens,timeout_seconds,per_import_budget)
VALUES('flows.authoring',false,8192,120,131072);
ALTER TABLE platform.ai_usage ALTER COLUMN import_id DROP NOT NULL;
ALTER TABLE platform.ai_usage ADD COLUMN project_id uuid REFERENCES project.project;
ALTER TABLE platform.ai_usage ADD COLUMN operation_id uuid;
CREATE INDEX ai_usage_operation ON platform.ai_usage(project_id,operation_id) WHERE operation_id IS NOT NULL;
-- +goose Down
DELETE FROM platform.ai_usage WHERE task_profile='flows.authoring';
ALTER TABLE platform.ai_usage DROP COLUMN operation_id, DROP COLUMN project_id;
ALTER TABLE platform.ai_usage ALTER COLUMN import_id SET NOT NULL;
DELETE FROM platform.ai_task_profile WHERE task_profile='flows.authoring';
