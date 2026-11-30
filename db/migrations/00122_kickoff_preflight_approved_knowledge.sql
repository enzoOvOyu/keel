-- +goose Up
-- 前置核查沿用交互式规划的 AI 配置，默认配置也应允许已批准的知识包。
UPDATE platform.ai_task_profile
SET allowed_data_classes = array_append(allowed_data_classes, 'approved_knowledge')
WHERE task_profile = 'kickoff.interactive_engineering_plan' AND revision = 1
  AND allowed_data_classes = ARRAY['project_evidence', 'canonical_rules']::text[];

-- +goose Down
UPDATE platform.ai_task_profile
SET allowed_data_classes = array_remove(allowed_data_classes, 'approved_knowledge')
WHERE task_profile = 'kickoff.interactive_engineering_plan' AND revision = 1
  AND allowed_data_classes = ARRAY['project_evidence', 'canonical_rules', 'approved_knowledge']::text[];
