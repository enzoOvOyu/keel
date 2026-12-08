package planning

import (
	"crypto/sha256"
	"fmt"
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
	Rubin    map[string]c.KickoffComputeReferenceSizing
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

func exactSUReferences(in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision, group string, hosts []c.KickoffInteractiveDeviceGroup, catalog c.KickoffEngineeringCatalog, allowMissingSwitches ...bool) []c.KickoffEngineeringReference {
	req := networkRequirements(in.SiteConstraints)[networkRequirementKey{group, "compute"}]
	pattern, tech := string(value(in.ComputePattern)), string(in.NetworkTechnology)
	if req.ComputePattern != nil {
		pattern = string(*req.ComputePattern)
	}
	if req.ComputeTechnology != nil {
		tech = string(*req.ComputeTechnology)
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
		if fits && (compatible || len(allowMissingSwitches) > 0 && allowMissingSwitches[0]) {
			candidates = append(candidates, ref)
		}
	}
	return candidates
}

type groupWiringChoice struct {
	group, reference, pattern string
	wiring                    c.KickoffSiteNetworkRequirementAccessWiring
	rule                      *skill.WiringProfile
	otherWiring               *c.KickoffPlanningIssue
}

const (
	pairedRails c.KickoffSiteNetworkRequirementAccessWiring = "paired_rails"
	basepodNDR  c.KickoffSiteNetworkRequirementAccessWiring = "basepod_ndr"
)

// Generated variants use the same project inventory. A BasePOD compute block
// has two QM9700s with 4 host channels and 4 ISL channels per server per switch.
// External UFM still needs its actual data ports.
func basepodCapacity(in c.KickoffInteractiveInput, group string, nodes int, rule *skill.WiringProfile, models map[uuid.UUID]cm.CmdbModelRevision) (required, available int) {
	managers := 0
	var switches []int
	for _, g := range in.DeviceGroups {
		if value(g.NetworkGroup) != group {
			continue
		}
		m := models[value(g.ModelRevisionId)]
		if hostPlanningRole(g) == fabricManagerRole {
			model, _ := planningModel(g, m)
			managers += g.Quantity * len(infiniBandManagementPorts(model))
		}
		role := switchGroupRole(g)
		if !computeSwitchGroup(g) || role != "" && role != "unassigned" && role != "leaf" || !basepodSwitch(m) {
			continue
		}
		if len(value(g.PortModes)) == 0 {
			modes := compatibleSwitchModes(m, map[int]bool{rule.LaneRateBps: true})
			g.PortModes = &modes
		}
		model, _ := planningModel(g, m)
		channels := len(referenceSwitchPorts(rule, model, switchSlots(model, "compute")))
		for i := 0; i < g.Quantity && len(switches) < 2; i++ {
			switches = append(switches, channels)
		}
	}
	required = 8*nodes + (managers+1)/2
	if len(switches) == 2 {
		available = min(switches[0], switches[1])
	}
	return required, available
}

func basepodSwitch(m cm.CmdbModelRevision) bool {
	return str(Ext(m), "manufacturer_part_number") == "920-9B210-00FN-0M0" || str(Ext(m), "legacy_opn") == "MQM9700-NS2F"
}

func referenceWiringOptions(in c.KickoffInteractiveInput, group string, nodes int, ref c.KickoffEngineeringReference, host c.KickoffInteractiveDeviceGroup, models map[uuid.UUID]cm.CmdbModelRevision) []groupWiringChoice {
	pattern := value(ref.RecommendedComputePattern)
	rule := skill.ReferenceWiringForModel(c.KickoffEngineeringProposal{ReferenceId: ref.ReferenceId, PatternIds: []string{pattern}}, string(value(host.Platform)), models[value(host.ModelRevisionId)].ModelId)
	base := groupWiringChoice{group: group, reference: ref.ReferenceId, pattern: pattern, rule: rule}
	options := []groupWiringChoice{base}
	if rule == nil {
		return options
	}
	if ref.ReferenceId == "dgx-b300-spectrum" && nodes >= 32 {
		option := base
		option.wiring = pairedRails
		options = append(options, option)
	}
	if rule.SUSize == 32 && !rule.NativeRailPorts && pattern == "ib-rail-leaf-spine" && nodes >= 2 && nodes <= 8 {
		need, have := basepodCapacity(in, group, nodes, rule, models)
		if have >= need {
			option := base
			option.wiring = basepodNDR
			options = append(options, option)
		} else {
			message := fmt.Sprintf("双 QM9700 接法每台需 %d 个 400G 通道（含节点、交换机互联和已选 UFM），本期可用 %d 个 / Dual QM9700 wiring requires %d channels at 400G on each switch for nodes, inter-switch links and selected UFM. Available per switch: %d", need, have, need, have)
			note := issue("network", "BASEPOD_WIRING_CAPACITY", group, message, need-have)
			note.Severity = "info"
			note.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: ptr(group), Plane: ptr("compute"), Required: ptr(need), Available: ptr(have)}
			options[0].otherWiring = &note
		}
	}
	return options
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
	reqs := networkRequirements(in.SiteConstraints)
	scheduled := scheduledComputeGroups(in)
	recipes := matchComputeRecipes(proposal, in.DeviceGroups, models, in.SiteConstraints)
	pools := [][]groupWiringChoice{}
	for _, group := range slices.Sorted(maps.Keys(groups)) {
		if scheduled[group] {
			continue
		}
		hosts := groups[group]
		refs := exactSUReferences(in, models, group, hosts, catalog)
		if len(refs) == 0 {
			continue
		} // Keep the existing unbound/partial plan and its diagnostics.
		preferred := recipes[group].reference
		slices.SortStableFunc(refs, func(a, b c.KickoffEngineeringReference) int {
			if a.ReferenceId == preferred && b.ReferenceId != preferred {
				return -1
			}
			if b.ReferenceId == preferred && a.ReferenceId != preferred {
				return 1
			}
			return strings.Compare(a.ReferenceId, b.ReferenceId)
		})
		var options []groupWiringChoice
		nodes := 0
		for _, host := range hosts {
			nodes += host.Quantity
		}
		req := reqs[networkRequirementKey{group, "compute"}]
		for _, ref := range refs {
			choices := referenceWiringOptions(in, group, nodes, ref, hosts[0], models)
			switch {
			case req.ComputeArchitectureId != nil:
				for _, choice := range choices {
					if choice.wiring == value(req.AccessWiring) {
						options = append(options, choice)
					}
				}
			case req.ComputeReference != nil:
				options = append(options, choices[0])
			default:
				options = append(options, choices...)
			}
		}
		if len(options) == 0 {
			continue
		}
		pools = append(pools, options)
	}
	if len(pools) == 0 {
		return []ReferencePlan{base}
	}
	// Concentrated review compares complete project designs: one common baseline
	// and each network group's alternative with the other groups held constant.
	build := func(groupIndex, optionIndex int) ReferencePlan {
		d := base
		for i, options := range pools {
			choice := options[0]
			if i == groupIndex {
				choice = options[optionIndex]
			}
			d = withGroupWiring(d, choice, models)
		}
		return d
	}
	plans := []ReferencePlan{build(-1, 0)}
	confirmed := slices.ContainsFunc(value(value(in.SiteConstraints).NetworkRequirements), func(req c.KickoffSiteNetworkRequirement) bool {
		return req.ComputeArchitectureId != nil
	})
	if !confirmed {
		for i, options := range pools {
			for j := 1; j < len(options); j++ {
				plans = append(plans, build(i, j))
			}
		}
	}
	if len(plans) == 1 {
		plans[0].Key = engineeringSolutionKey
	}
	return plans
}

