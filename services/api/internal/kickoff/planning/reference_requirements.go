package planning

import (
	"maps"
	"slices"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

// Retain the effective network selection for each resolved group. Only matched
// references provide reference-specific targets.
func ApplyReferenceRequirements(in c.KickoffInteractiveInput, proposal c.KickoffEngineeringProposal, models map[uuid.UUID]cm.CmdbModelRevision) (c.KickoffInteractiveInput, []c.KickoffEffectiveComputeNetwork) {
	in = ResolveAccessArchitecture(in, models)
	proposal = ApplyNetworkIntent(in, proposal)
	requirements := networkRequirements(in.SiteConstraints)
	site := value(in.SiteConstraints)
	// Resolve project defaults only for groups that did not override them.
	// Keep the original requirements for distinguishing project values from defaults.
	matching := slices.Clone(value(site.NetworkRequirements))
	indices := make(map[string]int, len(matching))
	for i, req := range matching {
		if req.Plane == c.KickoffRequirementCompute {
			indices[req.NetworkGroup] = i
		}
	}
	for _, g := range in.DeviceGroups {
		if !usesGPUFabric(g.AssetType, hostPlanningRole(g)) {
			continue
		}
		group := value(g.NetworkGroup)
		i, exists := indices[group]
		if !exists {
			i = len(matching)
			indices[group] = i
			matching = append(matching, c.KickoffSiteNetworkRequirement{NetworkGroup: group, Plane: c.KickoffRequirementCompute})
		}
		req := &matching[i]
		if req.ComputeTechnology == nil && req.ComputeReference == nil && req.ComputePattern == nil {
			if in.NetworkTechnology != "" && in.NetworkTechnology != "recommend" {
				req.ComputeTechnology = ptr(c.KickoffSiteNetworkRequirementComputeTechnology(in.NetworkTechnology))
			}
			if in.ComputePattern != nil {
				req.ComputePattern = ptr(c.KickoffSiteNetworkRequirementComputePattern(*in.ComputePattern))
			}
		}
	}
	matchSite := c.KickoffSitePlanningConstraints{NetworkRequirements: &matching}
	recipes := matchComputeRecipes(proposal, in.DeviceGroups, models, &matchSite)
	storage := slices.Clone(value(site.StorageGroups))
	defaultedStoragePeers := map[string]bool{}
	for i := range storage {
		entry := &storage[i]
		if old := entry.Intent; old != nil {
			intent := *old
			intent.RoceVersion = nil
			if intent.Transport == "roce" {
				intent.RoceVersion = ptr(2)
			}
			entry.Intent = &intent
		}
		if entry.Mode != "none" && entry.MinimumMemberCount == nil {
			if peers := defaultStoragePeers(in.DeviceGroups, models, *entry); peers > 0 {
				entry.MinimumMemberCount = &peers
				defaultedStoragePeers[entry.NetworkGroup] = true
			}
		}
	}
	if len(storage) > 0 {
		site.StorageGroups = &storage
		in.SiteConstraints = &site
	}
	scheduled := scheduledComputeGroups(in)
	if len(recipes) == 0 && len(scheduled) == 0 {
		return in, nil
	}
	profiles := map[string]*skill.WiringProfile{}
	nodes := map[string]int{}
	oob := map[string]bool{}
	for _, g := range in.DeviceGroups {
		group := value(g.NetworkGroup)
		if g.AssetType == "switch" && switchGroupRole(g) == "oob_switch" {
			oob[group] = true
		}
		if !usesGPUFabric(g.AssetType, hostPlanningRole(g)) || g.ModelRevisionId == nil {
			continue
		}
		r := recipes[group]
		profiles[group] = skill.ReferenceWiringForModel(scopeComputeProposal(proposal, r), string(value(g.Platform)), models[*g.ModelRevisionId].ModelId)
		nodes[group] += g.Quantity
	}
	var out []c.KickoffEffectiveComputeNetwork
	for _, group := range slices.Sorted(maps.Keys(scheduled)) {
		key := networkRequirementKey{group, "compute"}
		req := requirements[key]
		req.NetworkGroup, req.Plane = group, c.KickoffRequirementCompute
		tech := value(req.ComputeTechnology)
		if tech == "" {
			tech = c.KickoffSiteNetworkRequirementComputeTechnology(in.NetworkTechnology)
			if tech == "" || tech == "recommend" {
				tech = c.KickoffGroupRoCE
			}
		}
		req.ComputeTechnology = &tech
		requirements[key] = req
		network := c.KickoffEffectiveComputeNetwork{
			NetworkGroup: group, PatternId: "project-optical-schedule",
			Technology: c.KickoffEffectiveComputeNetworkTechnology(tech),
		}
		if req.ComputeArchitectureId != nil {
			network.ReferenceId = value(req.ComputeReference)
			if network.ReferenceId == rubinDualReference || skill.IsNodeFabricReference(network.ReferenceId) {
				network.PatternId = string(value(req.ComputePattern))
			}
		}
		if tech == c.KickoffGroupRoCE {
			network.RoceVersion = ptr(2)
		}
		out = append(out, network)
	}
	for _, group := range slices.Sorted(maps.Keys(recipes)) {
		recipe := recipes[group]
		req := requirements[networkRequirementKey{group, "compute"}]
		if !scheduled[group] && req.ComputeArchitectureId != nil && value(req.ComputeReference) == rubinDualReference {
			out = append(out, c.KickoffEffectiveComputeNetwork{NetworkGroup: group, ReferenceId: rubinDualReference,
				PatternId: string(value(req.ComputePattern)), Technology: "roce", RoceVersion: ptr(2)})
			continue
		}
		if recipe.conflict || scheduled[group] {
			continue
		}
		var network c.KickoffEffectiveComputeNetwork
		switch recipe.pattern {
		case "ib-rail-leaf-spine":
			network.Technology = "infiniband"
		case "roce-rail-leaf-spine", "ethernet-dual-plane":
			network.Technology = "roce"
			if index, ok := indices[group]; ok && value(matching[index].ComputeTechnology) == c.KickoffGroupEthernet {
				network.Technology = "ethernet"
			}
		default:
			continue
		}
		network.NetworkGroup, network.ReferenceId, network.PatternId = group, recipe.reference, recipe.pattern
		var defaults []string
		reqKey := networkRequirementKey{group, "compute"}
		req = requirements[reqKey]
		req.NetworkGroup, req.Plane = group, c.KickoffRequirementCompute
		if req.ComputeTechnology != nil {
			network.Technology = c.KickoffEffectiveComputeNetworkTechnology(*req.ComputeTechnology)
		} else {
			req.ComputeTechnology = ptr(c.KickoffSiteNetworkRequirementComputeTechnology(network.Technology))
			defaults = append(defaults, "compute_technology")
		}
		if network.Technology == "roce" {
			network.RoceVersion = ptr(2)
		}
		// Spectrum-X 的无损计算网策略随参考方案交接，不能从任意 Ethernet 或存储端接推导。
		if network.Technology == "roce" && recipe.pattern == "ethernet-dual-plane" &&
			(recipe.reference == "dgx-b300-spectrum" || recipe.reference == "gb300-nvl72") {
			network.RoceMode = ptr(c.KickoffEffectiveComputeNetworkRoceMode("lossless"))
		}
		if req.ComputePattern == nil {
			req.ComputePattern = ptr(c.KickoffSiteNetworkRequirementComputePattern(recipe.pattern))
			defaults = append(defaults, "compute_pattern")
		}
		if req.ComputeReference == nil && recipe.reference != "" {
			req.ComputeReference = ptr(recipe.reference)
			defaults = append(defaults, "compute_reference")
		}
		if req.AccessGroupNodes != nil || req.AccessWiring != nil {
			req.CompactReferenceSu = nil
		} else if recipe.reference == "dgx-b300-spectrum" {
			compact := nodes[group] < dgxB300ReferenceNodes
			if req.CompactReferenceSu == nil || *req.CompactReferenceSu != compact {
				req.CompactReferenceSu = &compact
				defaults = append(defaults, "compact_reference_su")
			}
		}
		if req.MaxInterSuOversubscription == nil && recipe.reference != "" {
			req.MaxInterSuOversubscription = ptr(float32(1))
			defaults = append(defaults, "max_inter_su_oversubscription")
		}
		rule := profiles[group]
		if value(req.AccessWiring) == basepodNDR {
			network.SourceUrl = ptr(skill.BasePODNDRWiringSource)
		} else if rule != nil && rule.Source != "" {
			network.SourceUrl = ptr(rule.Source)
		} else if scale, ok := skill.ArchitectureScale(recipe.reference); ok {
			network.SourceUrl = ptr(scale.Source)
		}
		if recipe.pattern == "ethernet-dual-plane" && rule != nil {
			if req.IndependentFailureDomains == nil {
				req.IndependentFailureDomains = ptr(true)
				defaults = append(defaults, "independent_failure_domains")
			}
			// The two named references provide one 400 Gb/s path per GPU per plane.
			// The rack-scale target applies per compute tray, not per cabinet.
			if req.MinimumSurvivingGbps == nil {
				if rate := rule.MinimumSurvivingGbps(); rate != nil {
					req.MinimumSurvivingGbps = rate
					defaults = append(defaults, "minimum_surviving_gbps")
				}
			}
			if req.MinimumNodeAccessGbps == nil {
				if rate := rule.MinimumSurvivingGbps(); rate != nil {
					req.MinimumNodeAccessGbps = ptr(2 * *rate)
					defaults = append(defaults, "minimum_node_access_gbps")
				}
			}
		}
		requirements[reqKey] = req
		if recipe.reference == "gb300-nvl72" && oob[group] && (in.IncludeOob == nil || *in.IncludeOob) && rule != nil && rule.OOBUplinks > 0 {
			key := networkRequirementKey{group, "oob"}
			management := requirements[key]
			management.NetworkGroup, management.Plane = group, c.KickoffRequirementOOB
			if management.MinimumUplinkPeers == nil {
				management.MinimumUplinkPeers = ptr(rule.OOBUplinks)
				defaults = append(defaults, "minimum_uplink_peers")
			}
			requirements[key] = management
		}
		for i := range storage {
			entry := &storage[i]
			if recipe.reference != "dgx-b300-spectrum" || entry.NetworkGroup != group || entry.Mode != "dedicated" || entry.Intent == nil {
				continue
			}
			if entry.MinimumHostGbps == nil {
				entry.MinimumHostGbps = ptr(float32(320)) // 40 GB/s baseline, converted to Gb/s.
				defaults = append(defaults, "storage_minimum_host_gbps")
			}
		}
		if defaultedStoragePeers[group] {
			defaults = append(defaults, "storage_minimum_member_count")
		}
		if len(defaults) > 0 {
			network.DefaultedFields = &defaults
		}
		out = append(out, network)
	}
	if len(out) == 0 {
		return in, nil
	}
	ordered := make([]c.KickoffSiteNetworkRequirement, 0, len(requirements))
	for _, r := range requirements {
		ordered = append(ordered, r)
	}
	slices.SortFunc(ordered, func(a, b c.KickoffSiteNetworkRequirement) int {
		if a.NetworkGroup < b.NetworkGroup || a.NetworkGroup == b.NetworkGroup && a.Plane < b.Plane {
			return -1
		}
		if a.NetworkGroup == b.NetworkGroup && a.Plane == b.Plane {
			return 0
		}
		return 1
	})
	site.NetworkRequirements = &ordered

	if len(storage) > 0 {
		site.StorageGroups = &storage
	}
	in.SiteConstraints = &site
	policy := Policy(in)
	in.Policy = &policy
	return in, out
}
