-- +goose Up
-- Repair only preparation counters created before source-intent adoption.
-- No candidate decision, frozen snapshot, or CMDB fact is changed.
UPDATE kickoff.review_task t SET ready=(
 SELECT count(*) FROM kickoff.review_task_item i JOIN kickoff.candidate c USING(candidate_id)
 WHERE i.task_id=t.task_id AND c.committed_at IS NULL AND (
 c.review_state IN('suggested','accepted') OR (
 c.review_state='needs_input' AND c.issue_type='CONNECTION_ENDPOINTS_REQUIRED'
 AND c.content->>'entity_type'='physical_connection'
 AND btrim(coalesce(c.content->'attributes'->>'endpoint_a',''))<>''
 AND btrim(coalesce(c.content->'attributes'->>'endpoint_b',''))<>''
 AND c.content->'attributes'->>'endpoint_a'<>c.content->'attributes'->>'endpoint_b'
 AND jsonb_array_length(c.content->'field_evidence')>0
 AND NOT EXISTS(SELECT 1 FROM jsonb_array_elements(c.rule_results) r WHERE r->>'rule_id'<>'CONNECTION_ENDPOINTS_REQUIRED')
 ))) WHERE t.state='ready';
-- +goose Down
-- Counters remain valid for their persisted selection; nothing to undo.
SELECT 1;