func withGroupWiring(design ReferencePlan, choice groupWiringChoice, models map[uuid.UUID]cm.CmdbModelRevision) ReferencePlan {
	site := value(design.Input.SiteConstraints)
	reqs := slices.Clone(value(site.NetworkRequirements))
	i := slices.IndexFunc(reqs, func(r c.KickoffSiteNetworkRequirement) bool {
		return r.Plane == "compute" && r.NetworkGroup == choice.group
	})
	if i < 0 {
		i = len(reqs)
		reqs = append(reqs, c.KickoffSiteNetworkRequirement{NetworkGroup: choice.group, Plane: "compute"})
	}
	req := &reqs[i]
	req.ComputeReference = &choice.reference
	req.ComputePattern = ptr(c.KickoffSiteNetworkRequirementComputePattern(choice.pattern))
	if req.ComputeTechnology == nil {
		tech := c.KickoffGroupRoCE
		if choice.pattern == "ib-rail-leaf-spine" {
			tech = c.KickoffGroupInfiniBand
		}
		req.ComputeTechnology = &tech
	}
	req.AccessWiring = nil
	if choice.wiring != "" {
		req.AccessWiring = ptr(choice.wiring)
	}
	site.NetworkRequirements = &reqs
	design.Input.SiteConstraints = &site
	design.Proposal = ApplyNetworkIntent(design.Input, design.Proposal)
	key := choice.reference
	if choice.wiring != "" {
		key += "-" + string(choice.wiring)
	}
	if design.Key == engineeringSolutionKey {
		design.Key = "su-" + key
	} else {
		// 多网络组以有序组和各自的选择构成键，彼此不替换。
		sum := sha256.Sum256([]byte(design.Key + "|" + choice.group + "|" + key))
		design.Key = fmt.Sprintf("su-mixed-%x", sum[:12])
	}
	active := make([]c.KickoffInteractiveDeviceGroup, 0, len(design.Input.DeviceGroups))
	design.Spares = slices.Clone(design.Spares)
	if choice.otherWiring != nil {
		design.Spares = append(design.Spares, *choice.otherWiring)
	}
	left := 2
	if choice.wiring == pairedRails {
		nodes := 0
		for _, g := range design.Input.DeviceGroups {
			if value(g.NetworkGroup) == choice.group && usesGPUFabric(g.AssetType, hostPlanningRole(g)) {
				nodes += g.Quantity
			}
		}
		size := 32
		layout := rackAccessLayout(choice.rule, choice.pattern == "ethernet-dual-plane", size)
		left = layout.leafCount(nodes)
	}
	for _, g := range design.Input.DeviceGroups {
		if value(g.NetworkGroup) != choice.group || !computeSwitchGroup(g) {
			active = append(active, g)
			continue
		}
		role := switchGroupRole(g)
		model := models[value(g.ModelRevisionId)]
		needed := g.Quantity
		if choice.wiring == basepodNDR {
			needed = 0
			if (role == "" || role == "unassigned" || role == "leaf") && basepodSwitch(model) {
				needed = min(left, g.Quantity)
				left -= needed
				g.Role = ptr("leaf")
			}
		} else if choice.wiring == pairedRails && role == "leaf" {
			// Each access block consumes exactly its mapped Leaf fleet. Preserve surplus as stock.
			needed = min(g.Quantity, left)
			left -= needed
		} else if (role == "" || role == "unassigned") && !supportsSUSwitch(choice.rule, g, model) {
			needed = 0
		}
		if extra := g.Quantity - needed; extra > 0 {
			f := issue("network", "COMPUTE_SWITCH_SPARES", g.GroupKey, "本接线方案未占用的计算交换机 / Compute switches unused by this wiring design", extra)
			f.Severity = "info"
			f.Detail = &c.KickoffPlanningIssueDetail{ModelRevisionId: g.ModelRevisionId, NetworkGroup: g.NetworkGroup, Required: ptr(needed), Available: ptr(g.Quantity)}
			design.Spares = append(design.Spares, f)
		}
		if needed > 0 {
			g.Quantity = needed
			active = append(active, g)
		}
	}
	design.Input.DeviceGroups = active
	return design
}

// ReferenceSearchScope includes eligible alternatives in retrieval while keeping the
// primary proposal and the user's chosen network scope independently identifiable.
func ReferenceSearchScope(in c.KickoffInteractiveInput, proposal c.KickoffEngineeringProposal, models map[uuid.UUID]cm.CmdbModelRevision) (ids, basepod []string) {
	for _, d := range ReferencePlans(in, proposal, models) {
		_, nets := ApplyReferenceRequirements(d.Input, d.Proposal, models)
		for _, n := range nets {
			req := networkRequirements(d.Input.SiteConstraints)[networkRequirementKey{n.NetworkGroup, "compute"}]
			if value(req.AccessWiring) == basepodNDR && !slices.Contains(basepod, n.ReferenceId) {
				basepod = append(basepod, n.ReferenceId)
			}
			if n.ReferenceId != "" && !slices.Contains(ids, n.ReferenceId) {
				ids = append(ids, n.ReferenceId)
			}
		}
	}
	return ids, basepod
}
