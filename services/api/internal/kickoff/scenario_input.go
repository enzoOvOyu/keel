package kickoff

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
)

type scenarioInputSelection struct {
	ImportID     *uuid.UUID `json:"import_id,omitempty"`
	GenerationID *uuid.UUID `json:"generation_id,omitempty"`
}

type scenarioInputCapture interface {
	CaptureKickoffInput(context.Context, pgx.Tx, iam.Principal, cm.CmdbRevisionCreate) (uuid.UUID, error)
}

func (s *Service) completedScenarioInput(r *http.Request, project uuid.UUID, dep *uuid.UUID, in scenarioInputSelection) (uuid.UUID, error) {
	ctx, actor := r.Context(), *iam.Current(r)
	if in.ImportID != nil && in.GenerationID != nil {
		return uuid.Nil, iam.Invalid
	}
	tx, err := s.IAM.Pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	defer tx.Rollback(ctx)
	var source uuid.UUID
	var revision *uuid.UUID
	var committedAt time.Time
	err = tx.QueryRow(ctx, `
SELECT j.import_id,(j.versions->>'committed_cmdb_revision_id')::uuid,
       (SELECT max(c.committed_at) FROM kickoff.candidate c WHERE c.import_id=j.import_id)
FROM kickoff.import_job j
JOIN kickoff.project_mode mode ON mode.project_id=j.project_id AND mode.mode=j.origin_mode
LEFT JOIN kickoff.planning_run g ON g.staging_import_id=j.import_id
WHERE j.tenant_id=$1 AND j.project_id=$2 AND j.deployment_id IS NOT DISTINCT FROM $3::uuid
  AND j.state='completed'
  AND EXISTS (SELECT 1 FROM kickoff.candidate c WHERE c.import_id=j.import_id AND c.committed_at IS NOT NULL)
  AND ($4::uuid IS NULL OR j.import_id=$4)
  AND (j.origin_mode='source_import' AND $5::uuid IS NULL
       OR j.origin_mode='interactive_engineering' AND (
          g.staging_state='succeeded' AND ($5::uuid IS NULL OR g.generation_id=$5)
          OR $4::uuid IS NOT NULL AND g.generation_id IS NULL AND EXISTS (
            SELECT 1 FROM kickoff.interactive_plan p WHERE p.plan_id=j.import_id)))
ORDER BY 3 DESC,j.import_id DESC LIMIT 1 FOR UPDATE OF j`, actor.TenantID, project, dep, in.ImportID, in.GenerationID).Scan(&source, &revision, &committedAt)
	if err == pgx.ErrNoRows {
		return uuid.Nil, &iam.Failure{Status: 422, Code: "SCENARIO_PLANNING_COMMIT_REQUIRED", Message: "请先确认资料并完成入库，再发起场景核算。"}
	}
	if err != nil {
		return uuid.Nil, err
	}
	if revision != nil {
		return *revision, tx.Commit(ctx)
	}
	id, err := s.pinScenarioInput(ctx, tx, actor, project, dep, source, committedAt)
	if err != nil {
		return uuid.Nil, err
	}
	return id, tx.Commit(ctx)
}

func (s *Service) pinScenarioInput(ctx context.Context, tx pgx.Tx, actor iam.Principal, project uuid.UUID, dep *uuid.UUID, source uuid.UUID, committedAt time.Time) (uuid.UUID, error) {
	id, err := s.captureCommittedInput(ctx, tx, actor, project, dep, source, committedAt)
	if err != nil {
		return uuid.Nil, err
	}
	if _, err = tx.Exec(ctx, `UPDATE kickoff.import_job SET versions=jsonb_set(versions,'{committed_cmdb_revision_id}',to_jsonb($2::uuid)) WHERE import_id=$1`, source, id); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

func (s *Service) captureScenarioInput(ctx context.Context, tx pgx.Tx, actor iam.Principal, project uuid.UUID, dep *uuid.UUID, source uuid.UUID, committedAt time.Time) (uuid.UUID, error) {
	capture, ok := s.CMDB.(scenarioInputCapture)
	if !ok {
		return uuid.Nil, iam.Unavailable
	}
	return capture.CaptureKickoffInput(ctx, tx, actor, cm.CmdbRevisionCreate{
		ProjectId: project, DeploymentId: dep, ValidAt: committedAt, SourceRevisionIds: []string{source.String()},
	})
}

func (s *Service) prepareScenarioInput(w http.ResponseWriter, r *http.Request) error {
	project, dep, err := queryScope(r)
	if err != nil {
		return err
	}
	if err = s.scope(r, s.IAM.Pool, project, dep, "kickoff.scenario.prepare"); err != nil {
		return err
	}
	var in scenarioInputSelection
	if err = iam.Decode(r, &in); err != nil {
		return err
	}
	revision, err := s.completedScenarioInput(r, project, dep, in)
	if err != nil {
		return err
	}
	out := map[string]any{"cmdb_revision_id": revision}
	var report json.RawMessage
	err = s.IAM.Pool.QueryRow(r.Context(), `SELECT versions->'fabric_gap_report' FROM kickoff.import_job
WHERE tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid
  AND versions->>'committed_cmdb_revision_id'=$4 LIMIT 1`, iam.Current(r).TenantID, project, dep, revision.String()).Scan(&report)
	if err != nil && err != pgx.ErrNoRows {
		return err
	}
	if len(report) != 0 && string(report) != "null" {
		out["fabric_gap_report"] = report
	}
	iam.JSON(w, http.StatusOK, out)
	return nil
}
