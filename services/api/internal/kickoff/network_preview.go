package kickoff

import (
	"fmt"
	"net/http"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/planning"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

func (s *Service) previewNetworkLinks(w http.ResponseWriter, r *http.Request) error {
	project, err := s.interactiveScope(r, s.IAM.Pool, "kickoff.import.read")
	if err != nil {
		return err
	}
	var req c.KickoffNetworkPreviewInput
	if err := decodeInteractiveDraft(r, &req); err != nil {
		return err
	}
	input := c.KickoffInteractiveInput{
		DeviceGroups: req.DeviceGroups, NetworkTechnology: c.KickoffInteractiveInputNetworkTechnology(req.NetworkTechnology),
		IncludeOob: req.IncludeOob, IncludeStorage: req.IncludeStorage,
		SiteConstraints: &c.KickoffSitePlanningConstraints{StorageGroups: req.StorageGroups, NetworkRequirements: req.NetworkRequirements},
	}
	if req.ComputePattern != nil {
		pattern := c.KickoffInteractiveInputComputePattern(*req.ComputePattern)
		input.ComputePattern = &pattern
	}
	if req.PlanningInput != nil {
		input = *req.PlanningInput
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
		if req.PlanningInput != nil || deref(g.NetworkGroup) == group {
			add(g.ModelRevisionId)
		}
	}
	for _, rack := range input.Resources {
		add(rack.ModelRevisionId)
	}
	for _, material := range deref(input.MaterialDemands) {
		add(&material.ModelRevisionId)
	}
	for _, choice := range deref(input.OpticChoices) {
		add(&choice)
	}
	if input.SiteConstraints != nil {
		for _, route := range deref(input.SiteConstraints.OpticalShuffleRoutes) {
			for _, revision := range route.CableModelRevisionIds {
				add(&revision)
			}
			for _, optic := range []*c.KickoffOpticalShuffleOptic{route.SourceOptic, route.DestinationOptic} {
				if optic != nil {
					add(&optic.ModelRevisionId)
				}
			}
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
	if err := applyPlanningModelProfiles(&input, models); err != nil {
		return err
	}
	if err := loadAssemblyMembers(r.Context(), *actor, reader, models); err != nil {
		return err
	}
	if req.PlanningInput == nil {
		iam.JSON(w, http.StatusOK, planning.NetworkLinkPreview(input, group, models))
		return nil
	}
	input = planning.ResolveAccessArchitecture(input, models)
	links := planning.ArchitecturePreview(input, group, models)
	input.DeviceGroups = slices.DeleteFunc(slices.Clone(input.DeviceGroups), func(g c.KickoffInteractiveDeviceGroup) bool {
		return deref(g.NetworkGroup) != group
	})
	if input.SiteConstraints != nil {
		site := *input.SiteConstraints
		storage := slices.DeleteFunc(slices.Clone(deref(site.StorageGroups)), func(plan c.KickoffSiteStorageGroup) bool {
			return plan.NetworkGroup != group || plan.Mode == "none"
		})
		site.StorageGroups = nil
		if len(storage) > 0 {
			site.StorageGroups = &storage
		}
		input.SiteConstraints = &site
	}
	if s.SkillEnabled && s.Skill != nil && (links[0].ComputeArchitectures != nil ||
		skill.HasHostAccessDemand(input.DeviceGroups) || len(deref(deref(input.SiteConstraints).StorageGroups)) > 0) {
		if err := s.previewArchitectureEvidence(r, project, group, input, models, links); err != nil {
			return err
		}
	}
	iam.JSON(w, http.StatusOK, links)
	return nil
}

func (s *Service) previewArchitectureEvidence(r *http.Request, project uuid.UUID, group string, input c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision, links []c.KickoffNetworkLinkPreview) error {
	choices := deref(links[0].ComputeArchitectures)
	var pack *uuid.UUID
	actor := iam.Current(r)
	if raw := r.URL.Query().Get("plan_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return iam.Invalid
		}
		err = s.IAM.Pool.QueryRow(r.Context(), `SELECT (j.versions->>'knowledge_pack_revision')::uuid FROM kickoff.interactive_plan p
 JOIN kickoff.import_job j ON j.import_id=p.plan_id WHERE p.plan_id=$1 AND j.project_id=$2 AND j.tenant_id=$3
 AND j.deployment_id IS NOT DISTINCT FROM $4::uuid`, id, project, actor.TenantID, actor.DeploymentID).Scan(&pack)
		if err == pgx.ErrNoRows {
			return iam.Missing
		}
		if err != nil {
			return err
		}
	} else if err := s.IAM.Pool.QueryRow(r.Context(), "SELECT (SELECT revision_id FROM platform.knowledge_active WHERE singleton)").Scan(&pack); err != nil {
		return err
	}
	var networks []c.KickoffEffectiveComputeNetwork
	seenReferences := map[[3]string]bool{}
	for _, choice := range choices {
		key := [3]string{choice.Reference.ReferenceId, choice.PatternId, string(choice.Technology)}
		if seenReferences[key] {
			continue
		}
		seenReferences[key] = true
		networks = append(networks, c.KickoffEffectiveComputeNetwork{NetworkGroup: group, ReferenceId: choice.Reference.ReferenceId,
			PatternId: choice.PatternId, Technology: c.KickoffEffectiveComputeNetworkTechnology(choice.Technology)})
	}
	modelContext := make(map[string]any, len(models))
	for id, m := range models {
		modelContext[id.String()] = m
	}
	profiles := make([]string, len(input.EquipmentProfiles))
	for i, profile := range input.EquipmentProfiles {
		profiles[i] = string(profile)
	}
	evidence, _, _, _ := s.Skill.DemandReferenceEvidence(r.Context(), skill.Input{
		PackRevision: pack, Context: skill.PlanningContext(input, modelContext, networks...), EquipmentProfiles: profiles,
	}, networks)
	for i := range choices {
		choice := &choices[i]
		for _, item := range evidence {
			if !skill.EvidenceMatchesReference(choice.Reference, item) {
				continue
			}
			addArchitectureEvidence(&choice.Evidence, item)
			if len(deref(choice.Evidence)) >= 2 {
				break
			}
		}
	}
	// The catalog preference remains first among equally documented options.
	// Retrieved evidence only promotes an otherwise equally feasible choice.
	slices.SortStableFunc(choices, func(a, b c.KickoffComputeArchitectureChoice) int {
		if deref(a.Feasible) != deref(b.Feasible) {
			if deref(a.Feasible) {
				return -1
			}
			return 1
		}
		if deref(a.Feasible) == deref(b.Feasible) {
			if a.Evidence != nil && b.Evidence == nil {
				return -1
			}
			if a.Evidence == nil && b.Evidence != nil {
				return 1
			}
		}
		return 0
	})
	if len(choices) > 0 {
		links[0].RecommendedArchitectureId = choices[0].ArchitectureId
	}
	for i := range links {
		link := &links[i]
		switch link.Link {
		case "management_access":
			for _, item := range evidence {
				if skill.AccessKnowledgeMatches(skill.HostAccessTopic, item) {
					addArchitectureEvidence(&link.ArchitectureEvidence, item)
				}
				if len(deref(link.ArchitectureEvidence)) >= 2 {
					break
				}
			}
		case "storage_access", "storage_appliance_access", "storage_converged":
			for _, item := range evidence {
				if skill.AccessKnowledgeMatches(skill.StorageAccessTopic, item) ||
					link.EffectiveStorageRequirement != nil && link.EffectiveStorageRequirement.Intent != nil &&
						skill.AccessKnowledgeMatches("dedicated_storage", item) {
					addArchitectureEvidence(&link.ArchitectureEvidence, item)
				}
				if len(deref(link.ArchitectureEvidence)) >= 3 {
					break
				}
			}
		}
	}
	return nil
}

func addArchitectureEvidence(out **[]c.KickoffArchitectureEvidence, item skill.Evidence) {
	id, err := uuid.Parse(fmt.Sprint(item.Locator["source_revision_id"]))
	if err != nil {
		return
	}
	runes := []rune(item.Text)
	entry := c.KickoffArchitectureEvidence{Excerpt: string(runes[:min(300, len(runes))]), SourceRevisionId: id}
	entry.Title, _ = item.Locator["title"].(string)
	entry.Section, _ = item.Locator["section"].(*string)
	if page, ok := item.Locator["page"].(*int); ok && page != nil {
		label := fmt.Sprint(*page)
		entry.Page = &label
	}
	if slices.ContainsFunc(deref(*out), func(previous c.KickoffArchitectureEvidence) bool {
		return previous.SourceRevisionId == entry.SourceRevisionId &&
			deref(previous.Page) == deref(entry.Page) && deref(previous.Section) == deref(entry.Section)
	}) {
		return
	}
	entries := append(deref(*out), entry)
	*out = &entries
}
