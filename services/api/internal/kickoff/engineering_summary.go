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
	var summary map[string]any
	var profiles []string
	err = s.IAM.Pool.QueryRow(ctx, `SELECT jsonb_build_object(
 'skill_version',$3::text,
 'recognized_by_type',COALESCE((SELECT jsonb_object_agg(kind,n) FROM(SELECT content->>'entity_type' kind,count(*) n FROM kickoff.candidate WHERE import_id=$1 AND review_state<>'superseded' GROUP BY 1)t),'{}'),
 'workbook_engineering_results',COALESCE((
    SELECT jsonb_object_agg(kind,n) FROM (
      SELECT content#>>'{attributes,engineering,source.record_kind}' kind,count(*) n
      FROM kickoff.candidate WHERE import_id=$1 AND review_state NOT IN('superseded','rejected')
        AND content#>>'{attributes,engineering,source.record_kind}' IS NOT NULL
      GROUP BY 1
    ) records),'{}'),
 'retained_engineering_values',(SELECT count(*) FROM kickoff.candidate c CROSS JOIN LATERAL jsonb_object_keys(COALESCE(c.content->'attributes'->'engineering','{}')) k WHERE c.import_id=$1 AND c.review_state<>'superseded'),
 'model_matches',(SELECT count(*) FROM kickoff.candidate WHERE import_id=$1 AND review_state<>'superseded' AND model_revision_id IS NOT NULL),
 'issues',COALESCE((SELECT jsonb_object_agg(issue_type,n) FROM(SELECT issue_type,count(*) n FROM kickoff.candidate WHERE import_id=$1 AND review_state='needs_input' GROUP BY issue_type)t),'{}'),
 'role_groups_recognized',(SELECT count(*) FROM kickoff.engineering_checkpoint WHERE import_id=$1 AND normalization_generation=$2 AND skill_version=$3 AND step='roles' AND result->'proposal'<>'null'::jsonb),
 'skill_issues',COALESCE((SELECT jsonb_agg(jsonb_build_object('step',step,'subject_id',subject_id,'code',result->>'failure_code')) FROM kickoff.engineering_checkpoint WHERE import_id=$1 AND normalization_generation=$2 AND skill_version=$3 AND COALESCE(result->>'failure_code','')<>''),'[]'),
 'source_context_rows',(SELECT COALESCE(sum((result->>'context_rows')::int),0) FROM kickoff.engineering_checkpoint WHERE import_id=$1 AND normalization_generation=$2 AND skill_version=$3 AND step='extract'),
  'source_connection_groups',COALESCE((SELECT jsonb_agg(jsonb_build_object('name',name,'speed',speed,'count',n) ORDER BY name,speed) FROM(
    SELECT content->'attributes'->>'source_group' name, COALESCE(content->'attributes'->'engineering'->>'cable.speed','') speed,count(*) n
    FROM kickoff.candidate WHERE import_id=$1 AND review_state NOT IN('superseded','rejected') AND content->>'entity_type'='physical_connection'
    AND content->'attributes' ? 'source_group' AND content->'attributes' ? 'endpoint_a' AND content->'attributes' ? 'endpoint_b'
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
