package kickoff

import (
	"net/http"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/planning"
	c "keel/services/api/internal/kickoffclient"
)

func (s *Service) previewNetworkLinks(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.interactiveScope(r, s.IAM.Pool, "kickoff.import.read"); err != nil {
		return err
	}
	var req c.KickoffNetworkPreviewInput
	if err := iam.Decode(r, &req); err != nil {
		return err
	}
	input := c.KickoffInteractiveInput{
		DeviceGroups: req.DeviceGroups, NetworkTechnology: c.KickoffInteractiveInputNetworkTechnology(req.NetworkTechnology),
		IncludeOob: req.IncludeOob, IncludeStorage: req.IncludeStorage,
		SiteConstraints: &c.KickoffSitePlanningConstraints{StorageGroups: req.StorageGroups},
	}
	if req.ComputePattern != nil {
		pattern := c.KickoffInteractiveInputComputePattern(*req.ComputePattern)
		input.ComputePattern = &pattern
	}
	group := r.URL.Query().Get("network_group")
	ids := []uuid.UUID{}
	seen := map[uuid.UUID]bool{}
	add := func(id *uuid.UUID) {
		if id != nil && !seen[*id] {
			seen[*id] = true
			ids = append(ids, *id)
		}
	}
	for _, g := range input.DeviceGroups {
		if deref(g.NetworkGroup) == group {
			add(g.ModelRevisionId)
		}
	}
	reader, ok := s.CMDB.(importModelTemplates)
	if !ok {
		return iam.Unavailable
	}
	actor := iam.Current(r)
	models, err := reader.ImportModelTemplates(r.Context(), *actor, ids)
	if err != nil {
		return err
	}
	ids = ids[:0]
	for _, model := range models {
		if model.AssemblyTemplates != nil {
			for _, member := range *model.AssemblyTemplates {
				if member.ExternalNetworkPurposes != nil && len(*member.ExternalNetworkPurposes) > 0 {
					add(member.ModelRevisionId)
				}
			}
		}
	}
	if len(ids) > 0 {
		members, err := reader.ImportModelTemplates(r.Context(), *actor, ids)
		if err != nil {
			return err
		}
		for id, model := range members {
			models[id] = model
		}
	}
	iam.JSON(w, http.StatusOK, planning.NetworkLinkPreview(input, group, models))
	return nil
}
