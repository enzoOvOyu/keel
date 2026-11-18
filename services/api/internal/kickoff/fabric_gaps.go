package kickoff

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	k "keel/services/api/internal/kickoffclient"
)

type fabricGapFacts interface {
	CaptureEngineeringRevision(context.Context, iam.Principal, string, cm.CmdbRevisionCreate) (cm.CmdbRevisionManifest, error)
	FabricInputGapCounts(context.Context, iam.Principal, uuid.UUID) (map[string]int, error)
}

func (s *Service) calculateFabricGaps(w http.ResponseWriter, r *http.Request) error {
	project, deployment, err := queryScope(r)
	if err != nil {
		return err
	}
	if err = s.scope(r, s.IAM.Pool, project, deployment, "kickoff.scenario.prepare"); err != nil {
		return err
	}
	var in k.KickoffCalculateFabricGapsJSONRequestBody
	if err = iam.Decode(r, &in); err != nil {
		return err
	}
	actor := *iam.Current(r)
	ctx := r.Context()
	var source uuid.UUID
	var committedAt time.Time
	err = s.IAM.Pool.QueryRow(ctx, `
SELECT j.import_id,j.updated_at
FROM kickoff.import_job j
JOIN kickoff.project_mode mode ON mode.project_id=j.project_id AND mode.mode=j.origin_mode
LEFT JOIN kickoff.planning_run g ON g.staging_import_id=j.import_id
WHERE j.tenant_id=$1 AND j.project_id=$2 AND j.deployment_id IS NOT DISTINCT FROM $3::uuid AND j.state='completed'
  AND (j.origin_mode='source_import' AND $4::uuid IS NULL
       OR j.origin_mode='interactive_engineering' AND g.staging_state='succeeded' AND ($4::uuid IS NULL OR g.generation_id=$4))
ORDER BY j.updated_at DESC,j.import_id DESC LIMIT 1`, actor.TenantID, project, deployment, in.GenerationId).Scan(&source, &committedAt)
	if err == pgx.ErrNoRows {
		return failure("FABRIC_PLANNING_COMMIT_REQUIRED")
	}
	if err != nil {
		return err
	}
	facts, ok := s.CMDB.(fabricGapFacts)
	if !ok {
		return iam.Unavailable
	}
	// Commit preparation can leave a baseline snapshot before any facts are written.
	// Anchor this check to the completed commit, including when the user retries.
	manifest, err := facts.CaptureEngineeringRevision(ctx, actor, "kickoff:fabric-gaps:"+source.String(), cm.CmdbRevisionCreate{
		ProjectId: project, DeploymentId: deployment, ValidAt: committedAt, SourceRevisionIds: []string{source.String()},
	})
	if err != nil {
		return err
	}
	counts, err := facts.FabricInputGapCounts(ctx, actor, manifest.CmdbRevision.RevisionId)
	if err != nil {
		return err
	}
	out := k.KickoffFabricGapReport{CmdbRevisionId: manifest.CmdbRevision.RevisionId, CalculatedAt: time.Now().UTC(), Items: []k.KickoffFabricGapItem{}}
	for _, code := range []string{"network_devices", "management_address", "loopback_address", "device_role", "model_revision", "interfaces", "ports", "interface_purpose", "connections", "connection_endpoints"} {
		if n := counts[code]; n > 0 {
			out.Items = append(out.Items, k.KickoffFabricGapItem{Code: k.KickoffFabricGapItemCode(code), Count: n})
		}
	}
	iam.JSON(w, http.StatusOK, out)
	return nil
}
