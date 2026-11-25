-- +goose Up
ALTER TABLE kickoff.job DROP CONSTRAINT job_kind_check, DROP CONSTRAINT job_scope_check;
ALTER TABLE kickoff.job ADD CONSTRAINT job_kind_check CHECK
    (kind IN ('import','projection','knowledge_ingest','knowledge_pack','fabric','provision_boot','provision_baseline','lifecycle_comparison','lifecycle_suite'));
ALTER TABLE kickoff.job ADD CONSTRAINT job_scope_check CHECK
    ((kind IN ('import','projection','fabric','provision_boot','provision_baseline','lifecycle_comparison','lifecycle_suite') AND tenant_id IS NOT NULL AND project_id IS NOT NULL)
    OR (kind IN ('knowledge_ingest','knowledge_pack') AND tenant_id IS NULL AND project_id IS NULL));

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM kickoff.job WHERE kind='provision_baseline') THEN
        RAISE EXCEPTION 'Provision baseline collection history must be retained';
    END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE kickoff.job DROP CONSTRAINT job_kind_check, DROP CONSTRAINT job_scope_check;
ALTER TABLE kickoff.job ADD CONSTRAINT job_kind_check CHECK
    (kind IN ('import','projection','knowledge_ingest','knowledge_pack','fabric','provision_boot','lifecycle_comparison','lifecycle_suite'));
ALTER TABLE kickoff.job ADD CONSTRAINT job_scope_check CHECK
    ((kind IN ('import','projection','fabric','provision_boot','lifecycle_comparison','lifecycle_suite') AND tenant_id IS NOT NULL AND project_id IS NOT NULL)
    OR (kind IN ('knowledge_ingest','knowledge_pack') AND tenant_id IS NULL AND project_id IS NULL));
