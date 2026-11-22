package kickoff

import (
	"context"

	"github.com/google/uuid"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/kickoff/skill"
)

func (s *Service) summarizeEngineering(ctx context.Context, j jobs.Job, id uuid.UUID) error {
	generation, _, err := s.engineeringRevision(ctx, id)
	if err != nil {
		return err
	}
	var summarized bool
	if err = s.IAM.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM kickoff.engineering_checkpoint
 WHERE import_id=$1 AND normalization_generation=$2 AND skill_version=$3 AND step='summary'
   AND subject_id=$1 AND worker_job_id=$4 AND state='succeeded')`, id, generation, skill.Version, j.ID).Scan(&summarized); err != nil || summarized {
		return err
	}
	var summary map[string]any
	var profiles []string
	err = s.IAM.Pool.QueryRow(ctx, `WITH recognized AS MATERIALIZED (
 SELECT f.entity_type kind,c.review_state,c.issue_type,c.model_revision_id,
   f.attributes#>>'{engineering,source.record_kind}' record_kind,
   f.attributes->>'source_group' source_group,
   COALESCE(f.attributes#>>'{engineering,cable.speed}','') speed,
   f.attributes ?& ARRAY['source_group','endpoint_a','endpoint_b'] grouped_connection,
   (SELECT count(*) FROM jsonb_object_keys(COALESCE(f.attributes->'engineering','{}'))) engineering_values
 FROM kickoff.candidate c CROSS JOIN LATERAL jsonb_to_record(c.content) f(entity_type text,attributes jsonb)
 WHERE c.import_id=$1 AND c.review_state<>'superseded'
)
SELECT jsonb_build_object(
 'skill_version',$3::text,
 'recognized_by_type',COALESCE((SELECT jsonb_object_agg(kind,n) FROM(SELECT kind,count(*) n FROM recognized GROUP BY 1)t),'{}'),
 'workbook_engineering_results',COALESCE((
    SELECT jsonb_object_agg(kind,n) FROM (
      SELECT record_kind kind,count(*) n
      FROM recognized WHERE review_state<>'rejected'
        AND record_kind IS NOT NULL
      GROUP BY 1
    ) records),'{}'),
 'retained_engineering_values',(SELECT COALESCE(sum(engineering_values),0) FROM recognized),
 'model_matches',(SELECT count(*) FROM recognized WHERE model_revision_id IS NOT NULL),
 'issues',COALESCE((SELECT jsonb_object_agg(issue_type,n) FROM(SELECT issue_type,count(*) n FROM recognized WHERE review_state='needs_input' GROUP BY issue_type)t),'{}'),
 'role_groups_recognized',(SELECT count(*) FROM kickoff.engineering_checkpoint WHERE import_id=$1 AND normalization_generation=$2 AND skill_version=$3 AND step='roles' AND result->'proposal'<>'null'::jsonb),
 'role_groups_without_proposal',(SELECT count(*) FROM kickoff.engineering_checkpoint WHERE import_id=$1 AND normalization_generation=$2 AND skill_version=$3 AND step='roles' AND result->>'failure_code'='ROLE_REQUIRES_REVIEW'),
 'skill_issues',COALESCE((SELECT jsonb_agg(jsonb_build_object('step',step,'subject_id',subject_id,'code',result->>'failure_code')) FROM kickoff.engineering_checkpoint WHERE import_id=$1 AND normalization_generation=$2 AND skill_version=$3 AND COALESCE(result->>'failure_code','') NOT IN ('','ROLE_REQUIRES_REVIEW')),'[]'),
 'source_context_rows',(SELECT COALESCE(sum((result->>'context_rows')::int),0) FROM kickoff.engineering_checkpoint WHERE import_id=$1 AND normalization_generation=$2 AND skill_version=$3 AND step='extract'),
  'source_connection_groups',COALESCE((SELECT jsonb_agg(jsonb_build_object('name',name,'speed',speed,'count',n) ORDER BY name,speed) FROM(
    SELECT source_group name,speed,count(*) n
    FROM recognized WHERE review_state<>'rejected' AND kind='physical_connection'
    AND grouped_connection
    GROUP BY 1,2) g),'[]'),
 'fact_state','candidate','formal_cmdb_write',false), equipment_profiles
 FROM kickoff.import_job WHERE import_id=$1`, id, generation, skill.Version).Scan(&summary, &profiles)
	if err != nil {
		return err
	}
	inventory, err := s.sourceRackInventory(ctx, id)
	if err != nil {
		return err
	}
	summary["source_nvl72_racks"] = rackSourceArchitecture(inventory, profiles)
	summary["recognition_knowledge"], err = s.recognitionKnowledgeSummary(ctx, id, generation)
	if err != nil {
		return err
	}
	summary["recognition_connections"], err = s.recognitionLinkSummary(ctx, id)
	if err != nil {
		return err
	}
	tx, err := s.IAM.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = fence(ctx, tx, j); err != nil {
		return err
	}
	if err = engineeringCheckpoint(ctx, tx, j, id, generation, "summary", id, "succeeded", summary); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
