-- +goose Up
ALTER TABLE iam.role ADD COLUMN description text NOT NULL DEFAULT '';
-- 历史授权时间无证据，保留 NULL；新增授权记录实际时间。
ALTER TABLE iam.role_binding ADD COLUMN created_at timestamptz;
ALTER TABLE iam.role_binding ALTER COLUMN created_at SET DEFAULT now();
ALTER TABLE platform.ai_model ADD COLUMN display_name text NOT NULL DEFAULT '';
ALTER TABLE platform.ai_model ALTER COLUMN context_limit DROP NOT NULL;
ALTER TABLE platform.ai_model ALTER COLUMN output_limit DROP NOT NULL;
ALTER TABLE platform.ai_model ADD COLUMN last_test_at timestamptz;
ALTER TABLE platform.ai_provider ADD COLUMN last_test_at timestamptz;
ALTER TABLE iam.oidc_provider ADD COLUMN last_test_at timestamptz;
ALTER TABLE platform.ai_provider ALTER COLUMN region SET DEFAULT '';
ALTER TABLE platform.ai_provider ALTER COLUMN policy_evidence SET DEFAULT '';
ALTER TABLE platform.ai_provider ALTER COLUMN retention_terms SET DEFAULT '';
ALTER TABLE platform.ai_provider ALTER COLUMN training_terms SET DEFAULT '';
ALTER TABLE platform.ai_provider ALTER COLUMN timeout_seconds SET DEFAULT 30;
ALTER TABLE platform.ai_provider ALTER COLUMN concurrency_limit SET DEFAULT 2;
-- +goose Down
ALTER TABLE iam.role DROP COLUMN description;
ALTER TABLE iam.role_binding DROP COLUMN created_at;
ALTER TABLE platform.ai_model DROP COLUMN display_name, DROP COLUMN last_test_at;
ALTER TABLE platform.ai_provider DROP COLUMN last_test_at;
ALTER TABLE iam.oidc_provider DROP COLUMN last_test_at;
