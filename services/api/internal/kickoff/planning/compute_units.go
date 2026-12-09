package planning

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"

	"github.com/google/uuid"

	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

type computeUnit struct {
	key, group, pattern string
	reference           c.KickoffEngineeringReference
	ordinal             int
	nodeOrdinal         int
	accessGroup         string
}

func computeUnitKey(reference string, ordinal int) string {
	return reference + "/SU-" + strconv.Itoa(ordinal)
}

// A Compute Unit is derived from the selected reference and stable device
// order within a user-defined network group. Rack-scale descendants reuse the
// unit of the purchased rack, so trays never inflate the SU or power totals.
func computeUnitAssignments(ds []device, proposal c.KickoffEngineeringProposal, site ...*c.KickoffSitePlanningConstraints) map[string]computeUnit {
	var requirements map[networkRequirementKey]c.KickoffSiteNetworkRequirement
	if len(site) > 0 {
		requirements = networkRequirements(site[0])
	}
	rubinGroups := map[string]bool{}
	for key, req := range requirements {
		if key.plane == "compute" && value(req.ComputeReference) == rubinNCPReference && req.ComputeArchitectureId != nil {
			rubinGroups[key.group] = true
		}
	}
	if proposal.ReferenceId == "" && len(rubinGroups) == 0 {
		return nil
	}
	recipes := deviceComputeRecipes(proposal, ds, site...)
	references := map[string]c.KickoffEngineeringReference{}
	for _, ref := range skill.EngineeringCatalog().References {
		references[ref.ReferenceId] = ref
	}
	roots := []device{}
	for _, d := range ds {
		if (d.kind == "server" || d.kind == "rack_scale_system") && usesGPUFabric(d.kind, d.role) {
			roots = append(roots, d)
		}
	}
	sort.Slice(roots, func(i, j int) bool { return roots[i].key < roots[j].key })
	counts := map[[2]string]int{}
	layouts := map[string]accessLayout{}
	rubinReferences := map[uuid.UUID]c.KickoffEngineeringReference{}
	out := make(map[string]computeUnit, len(roots))
	for _, d := range roots {
		group := value(d.groupInput.NetworkGroup)
		recipe := recipes[group]
		ref, ok := references[recipe.reference]
		if rubinGroups[group] && d.kind == "rack_scale_system" {
			rubinRef, checked := rubinReferences[d.model.ModelRevisionId]
			if !checked {
				for _, option := range skill.MatchingHardwareReferences(d.model.ModelId, d.model.VariantId, d.kind, 1, "roce") {
					if option.Reference.ReferenceId == rubinNCPReference {
						rubinRef = option.Reference
						rubinRef.ScalableUnitSize = rubinRacksPerSU
						break
					}
				}
				rubinReferences[d.model.ModelRevisionId] = rubinRef
			}
			if rubinRef.ReferenceId != "" {
				ref, ok = rubinRef, true
				recipe = computeRecipe{reference: rubinNCPReference, pattern: "roce-rail-leaf-spine"}
			}
		}
		if !ok || recipe.conflict {
			continue
		}
		scope := [2]string{group, ref.ReferenceId}
		node := counts[scope]
		unit := node / ref.ScalableUnitSize
		counts[scope]++
		var accessGroup string
		if size := requirements[networkRequirementKey{group, "compute"}].AccessGroupNodes; size != nil && d.kind == "server" {
			layout, known := layouts[group]
			if !known {
				rule := skill.ReferenceWiringForModel(scopeComputeProposal(proposal, recipe), string(value(d.groupInput.Platform)), d.model.ModelId)
				layout = rackAccessLayout(rule, recipe.pattern == "ethernet-dual-plane", int(*size))
				layouts[group] = layout
			}
			if layout.groupNodes > 0 {
				accessGroup = fmt.Sprintf("access-%d/%d", layout.groupNodes, node/layout.groupNodes+1)
			}
		}
		out[d.key] = computeUnit{
			key: computeUnitKey(ref.ReferenceId, unit+1), group: group,
			pattern: recipe.pattern, reference: ref, ordinal: unit, nodeOrdinal: node, accessGroup: accessGroup,
		}
	}
	for _, d := range ds {
		if d.kind == "compute_tray" {
			if unit, ok := out[d.parent]; ok {
				out[d.key] = unit
			}
		}
	}
	return out
}

