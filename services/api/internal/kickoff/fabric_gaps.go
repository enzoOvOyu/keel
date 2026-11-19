package kickoff

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	k "keel/services/api/internal/kickoffclient"
)

type fabricGapFacts interface {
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
	var in scenarioInputSelection
	if err = iam.Decode(r, &in); err != nil {
		return err
	}
	revision, err := s.completedScenarioInput(r, project, deployment, in)
	if err != nil {
		return err
	}
	facts, ok := s.CMDB.(fabricGapFacts)
	if !ok {
		return iam.Unavailable
	}
	counts, err := facts.FabricInputGapCounts(r.Context(), *iam.Current(r), revision)
	if err != nil {
		return err
	}
	out := k.KickoffFabricGapReport{CmdbRevisionId: revision, CalculatedAt: time.Now().UTC(), Items: []k.KickoffFabricGapItem{}}
	for _, code := range []string{"network_devices", "management_address", "loopback_address", "device_role", "model_revision", "interfaces", "ports", "interface_purpose", "connections", "connection_endpoints"} {
		if n := counts[code]; n > 0 {
			out.Items = append(out.Items, k.KickoffFabricGapItem{Code: k.KickoffFabricGapItemCode(code), Count: n})
		}
	}
	if _, err = s.IAM.Pool.Exec(r.Context(), `UPDATE kickoff.import_job
SET versions=jsonb_set(versions,'{fabric_gap_report}',$5::jsonb)
WHERE tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid
  AND versions->>'committed_cmdb_revision_id'=$4`, iam.Current(r).TenantID, project, deployment, revision.String(), marsh(out)); err != nil {
		return err
	}
	iam.JSON(w, http.StatusOK, out)
	return nil
}
