package planning

import (
	"slices"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

type computeRecipe struct {
	reference, pattern      string
	conflict, missingWiring bool
}

func isComputePattern(id string) bool {
	switch id {
	case "roce-rail-leaf-spine", "ib-rail-leaf-spine", "ethernet-dual-plane":
		return true
	}
	return false
}

// Bind AI's finite reference and pattern IDs to exact model revisions in each
// project network group. Independent groups can use different fabrics.
func matchComputeRecipes(p c.KickoffEngineeringProposal, groups []c.KickoffInteractiveDeviceGroup, models map[uuid.UUID]cm.CmdbModelRevision, site ...*c.KickoffSitePlanningConstraints) map[string]computeRecipe {
	selected := append([]string{p.ReferenceId}, value(p.ReferenceIds)...)
	references := skill.EngineeringCatalog().References
	out := map[string]computeRecipe{}
	var requirements map[networkRequirementKey]c.KickoffSiteNetworkRequirement
	if len(site) != 0 {
		requirements = networkRequirements(site[0])
	}
	for _, g := range groups {
		if !usesGPUFabric(g.AssetType, hostPlanningRole(g)) || g.AssetType == "compute_tray" {
			continue
		}
		key := value(g.NetworkGroup)
		model := models[value(g.ModelRevisionId)].ModelId
		req := requirements[networkRequirementKey{key, "compute"}]
		var exact, generic *c.KickoffEngineeringReference
		preferred := skill.PreferredReference(string(value(g.Platform)), model)
		compatible := func(ref c.KickoffEngineeringReference, pattern string) bool {
			return isComputePattern(pattern) && slices.Contains(ref.PatternIds, pattern) &&
				(req.ComputePattern == nil || string(*req.ComputePattern) == pattern) &&
				(req.ComputeTechnology == nil || patternSupportsTechnology(pattern, string(*req.ComputeTechnology)))
		}
		for i := range references {
			ref := &references[i]
			if value(req.ComputeReference) != "" && value(req.ComputeReference) != ref.ReferenceId {
				continue
			}
			if !slices.Contains(selected, ref.ReferenceId) || ref.FormFactor != g.AssetType || !slices.Contains(ref.Platforms, string(value(g.Platform))) {
				continue
			}
			if !slices.ContainsFunc(p.PatternIds, func(id string) bool { return compatible(*ref, id) }) {
				continue
			}
			if slices.Contains(value(ref.PreferredModelIds), model) {
				if exact == nil || ref.ReferenceId == preferred {
					exact = ref
				}
			} else if len(value(ref.PreferredModelIds)) == 0 {
				generic = ref
			}
		}
		ref := exact
		if ref == nil && (!slices.Contains(selected, preferred) || preferred == "" || generic != nil && generic.ReferenceId == "hgx-h100-h200-b200") {
			ref = generic
		}
		if ref == nil && skill.HardwareReferenceNeedsWiring(model, g.AssetType) {
			out[key] = computeRecipe{conflict: true, missingWiring: true}
			continue
		}
		recipe := computeRecipe{}
		if ref != nil {
			recipe.reference = ref.ReferenceId
		}
		for _, pattern := range p.PatternIds {
			if !isComputePattern(pattern) || (ref != nil && !slices.Contains(ref.PatternIds, pattern)) ||
				req.ComputePattern != nil && string(*req.ComputePattern) != pattern ||
				req.ComputeTechnology != nil && !patternSupportsTechnology(pattern, string(*req.ComputeTechnology)) {
				continue
			}
			if recipe.pattern != "" && recipe.pattern != pattern {
				// When other groups contribute another mode, keep this reference's
				// recommendation unless this group pinned a different mode.
				recommended := ""
				if ref != nil {
					recommended = value(ref.RecommendedComputePattern)
				}
				switch recommended {
				case recipe.pattern:
					continue
				case pattern:
					recipe.conflict = false
				default:
					recipe.conflict = true
				}
			}
			recipe.pattern = pattern
		}
		if (req.ComputeReference != nil || slices.Contains(selected, preferred) && preferred != "") && ref == nil || recipe.pattern == "" &&
			(req.ComputePattern != nil || req.ComputeTechnology != nil || slices.ContainsFunc(p.PatternIds, isComputePattern)) {
			recipe.conflict = true
		}
		if prior, ok := out[key]; ok && (prior.reference != recipe.reference || prior.pattern != recipe.pattern || prior.conflict) {
			recipe.conflict = true
			recipe.missingWiring = recipe.missingWiring || prior.missingWiring
		}
		out[key] = recipe
	}
	return out
}

func deviceComputeRecipes(p c.KickoffEngineeringProposal, ds []device, site ...*c.KickoffSitePlanningConstraints) map[string]computeRecipe {
	var groups []c.KickoffInteractiveDeviceGroup
	models := map[uuid.UUID]cm.CmdbModelRevision{}
	seen := map[[2]string]bool{}
	for _, d := range ds {
		if d.kind != "server" && d.kind != "rack_scale_system" {
			continue
		}
		label := d.group
		if label == "" {
			label = d.key
		}
		key := [2]string{value(d.groupInput.NetworkGroup), label}
		if seen[key] {
			continue
		}
		seen[key] = true
		g := d.groupInput
		g.AssetType = d.kind
		g.Role = &d.role
		if d.model.ModelRevisionId != uuid.Nil {
			models[d.model.ModelRevisionId] = d.model
			g.ModelRevisionId = &d.model.ModelRevisionId
		}
		groups = append(groups, g)
	}
	return matchComputeRecipes(p, groups, models, site...)
}

func scopeComputeProposal(p c.KickoffEngineeringProposal, recipe computeRecipe) c.KickoffEngineeringProposal {
	p.PatternIds = slices.DeleteFunc(slices.Clone(p.PatternIds), isComputePattern)
	if recipe.pattern != "" && !recipe.conflict {
		p.PatternIds = append(p.PatternIds, recipe.pattern)
	}
	if recipe.conflict || recipe.reference != "" {
		p.ReferenceId, p.ReferenceIds = recipe.reference, nil
		if recipe.conflict {
			p.ReferenceId = ""
		}
	}
	return p
}

// ComputeOverrides affect only the named group. Earlier inputs retain their project preference.
func HasComputeOverrides(site *c.KickoffSitePlanningConstraints) bool {
	if site == nil {
		return false
	}
	return slices.ContainsFunc(value(site.NetworkRequirements), func(r c.KickoffSiteNetworkRequirement) bool {
		return r.Plane == c.KickoffRequirementCompute &&
			(r.ComputeTechnology != nil || r.ComputePattern != nil || r.ComputeReference != nil)
	})
}

func patternSupportsTechnology(pattern, technology string) bool {
	return technology == "" || technology == "recommend" ||
		(pattern == "ib-rail-leaf-spine") == (technology == "infiniband")
}

// RecommendComputeProposal resolves catalog defaults from the exact selected
// products. Multiple applicable references remain a choice for the project.
func RecommendComputeProposal(in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision) c.KickoffEngineeringProposal {
	catalog := skill.EngineeringCatalog()
	requirements := networkRequirements(in.SiteConstraints)
	var references []string
	for _, group := range in.DeviceGroups {
		model := models[value(group.ModelRevisionId)].ModelId
		if !usesGPUFabric(group.AssetType, hostPlanningRole(group)) || model == uuid.Nil {
			continue
		}
		req := requirements[networkRequirementKey{value(group.NetworkGroup), "compute"}]
		if id := value(req.ComputeReference); id != "" {
			if !slices.Contains(references, id) {
				references = append(references, id)
			}
			continue
		}
		tech, pattern := string(in.NetworkTechnology), string(value(in.ComputePattern))
		if req.ComputeTechnology != nil || req.ComputePattern != nil {
			tech, pattern = string(value(req.ComputeTechnology)), string(value(req.ComputePattern))
		}
		preferred := skill.PreferredReference(string(value(group.Platform)), model)
		var exact, generic []string
		for _, ref := range catalog.References {
			if ref.FormFactor != group.AssetType || !slices.Contains(ref.Platforms, string(value(group.Platform))) ||
				!slices.ContainsFunc(ref.PatternIds, func(id string) bool {
					return isComputePattern(id) && (pattern == "" || pattern == id) && patternSupportsTechnology(id, tech)
				}) {
				continue
			}
			if slices.Contains(value(ref.PreferredModelIds), model) {
				exact = append(exact, ref.ReferenceId)
			} else if len(value(ref.PreferredModelIds)) == 0 {
				generic = append(generic, ref.ReferenceId)
			}
		}
		candidate := ""
		switch {
		case slices.Contains(exact, preferred):
			candidate = preferred
		case len(exact) == 1:
			candidate = exact[0]
		case len(exact) == 0 && len(generic) == 1 && (preferred == "" || generic[0] == "hgx-h100-h200-b200"):
			candidate = generic[0]
		}
		if candidate != "" && !slices.Contains(references, candidate) {
			references = append(references, candidate)
		}
	}
	var proposal c.KickoffEngineeringProposal
	if len(references) > 0 {
		proposal.ReferenceId = references[0]
		if len(references) > 1 {
			extra := references[1:]
			proposal.ReferenceIds = &extra
		}
	}
	return ApplyNetworkIntent(in, proposal)
}

// ResolveReviewedCompute binds deterministic references only when every
// compute group has an applicable reference. Otherwise AI or the engineer
// still needs to select an architecture for the unresolved groups.
func ResolveReviewedCompute(in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision) (c.KickoffEngineeringProposal, []c.KickoffEffectiveComputeNetwork, bool) {
	design := ReferencePlans(in, RecommendComputeProposal(in, models), models)[0]
	proposal := design.Proposal
	_, networks := ApplyReferenceRequirements(design.Input, proposal, models)
	resolved := map[string]bool{}
	for _, n := range networks {
		resolved[n.NetworkGroup] = n.ReferenceId != ""
	}
	for _, group := range in.DeviceGroups {
		if usesGPUFabric(group.AssetType, hostPlanningRole(group)) &&
			(models[value(group.ModelRevisionId)].ModelId == uuid.Nil || !resolved[value(group.NetworkGroup)]) {
			return proposal, networks, false
		}
	}
	return proposal, networks, len(networks) > 0
}
