-- +goose Up
ALTER TABLE kickoff.review_task DROP CONSTRAINT review_task_state_check;
ALTER TABLE kickoff.review_task ADD CONSTRAINT review_task_state_check CHECK(state IN('preparing','ready','running','frozen','committing','succeeded','cancelled'));
ALTER TABLE kickoff.review_task ADD COLUMN frozen_at timestamptz, ADD COLUMN frozen_by uuid REFERENCES iam.app_user;
ALTER TABLE kickoff.review_task_item ADD COLUMN snapshot jsonb;
-- Recover already-approved, uncommitted data as a frozen batch; do not create new decisions or CMDB facts.
-- +goose StatementBegin
DO $$
DECLARE source record; recovered uuid; worker uuid; random_hex text;
BEGIN
 FOR source IN SELECT j.import_id,j.tenant_id,j.project_id,j.created_by,count(c.candidate_id) n
 FROM kickoff.import_job j JOIN kickoff.candidate c USING(import_id)
 WHERE c.review_state='accepted' AND c.committed_at IS NULL AND j.state<>'committing'
 GROUP BY j.import_id LOOP
  UPDATE kickoff.job SET cancel_requested=true,status=CASE WHEN status='queued' THEN 'cancelled' ELSE status END
   WHERE job_id IN(SELECT worker_job_id FROM kickoff.review_task WHERE import_id=source.import_id AND state IN('preparing','ready','running'));
  UPDATE kickoff.review_task SET state='cancelled',updated_at=now() WHERE import_id=source.import_id AND state IN('preparing','ready','running');
  random_hex:=replace(gen_random_uuid()::text,'-','');
  recovered:=(lpad(to_hex((extract(epoch FROM clock_timestamp())*1000)::bigint),12,'0')||'7'||substr(random_hex,14,3)||substr(random_hex,17,16))::uuid;
  worker:=gen_random_uuid();
  INSERT INTO kickoff.job(job_id,tenant_id,project_id,kind,idempotency_key,payload,status)
   VALUES(worker,source.tenant_id,source.project_id,'import','frozen-recovery:'||recovered,jsonb_build_object('import_id',source.import_id,'operation','review_task','task_id',recovered,'actor_id',source.created_by),'succeeded');
  INSERT INTO kickoff.review_task(task_id,import_id,actor_id,worker_job_id,state,action,total,prepared,processed,accepted,ready,frozen_at,frozen_by)
   VALUES(recovered,source.import_id,source.created_by,worker,'frozen','accept',source.n,source.n,source.n,source.n,source.n,now(),NULL);
  INSERT INTO kickoff.review_task_item(task_id,candidate_id,candidate_revision,state,snapshot)
   SELECT recovered,c.candidate_id,c.revision,'done',jsonb_build_object('snapshot_version','1','candidate_revision',c.revision,'candidate_id',c.candidate_id,'import_id',c.import_id,'source_document_id',c.source_document_id,'source_checksum',(SELECT checksum FROM kickoff.source_document WHERE source_document_id=c.source_document_id),'content',c.content,'resolution',c.resolution,'diff',c.diff,'model_revision_id',c.model_revision_id,'target_ci_id',c.target_ci_id,'target_revision',c.target_revision,'model_enrichment',c.model_enrichment,'identity_plan',c.identity_plan,'domain_plan',c.domain_plan,'decision_id',c.decision_id)
   FROM kickoff.candidate c WHERE c.import_id=source.import_id AND c.review_state='accepted' AND c.committed_at IS NULL;
 END LOOP;
END $$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION kickoff.keep_frozen_candidate() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF OLD.snapshot IS NOT NULL AND NEW.snapshot IS DISTINCT FROM OLD.snapshot THEN RAISE EXCEPTION 'Frozen candidate snapshot is immutable'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER keep_frozen_candidate BEFORE UPDATE ON kickoff.review_task_item FOR EACH ROW EXECUTE FUNCTION kickoff.keep_frozen_candidate();
-- +goose Down
DROP TRIGGER keep_frozen_candidate ON kickoff.review_task_item;
DROP FUNCTION kickoff.keep_frozen_candidate();
ALTER TABLE kickoff.review_task_item DROP COLUMN snapshot;
ALTER TABLE kickoff.review_task DROP COLUMN frozen_at,DROP COLUMN frozen_by;
UPDATE kickoff.review_task SET state='succeeded' WHERE state='frozen';
ALTER TABLE kickoff.review_task DROP CONSTRAINT review_task_state_check;
ALTER TABLE kickoff.review_task ADD CONSTRAINT review_task_state_check CHECK(state IN('preparing','ready','running','committing','succeeded','cancelled'));
