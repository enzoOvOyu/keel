-- +goose Up
ALTER TABLE kickoff.job DROP CONSTRAINT job_kind_check, DROP CONSTRAINT job_scope_check;
ALTER TABLE kickoff.job
 ADD CONSTRAINT job_kind_check CHECK (kind IN ('import','projection','knowledge_ingest','knowledge_pack','fabric','provision_boot')),
 ADD CONSTRAINT job_scope_check CHECK (
  (kind IN ('import','projection','fabric','provision_boot') AND tenant_id IS NOT NULL AND project_id IS NOT NULL)
  OR (kind IN ('knowledge_ingest','knowledge_pack') AND tenant_id IS NULL AND project_id IS NULL)
 );

ALTER TABLE provision.install_target
 ADD COLUMN boot_prepare_job_id uuid REFERENCES kickoff.job(job_id) ON DELETE SET NULL,
 ADD COLUMN boot_prepare_message text;
CREATE INDEX provision_install_target_boot_prepare_job
 ON provision.install_target(boot_prepare_job_id) WHERE boot_prepare_job_id IS NOT NULL;

-- +goose Down
-- +goose StatementBegin
DO $migration$
BEGIN
 IF EXISTS (SELECT 1 FROM kickoff.job WHERE kind='provision_boot')
  OR EXISTS (SELECT 1 FROM provision.install_target WHERE boot_prepare_job_id IS NOT NULL OR boot_prepare_message IS NOT NULL)
 THEN
  RAISE EXCEPTION 'Provision boot preparation history must be retained';
 END IF;
END
$migration$;
-- +goose StatementEnd
ALTER TABLE provision.install_target DROP COLUMN boot_prepare_job_id, DROP COLUMN boot_prepare_message;
ALTER TABLE kickoff.job DROP CONSTRAINT job_kind_check, DROP CONSTRAINT job_scope_check;
ALTER TABLE kickoff.job
 ADD CONSTRAINT job_kind_check CHECK (kind IN ('import','projection','knowledge_ingest','knowledge_pack','fabric')),
 ADD CONSTRAINT job_scope_check CHECK (
  (kind IN ('import','projection','fabric') AND tenant_id IS NOT NULL AND project_id IS NOT NULL)
  OR (kind IN ('knowledge_ingest','knowledge_pack') AND tenant_id IS NULL AND project_id IS NULL)
 );
