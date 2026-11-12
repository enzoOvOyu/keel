-- +goose Up
ALTER TABLE kickoff.review_task DROP CONSTRAINT review_task_state_check;
ALTER TABLE kickoff.review_task ADD CONSTRAINT review_task_state_check CHECK(state IN('preparing','ready','running','committing','succeeded','cancelled'));
-- Preserve the latest attempt; retire obsolete overlapping snapshots without deleting history.
-- +goose StatementBegin
DO $$
DECLARE old_task record;
BEGIN
 FOR old_task IN SELECT task_id,worker_job_id FROM (
  SELECT t.*,row_number() OVER(PARTITION BY t.import_id ORDER BY (t.state='running') DESC,t.created_at DESC) priority
  FROM kickoff.review_task t JOIN kickoff.job w ON w.job_id=t.worker_job_id
  WHERE t.state IN('preparing','ready','running') AND w.status NOT IN('failed','cancelled')
 ) ranked WHERE priority>1 LOOP
  UPDATE kickoff.job SET cancel_requested=true,status=CASE WHEN status='queued' THEN 'cancelled' ELSE status END WHERE job_id=old_task.worker_job_id;
  UPDATE kickoff.review_task SET state='cancelled',updated_at=now() WHERE task_id=old_task.task_id;
 END LOOP;
END $$;
-- +goose StatementEnd
-- +goose Down
UPDATE kickoff.review_task SET state='succeeded' WHERE state IN('cancelled','committing');
ALTER TABLE kickoff.review_task DROP CONSTRAINT review_task_state_check;
ALTER TABLE kickoff.review_task ADD CONSTRAINT review_task_state_check CHECK(state IN('preparing','ready','running','succeeded'));