func plannedGPUCount(model cm.CmdbModelRevision) int {
	count := 0
	for _, component := range value(model.ComponentTemplates) {
		if component.ComponentType == "gpu" {
			count += component.Quantity
		}
	}
	return count
}

type fabricSwitch struct{ name, plane string }
type assessedUnit struct {
	view       c.KickoffComputeUnitPlan
	pattern    string
	power      float32
	powerKnown int
	gpus       int
	gpuUnknown bool
	racks      map[string]bool
	lanes      map[string]map[string]int64
}

func computeUnitAssessment(in c.KickoffInteractiveInput, ds []device, pairs []pair, units map[string]computeUnit, patterns ...string) ([]c.KickoffComputeUnitPlan, []c.KickoffPlanningIssue) {
	if len(units) == 0 {
		return nil, nil
	}
	requirements := networkRequirements(in.SiteConstraints)
	facility := map[string][]c.KickoffSiteFacilityGroup{}
	if in.SiteConstraints != nil {
		for _, zone := range value(in.SiteConstraints.FacilityGroups) {
			for _, rack := range zone.RackKeys {
				facility[rack] = append(facility[rack], zone)
			}
		}
	}
	pdusByRack := map[string]int{}
	for _, rack := range in.Resources {
		pdusByRack[rack.ResourceKey] = len(value(rack.Pdus))
	}
	groups := map[string]int{}
	byUnit := map[string]*assessedUnit{}
	byDevice := make(map[string]string, len(units))
	roles := make(map[string]string, len(ds))
	for _, d := range ds {
		roles[d.key] = networkRole(d.role)
		if d.kind == "pdu" && d.rack != "" {
			pdusByRack[d.rack]++
		}
		unit, ok := units[d.key]
		if !ok {
			continue
		}
		id := unit.group + "\x00" + unit.key
		byDevice[d.key] = id
		if d.kind == "compute_tray" {
			continue
		}
		entry := byUnit[id]
		if entry == nil {
			entry = &assessedUnit{
				view: c.KickoffComputeUnitPlan{UnitKey: unit.key, NetworkGroup: unit.group,
					ComputePod:  requirements[networkRequirementKey{unit.group, "compute"}].ComputePod,
					ReferenceId: unit.reference.ReferenceId, ReferenceNodes: unit.reference.ScalableUnitSize,
					Planes: []c.KickoffComputeUnitPlane{}},
				pattern: unit.pattern, racks: map[string]bool{}, lanes: map[string]map[string]int64{},
			}
			groups[unit.group]++
			byUnit[id] = entry
		}
		entry.view.PlannedNodes++
		if d.rack != "" {
			entry.racks[d.rack] = true
		}
		if d.power != nil {
			entry.power += *d.power
			entry.powerKnown++
		} else {
			entry.view.MissingPowerNodes++
		}
		count := plannedGPUCount(d.model)
		entry.gpus += count
		entry.gpuUnknown = entry.gpuUnknown || count == 0
	}
	type networkPlane struct{ group, plane string }
	fabrics := map[networkPlane]fabricCapacity{}
	accessPlanes := map[string]map[string]bool{}
	uplinks := map[fabricSwitch]int64{}
	for _, e := range pairs {
		if e.plane != "compute" {
			continue
		}
		plane := e.planningPlane
		if plane == "" {
			plane = "compute"
		}
		rate := int64(pairRate(e))
		if rate <= 0 {
			continue
		}
		switch {
		case roles[e.a] == "leaf" && roles[e.b] == "spine",
			roles[e.a] == "spine" && roles[e.b] == "super_spine":
			key := networkPlane{e.group, plane}
			if fabrics[key] == nil {
				fabrics[key] = fabricCapacity{}
			}
			fabrics[key].connectTier(e.a, e.b, rate)
			if roles[e.a] == "leaf" {
				uplinks[fabricSwitch{e.a, plane}] += rate
			}
		case byDevice[e.a] != "" && roles[e.b] == "leaf":
			entry := byUnit[byDevice[e.a]]
			if entry != nil {
				if entry.lanes[plane] == nil {
					entry.lanes[plane] = map[string]int64{}
				}
				entry.lanes[plane][e.b] += rate
				group := entry.view.NetworkGroup
				if accessPlanes[group] == nil {
					accessPlanes[group] = map[string]bool{}
				}
				accessPlanes[group][plane] = true
			}
		}
	}
	unitsByGroup := map[string][]string{}
	for id, unit := range byUnit {
		unitsByGroup[unit.view.NetworkGroup] = append(unitsByGroup[unit.view.NetworkGroup], id)
	}
	for _, ids := range unitsByGroup {
		sort.Slice(ids, func(i, j int) bool { return naturalPortLess(ids[i], ids[j]) })
	}
	var out []c.KickoffComputeUnitPlan
	var issues []c.KickoffPlanningIssue
	for id, unit := range byUnit {
		dual := unit.pattern == "ethernet-dual-plane" ||
			(unit.pattern == "" && slices.Contains(patterns, "ethernet-dual-plane"))
		u := &unit.view
		u.RackCount = len(unit.racks)
		if unit.powerKnown > 0 {
			u.PowerW = &unit.power
		}
		if !unit.gpuUnknown {
			u.GpuCount = &unit.gpus
		}
		coolingZones := map[string]bool{}
		powerZones := map[string]bool{}
		pdus := 0
		for rack := range unit.racks {
			pdus += pdusByRack[rack]
			for _, zone := range facility[rack] {
				switch zone.Kind {
				case "liquid_cooling":
					coolingZones[zone.Label] = true
				case "power":
					powerZones[zone.Label] = true
				}
			}
		}
		if len(unit.racks) > 0 {
			u.RackKeys = ptr(sortedStringKeys(unit.racks))
		}
		if pdus > 0 {
			u.RegisteredPduCount = &pdus
		}
		if len(powerZones) > 0 {
			u.PowerZones = ptr(sortedStringKeys(powerZones))
		}
		if len(coolingZones) > 0 {
			u.CoolingZones = ptr(sortedStringKeys(coolingZones))
		}
		planeNames := make([]string, 0, len(unit.lanes))
		for plane := range unit.lanes {
			planeNames = append(planeNames, plane)
		}
		if dual {
			planeNames = []string{"A", "B"}
		}
		slices.Sort(planeNames)
		ratio := max(float32(1), value(requirements[networkRequirementKey{u.NetworkGroup, "compute"}].MaxInterSuOversubscription))
		for _, plane := range planeNames {
			var access, leafCapacity int64
			source := unit.lanes[plane]
			for leaf, down := range source {
				access += down
				leafCapacity += min(down, uplinks[fabricSwitch{leaf, plane}])
			}
			lane := c.KickoffComputeUnitPlane{Plane: plane, AccessGbps: float32(access) / 1e9, LeafUplinkGbps: float32(leafCapacity) / 1e9}
			if dual && access == 0 {
				finding := issue("network", "COMPUTE_PLANE_UNWIRED", u.UnitKey+"/"+plane,
					"本 SU 的计算平面没有有效接入链路 / No effective access links on this SU compute plane", 1)
				finding.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: &u.NetworkGroup, Plane: &plane}
				issues = append(issues, finding)
			}
			if groups[u.NetworkGroup] > 1 {
				fabric := fabrics[networkPlane{u.NetworkGroup, plane}]
				sources := fabricPhase(source, "up")
				reachableLeaves := fabric.reachable(sources)
				peers, networkTargets := map[string]int64{}, map[string]int64{}
				reachableUnits := 0
				var peerAccess int64
				for _, other := range unitsByGroup[u.NetworkGroup] {
					if other == id {
						continue
					}
					hasPath := false
					for leaf, rate := range byUnit[other].lanes[plane] {
						if reachableLeaves[leaf+"\x00down"] || source[leaf] > 0 {
							hasPath = true
							peers[leaf] += rate
							networkTargets[leaf] = access
							peerAccess += rate
						}
					}
					if hasPath {
						reachableUnits++
					}
				}
				cross := fabric.closCapacityBetween(source, peers)
				lane.CrossSuNetworkUpperBoundGbps = ptr(float32(fabric.closCapacityBetween(source, networkTargets)) / 1e9)
				lane.CrossSuPeerAccessGbps = ptr(float32(peerAccess) / 1e9)
				lane.CrossSuUpperBoundGbps = ptr(float32(cross) / 1e9)
				lane.ReachableUnits = ptr(reachableUnits)
				offered := min(access, peerAccess)
				if offered > 0 && cross > 0 {
					lane.CrossSuOversubscriptionLowerBound = ptr(max(1, float32(offered)/float32(cross)))
				}
				if reachableUnits < groups[u.NetworkGroup]-1 || cross < int64(math.Ceil(float64(offered)/float64(ratio))) {
					finding := issue("network", "SITE_REQUIREMENT_CROSS_SU_CAPACITY", u.UnitKey+"/"+plane,
						fmt.Sprintf("%s 平面跨 SU 容量或可达范围不足（目标 ≤ %.2f:1，容量上界 %.0f Gbps） / Plane %s has insufficient cross-SU capacity or reach (target ≤ %.2f:1, upper bound %.0f Gbps)", plane, ratio, *lane.CrossSuUpperBoundGbps, plane, ratio, *lane.CrossSuUpperBoundGbps), 1)
					finding.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: &u.NetworkGroup, Plane: ptr("compute")}
					issues = append(issues, finding)
				}
			}
			u.Planes = append(u.Planes, lane)
		}
		out = append(out, *u)
	}
	// Check concurrent traffic separately from each SU's individual maximum.
	// Two deterministic partitions expose both adjacent and alternating SU contention.
	for group, ids := range unitsByGroup {
		if len(ids) < 4 {
			continue
		}
		ratio := max(float32(1), value(requirements[networkRequirementKey{group, "compute"}].MaxInterSuOversubscription))
		for _, plane := range sortedStringKeys(accessPlanes[group]) {
			fabric := fabrics[networkPlane{group, plane}]
			for _, alternating := range []bool{false, true} {
				from, to := map[string]int64{}, map[string]int64{}
				var fromRate, toRate int64
				for n, id := range ids {
					source := n < len(ids)/2
					if alternating {
						source = n%2 == 0
					}
					if source {
						fromRate += addCapacity(from, byUnit[id].lanes[plane])
					} else {
						toRate += addCapacity(to, byUnit[id].lanes[plane])
					}
				}
				required := int64(math.Ceil(float64(min(fromRate, toRate)) / float64(ratio)))
				if required == 0 {
					continue
				}
				actual := fabric.closCapacityBetween(from, to)
				if actual >= required {
					continue
				}
				label, english := "连续分组", "contiguous partition"
				if alternating {
					label, english = "交替分组", "alternating partition"
				}
				finding := issue("network", "SITE_REQUIREMENT_SHARED_SU_CAPACITY", group+"/"+plane+"/"+english,
					fmt.Sprintf("%s 平面 %s并发目标 %.0f Gbps，共享路径最多 %.0f Gbps / Plane %s %s concurrent demand %.0f Gbps, shared capacity %.0f Gbps", plane, label,
						float64(required)/bitsPerGb, float64(actual)/bitsPerGb, plane, english, float64(required)/bitsPerGb, float64(actual)/bitsPerGb), 1)
				finding.Detail = &c.KickoffPlanningIssueDetail{
					NetworkGroup: ptr(group), Plane: ptr("compute"),
					Required: ptr(int(math.Ceil(float64(required) / bitsPerGb))), Available: ptr(int(actual / bitsPerGb)),
				}
				issues = append(issues, finding)
			}
		}
	}
	short := map[string]bool{}
	for _, finding := range issues {
		if finding.Detail != nil && finding.Detail.NetworkGroup != nil {
			short[*finding.Detail.NetworkGroup] = true
		}
	}
	checked := map[string]float32{}
	for _, unit := range out {
		for _, lane := range unit.Planes {
			if bound := lane.CrossSuOversubscriptionLowerBound; bound != nil {
				checked[unit.NetworkGroup] = max(checked[unit.NetworkGroup], *bound)
			}
		}
	}
	for group, bound := range checked {
		req := requirements[networkRequirementKey{group, "compute"}]
		if short[group] || req.MaxInterSuOversubscription == nil {
			continue
		}
		target := *req.MaxInterSuOversubscription
		message := fmt.Sprintf("跨 SU 超售目标 ≤ %.2f:1，已接端口推算的最不利下界 %.2f:1 / Cross-SU oversubscription target ≤ %.2f:1; worst modeled lower bound %.2f:1", target, bound, target, bound)
		finding := issue("network", "SITE_REQUIREMENT_CROSS_SU_CAPACITY_SUMMARY", group, message, 1)
		finding.Severity = "info"
		finding.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: ptr(group), Plane: ptr("compute")}
		issues = append(issues, finding)
	}
	sortComputeFindings(issues)
	sort.Slice(out, func(i, j int) bool {
		if out[i].NetworkGroup == out[j].NetworkGroup {
			return naturalPortLess(out[i].UnitKey, out[j].UnitKey)
		}
		return out[i].NetworkGroup < out[j].NetworkGroup
	})
	return out, issues
}

