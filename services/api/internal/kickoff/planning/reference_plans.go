package planning

import (
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

// ReferencePlan is an entire project input. Only interchangeable compute networks
// vary. Fixed groups, storage, management, placement and project constraints travel with it.
type ReferencePlan struct {
	Key      string
	Input    c.KickoffInteractiveInput
	Proposal c.KickoffEngineeringProposal
	Spares   []c.KickoffPlanningIssue
}

func computeSwitchGroup(g c.KickoffInteractiveDeviceGroup) bool {
	if g.AssetType != "switch" {
		return false
	}
	switch switchGroupRole(g) {
	case "", "unassigned", "leaf", "spine", "super_spine":
		return true
	}
	return false
}

func switchTechnology(m cm.CmdbModelRevision) string {
	asic := strings.ToLower(value(value(m.Specification.Infrastructure).SwitchAsic))
	switch {
	case strings.Contains(asic, "spectrum"):
		return "roce"
	case strings.Contains(asic, "quantum"):
		return "infiniband"
	}
	ib, eth := false, false
	for _, p := range switchSlots(m, "compute") {
		ib = ib || p.PortKind == "infiniband"
		eth = eth || p.PortKind == "ethernet"
	}
	if ib && !eth {
		return "infiniband"
	}
	if eth && !ib {
		return "roce"
	}
	return ""
}

func supportsSUHost(rule *skill.WiringProfile, host c.KickoffInteractiveDeviceGroup, model cm.CmdbModelRevision, models map[uuid.UUID]cm.CmdbModelRevision) bool {
	if rule == nil {
		return false
	}
	if len(value(host.PortModes)) == 0 {
		modes := referenceServerModes(rule, host, model)
		host.PortModes = &modes
	}
	model, _ = planningModel(host, model)
	check := func(m cm.CmdbModelRevision) bool {
		rails := map[railAssignment]bool{}
		for _, port := range Slots(m, "compute") {
			if port.PortKind == "ethernet" && rule.PatternID == "ib-rail-leaf-spine" || port.PortKind == "infiniband" && rule.PatternID != "ib-rail-leaf-spine" {
				continue
			}
			if rail, ok := referenceRail(rule, port, rule.PatternID == "ethernet-dual-plane"); ok {
				rails[rail] = true
			}
		}
		need := len(rule.RailPortPaths)
		if !rule.NativeRailPorts {
			need *= 2
		}
		return need > 0 && len(rails) == need
	}
	if host.AssetType != "rack_scale_system" {
		return check(model)
	}
	trays := 0
	for _, member := range value(model.AssemblyTemplates) {
		if member.AssetType == "compute_tray" && member.Quantity > 0 {
			if !check(assemblyMemberModel(model, member, models)) {
				return false
			}
			trays += member.Quantity
		}
	}
	return trays > 0
}

func supportsSUSwitch(rule *skill.WiringProfile, g c.KickoffInteractiveDeviceGroup, model cm.CmdbModelRevision) bool {
	tech := switchTechnology(model)
	if rule == nil || tech == "" || !patternSupportsTechnology(rule.PatternID, tech) {
		return false
	}
	if len(value(g.PortModes)) == 0 {
		modes := compatibleSwitchModes(model, map[int]bool{rule.LaneRateBps: true})
		g.PortModes = &modes
	}
	m, _ := planningModel(g, model)
	return len(referenceSwitchPorts(rule, m, switchSlots(m, "compute"))) > 0
}

func exactSUReferences(in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision, group string, hosts []c.KickoffInteractiveDeviceGroup, catalog c.KickoffEngineeringCatalog) []c.KickoffEngineeringReference {
	req := networkRequirements(in.SiteConstraints)[networkRequirementKey{group, "compute"}]
	pattern, tech := string(value(in.ComputePattern)), string(in.NetworkTechnology)
	if req.ComputePattern != nil || req.ComputeTechnology != nil {
		pattern, tech = string(value(req.ComputePattern)), string(value(req.ComputeTechnology))
	}
	var candidates []c.KickoffEngineeringReference
	for _, ref := range catalog.References {
		mode := value(ref.RecommendedComputePattern)
		if mode == "" || value(req.IndependentFailureDomains) && mode != "ethernet-dual-plane" {
			continue
		}
		if req.ComputeReference != nil && *req.ComputeReference != ref.ReferenceId || pattern != "" && pattern != mode || !patternSupportsTechnology(mode, tech) {
			continue
		}
		fits := true
		product := models[value(hosts[0].ModelRevisionId)].ModelId
		rule := skill.ReferenceWiringForModel(c.KickoffEngineeringProposal{ReferenceId: ref.ReferenceId, PatternIds: []string{mode}}, string(value(hosts[0].Platform)), product)
		for _, g := range hosts {
			model := models[value(g.ModelRevisionId)]
			if g.AssetType != ref.FormFactor || !slices.Contains(ref.Platforms, string(value(g.Platform))) || !slices.Contains(value(ref.PreferredModelIds), model.ModelId) || !supportsSUHost(rule, g, model, models) {
				fits = false
				break
			}
		}
		if !fits {
			continue
		}
		// A fixed-role switch is an engineering decision. Interchangeable stock
		// can support another official fabric only if it really has the required hardware.
		compatible := false
		for _, sw := range in.DeviceGroups {
			if value(sw.NetworkGroup) != group || !computeSwitchGroup(sw) || sw.Quantity < 1 {
				continue
			}
			match := supportsSUSwitch(rule, sw, models[value(sw.ModelRevisionId)])
			if !match && switchGroupRole(sw) != "" && switchGroupRole(sw) != "unassigned" {
				fits = false
				break
			}
			compatible = compatible || match
		}
		if fits && compatible {
			candidates = append(candidates, ref)
		}
	}
	return candidates
}

func ReferencePlans(in c.KickoffInteractiveInput, proposal c.KickoffEngineeringProposal, models map[uuid.UUID]cm.CmdbModelRevision) []ReferencePlan {
	in = WithoutDraftAccessGrouping(in)
	base := ReferencePlan{Key: engineeringSolutionKey, Input: in, Proposal: proposal}
	groups := map[string][]c.KickoffInteractiveDeviceGroup{}
	for _, g := range in.DeviceGroups {
		if (g.AssetType == "server" || g.AssetType == "rack_scale_system") && usesGPUFabric(g.AssetType, hostPlanningRole(g)) {
			k := value(g.NetworkGroup)
			groups[k] = append(groups[k], g)
		}
	}
	catalog := skill.EngineeringCatalog()
	pools := map[string][]c.KickoffEngineeringReference{}
	for group, hosts := range groups {
		// A single official product binding needs no alternative-selection pass.
		var count int
		model := models[value(hosts[0].ModelRevisionId)].ModelId
		for _, r := range catalog.References {
			if slices.Contains(value(r.PreferredModelIds), model) {
				count++
			}
		}
		if count > 1 {
			if refs := exactSUReferences(in, models, group, hosts, catalog); len(refs) > 0 {
				pools[group] = refs
			}
		}
	}
	if len(pools) == 0 {
		return []ReferencePlan{base}
	}
	var plans []ReferencePlan
	seen := map[string]bool{}
	// Each technology is a complete reference plan. Independently fixed groups
	// keep their own reference even in a mixed Ethernet/IB project.
	for _, tech := range []string{"roce", "infiniband"} {
		candidate := base
		site := value(in.SiteConstraints)
		reqs := slices.Clone(value(site.NetworkRequirements))
		choices := map[string]*skill.WiringProfile{}
		var key []string
		for _, group := range slices.Sorted(maps.Keys(pools)) {
			refs := pools[group]
			i := slices.IndexFunc(refs, func(r c.KickoffEngineeringReference) bool {
				return patternSupportsTechnology(value(r.RecommendedComputePattern), tech)
			})
			if i < 0 {
				i = 0
			}
			r := refs[i]
			mode := value(r.RecommendedComputePattern)
			fabric := "roce"
			if mode == "ib-rail-leaf-spine" {
				fabric = "infiniband"
			}
			host := groups[group][0]
			choices[group] = skill.ReferenceWiringForModel(c.KickoffEngineeringProposal{ReferenceId: r.ReferenceId, PatternIds: []string{mode}}, string(value(host.Platform)), models[value(host.ModelRevisionId)].ModelId)
			key = append(key, r.ReferenceId)
			n := slices.IndexFunc(reqs, func(q c.KickoffSiteNetworkRequirement) bool { return q.Plane == "compute" && q.NetworkGroup == group })
			if n < 0 {
				n = len(reqs)
				reqs = append(reqs, c.KickoffSiteNetworkRequirement{NetworkGroup: group, Plane: "compute"})
			}
			reqs[n].ComputeReference = &r.ReferenceId
			reqs[n].ComputePattern = ptr(c.KickoffSiteNetworkRequirementComputePattern(mode))
			if reqs[n].ComputeTechnology == nil || string(*reqs[n].ComputeTechnology) == "recommend" {
				reqs[n].ComputeTechnology = ptr(c.KickoffSiteNetworkRequirementComputeTechnology(fabric))
			}
		}
		signature := strings.Join(key, "+")
		if seen[signature] {
			continue
		}
		seen[signature] = true
		candidate.Key = "su-" + signature
		site.NetworkRequirements = &reqs
		candidate.Input.SiteConstraints = &site
		active := make([]c.KickoffInteractiveDeviceGroup, 0, len(in.DeviceGroups))
		for _, g := range in.DeviceGroups {
			rule := choices[value(g.NetworkGroup)]
			if rule != nil && computeSwitchGroup(g) && (switchGroupRole(g) == "" || switchGroupRole(g) == "unassigned") && !supportsSUSwitch(rule, g, models[value(g.ModelRevisionId)]) {
				i := issue("network", "COMPUTE_SWITCH_SPARES", g.GroupKey, "该型号属于另一计算网络，本方案按备件登记 / Switch stock for the other fabric is spare in this plan", g.Quantity)
				i.Severity = "info"
				i.Detail = &c.KickoffPlanningIssueDetail{ModelRevisionId: g.ModelRevisionId, NetworkGroup: g.NetworkGroup, Required: ptr(0), Available: ptr(g.Quantity)}
				candidate.Spares = append(candidate.Spares, i)
			} else {
				active = append(active, g)
			}
		}
		candidate.Input.DeviceGroups = active
		candidate.Proposal = ApplyNetworkIntent(candidate.Input, proposal)
		plans = append(plans, candidate)
	}
	return plans
}

// ReferenceSearchIDs includes eligible alternatives in retrieval while keeping the
// primary proposal and the user's chosen network scope independently identifiable.
func ReferenceSearchIDs(in c.KickoffInteractiveInput, proposal c.KickoffEngineeringProposal, models map[uuid.UUID]cm.CmdbModelRevision) []string {
	var ids []string
	for _, d := range ReferencePlans(in, proposal, models) {
		_, nets := ApplyReferenceRequirements(d.Input, d.Proposal, models)
		for _, n := range nets {
			if n.ReferenceId != "" && !slices.Contains(ids, n.ReferenceId) {
				ids = append(ids, n.ReferenceId)
			}
		}
	}
	return ids
}
