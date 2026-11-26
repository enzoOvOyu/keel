package planning

import (
	"slices"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

type computeRecipe struct {
	reference, pattern string
	conflict           bool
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
func matchComputeRecipes(p c.KickoffEngineeringProposal, groups []c.KickoffInteractiveDeviceGroup, models map[uuid.UUID]cm.CmdbModelRevision) map[string]computeRecipe {
	selected := append([]string{p.ReferenceId}, value(p.ReferenceIds)...)
	references := skill.EngineeringCatalog().References
	out := map[string]computeRecipe{}
	for _, g := range groups {
		if !usesGPUFabric(g.AssetType, hostPlanningRole(g)) || g.AssetType == "compute_tray" {
			continue
		}
		key := value(g.NetworkGroup)
		model := models[value(g.ModelRevisionId)].ModelId
		var exact, generic *c.KickoffEngineeringReference
		for i := range references {
			ref := &references[i]
			if !slices.Contains(selected, ref.ReferenceId) || ref.FormFactor != g.AssetType || !slices.Contains(ref.Platforms, string(value(g.Platform))) {
				continue
			}
			if slices.Contains(value(ref.PreferredModelIds), model) {
				exact = ref
			} else if len(value(ref.PreferredModelIds)) == 0 {
				generic = ref
			}
		}
		ref := exact
		if ref == nil {
			ref = generic
		}
		recipe := computeRecipe{}
		if ref != nil {
			recipe.reference = ref.ReferenceId
		}
		for _, pattern := range p.PatternIds {
			if !isComputePattern(pattern) || (ref != nil && !slices.Contains(ref.PatternIds, pattern)) {
				continue
			}
			if recipe.pattern != "" && recipe.pattern != pattern {
				recipe.conflict = true
			}
			recipe.pattern = pattern
		}
		if recipe.pattern == "" && slices.ContainsFunc(p.PatternIds, isComputePattern) {
			recipe.conflict = true
		}
		if prior, ok := out[key]; ok && (prior.reference != recipe.reference || prior.pattern != recipe.pattern || prior.conflict) {
			recipe.conflict = true
		}
		out[key] = recipe
	}
	return out
}

func deviceComputeRecipes(p c.KickoffEngineeringProposal, ds []device) map[string]computeRecipe {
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
	return matchComputeRecipes(p, groups, models)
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