// Core edges consume actual unused spine and Super Spine ports. The configured
// ratio sizes the cross-SU tier; each selected plane has independent peers.
func connectComputeCore(spines, cores []device, dual, gb200SLG bool, local map[string]int64, req c.KickoffSiteNetworkRequirement, ports map[string][]cm.CmdbPortTemplate, used map[string]bool, add func(device, device, cm.CmdbPortTemplate, cm.CmdbPortTemplate) bool, out *[]pair) []c.KickoffPlanningIssue {
	if len(cores) == 0 {
		return nil
	}
	var issues []c.KickoffPlanningIssue
	ratio := max(float32(1), value(req.MaxInterSuOversubscription))
	nextPort := map[string]map[string]int{}
	load := map[string]int64{}
	for i, spine := range spines {
		need := int64(math.Ceil(float64(local[spine.key]) / float64(ratio)))
		if need == 0 {
			continue
		}
		eligible := []device{}
		for j, core := range cores {
			if (!dual || i%2 == j%2) && (!gb200SLG || i%6 == j%6) {
				eligible = append(eligible, core)
			}
		}
		slices.SortStableFunc(eligible, func(a, b device) int {
			return cmp.Compare(load[a.key], load[b.key])
		})
		start := 0
		for _, port := range ports[spine.key] {
			if need <= 0 {
				break
			}
			if used[spine.key+"/"+port.Name] || speed(port) == 0 {
				continue
			}
			for offset := range eligible {
				position := (start + offset) % len(eligible)
				core := eligible[position]
				index := nextPort[core.key]
				if index == nil {
					index = map[string]int{}
					nextPort[core.key] = index
				}
				rateKey := fmt.Sprint(port.SupportedSpeedBps)
				candidates := ports[core.key]
				for at := index[rateKey]; at < len(candidates); at++ {
					peer := candidates[at]
					if used[core.key+"/"+peer.Name] || !compatible(port, peer) {
						if index[rateKey] == at {
							index[rateKey]++
						}
						continue
					}
					if !add(spine, core, port, peer) {
						continue
					}
					if dual {
						(*out)[len(*out)-1].planningPlane = planeLabel(i % 2)
					}
					bps := int64(commonSpeed(port, peer))
					load[core.key] += bps
					need -= bps
					start = (position + 1) % len(eligible)
					break
				}
				if used[spine.key+"/"+port.Name] {
					break
				}
			}
		}
		if need > 0 {
			issues = append(issues, issue("network", "SITE_REQUIREMENT_SUPER_SPINE_CAPACITY", spine.group,
				fmt.Sprintf("Super Spine 仍缺 %.0f Gbps 可用上联 / Super Spine needs %.0f Gbps more uplink capacity", float64(need)/1e9, float64(need)/1e9), 1))
		}
	}
	return issues
}
