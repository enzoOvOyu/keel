package kickoff

import (
	"context"
	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	c "keel/services/api/internal/kickoffclient"
	"net/http"
)

func (s *Service) reuseProjectRacks(w http.ResponseWriter, r *http.Request) error {
	project, e := s.interactiveScope(r, s.IAM.Pool, "kickoff.import.create")
	if e != nil {
		return e
	}
	principal := *iam.Current(r)
	principal.ProjectID = &project
	var in c.KickoffPlanningRackReuseRequest
	if e := iam.Decode(r, &in); e != nil {
		return e
	}
	if len(in.RackIds) == 0 || len(in.RackIds) > 2000 {
		return iam.Invalid
	}
	reader, ok := s.CMDB.(interface {
		ReadPlanningRackResources(context.Context, iam.Principal, []uuid.UUID, bool) ([]c.KickoffInteractiveRackResource, error)
	})
	if !ok {
		return iam.Unavailable
	}
	resources, e := reader.ReadPlanningRackResources(r.Context(), principal, in.RackIds, in.PlanRegisteredCapacity)
	if e != nil {
		return e
	}
	iam.JSON(w, 200, c.KickoffPlanningRackReuseResult{Resources: resources})
	return nil
}
