package planning

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"

	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

type computeUnit struct {
	key, group, pattern string
	reference           c.KickoffEngineeringReference
	ordinal             int
}

// A Compute Unit is derived from the selected reference and stable device
// order within a user-defined network group. Rack-scale descendants reuse the
// unit of the purchased rack, so trays never inflate the SU or power totals.
func computeUnitAssignments(ds []device, proposal c.KickoffEngineeringProposal, site ...*c.KickoffSitePlanningConstraints) map[string]computeUnit {
	if proposal.ReferenceId == "" {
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
	out := make(map[string]computeUnit, len(roots))
	for _, d := range roots {
		group := value(d.groupInput.NetworkGroup)
		recipe := recipes[group]
		ref, ok := references[recipe.reference]
		if !ok || recipe.conflict {
			continue
		}
		scope := [2]string{group, ref.ReferenceId}
		unit := counts[scope] / ref.ScalableUnitSize
		counts[scope]++
		out[d.key] = computeUnit{
			key: ref.ReferenceId + "/SU-" + strconv.Itoa(unit+1), group: group,
			pattern: recipe.pattern, reference: ref, ordinal: unit,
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

type unitLane struct{ unit, plane string }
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

type capacityEdge struct {
	peer string
	bps  int64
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
	uplinks := map[fabricSwitch][]capacityEdge{}
	coreUplinks := map[fabricSwitch][]capacityEdge{}
	leafUnits := map[fabricSwitch]map[string]int64{}
	spineLeaves := map[fabricSwitch]map[fabricSwitch]int64{}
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
		a, b := fabricSwitch{e.a, plane}, fabricSwitch{e.b, plane}
		switch {
		case roles[e.a] == "leaf" && roles[e.b] == "spine":
			uplinks[a] = append(uplinks[a], capacityEdge{peer: e.b, bps: rate})
			if spineLeaves[b] == nil {
				spineLeaves[b] = map[fabricSwitch]int64{}
			}
			spineLeaves[b][a] += rate
		case roles[e.a] == "spine" && roles[e.b] == "super_spine":
			coreUplinks[a] = append(coreUplinks[a], capacityEdge{peer: e.b, bps: rate})
		case byDevice[e.a] != "" && roles[e.b] == "leaf":
			id := byDevice[e.a]
			entry := byUnit[id]
			if entry == nil {
				continue
			}
			if entry.lanes[plane] == nil {
				entry.lanes[plane] = map[string]int64{}
			}
			entry.lanes[plane][e.b] += rate
			if leafUnits[b] == nil {
				leafUnits[b] = map[string]int64{}
			}
			leafUnits[b][id] += rate
		}
	}
	spineUnits := map[fabricSwitch]map[string]bool{}
	coreUnits := map[fabricSwitch]map[string]bool{}
	for leaf, ids := range leafUnits {
		for _, link := range uplinks[leaf] {
			spine := fabricSwitch{link.peer, leaf.plane}
			if spineUnits[spine] == nil {
				spineUnits[spine] = map[string]bool{}
			}
			for id := range ids {
				spineUnits[spine][id] = true
			}
		}
	}
	for spine, ids := range spineUnits {
		for _, link := range coreUplinks[spine] {
			core := fabricSwitch{link.peer, spine.plane}
			if coreUnits[core] == nil {
				coreUnits[core] = map[string]bool{}
			}
			for id := range ids {
				coreUnits[core][id] = true
			}
		}
	}
	accessByUnit := make(map[string]map[string]int64, len(byUnit))
	for id, unit := range byUnit {
		accessByUnit[id] = map[string]int64{}
		for plane, leaves := range unit.lanes {
			for _, rate := range leaves {
				accessByUnit[id][plane] += rate
			}
		}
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
			var access, leafCapacity, sourceCut, cross, networkCross int64
			reach := map[string]bool{}
			toSpine := map[fabricSwitch]int64{}
			for leaf, down := range unit.lanes[plane] {
				access += down
				leafKey := fabricSwitch{leaf, plane}
				var peerDown int64
				for other, rate := range leafUnits[leafKey] {
					reach[other] = true
					if other != id {
						peerDown += rate
					}
				}
				var up int64
				for _, link := range uplinks[leafKey] {
					up += link.bps
					toSpine[fabricSwitch{link.peer, plane}] += link.bps
				}
				leafCapacity += min(up, down)
				// Count this leaf's source traffic once, even when a local
				// peer and an upstream spine both reach the same other SU.
				sourceCut += min(down, peerDown+up)
				cross += min(down, peerDown)
				networkCross += min(down, peerDown)
			}
			for spine, bandwidth := range toSpine {
				var peerDown, peerNetwork int64
				for leaf, uplink := range spineLeaves[spine] {
					// Shared source leaves already supplied local delivery.
					if leafUnits[leaf][id] > 0 {
						continue
					}
					var leafPeerDown int64
					for _, rate := range leafUnits[leaf] {
						leafPeerDown += rate
					}
					peerDown += min(uplink, leafPeerDown)
					if leafPeerDown > 0 {
						peerNetwork += uplink
					}
				}
				for other := range spineUnits[spine] {
					reach[other] = true
				}
				var coreCapacity int64
				for _, link := range coreUplinks[spine] {
					members := coreUnits[fabricSwitch{link.peer, plane}]
					if len(members) > 1 {
						coreCapacity += link.bps
					}
					for other := range members {
						reach[other] = true
					}
				}
				cross += min(bandwidth, peerDown+coreCapacity)
				networkCross += min(bandwidth, peerNetwork+coreCapacity)
			}
			delete(reach, id)
			lane := c.KickoffComputeUnitPlane{Plane: plane, AccessGbps: float32(access) / 1e9, LeafUplinkGbps: float32(leafCapacity) / 1e9}
			if dual && access == 0 {
				finding := issue("network", "COMPUTE_PLANE_UNWIRED", u.UnitKey+"/"+plane,
					"本 SU 的计算平面没有有效接入链路 / No effective access links on this SU compute plane", 1)
				finding.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: &u.NetworkGroup, Plane: &plane}
				issues = append(issues, finding)
			}
			if groups[u.NetworkGroup] > 1 {
				var peerAccess int64
				for other := range reach {
					peerAccess += accessByUnit[other][plane]
				}
				networkCross = min(sourceCut, networkCross)
				cross = min(sourceCut, cross, peerAccess)
				lane.CrossSuNetworkUpperBoundGbps = ptr(float32(networkCross) / 1e9)
				lane.CrossSuPeerAccessGbps = ptr(float32(peerAccess) / 1e9)
				lane.CrossSuUpperBoundGbps = ptr(float32(cross) / 1e9)
				lane.ReachableUnits = ptr(len(reach))
				offered := min(access, peerAccess)
				if offered > 0 && cross > 0 {
					lane.CrossSuOversubscriptionLowerBound = ptr(max(1, float32(offered)/float32(cross)))
				}
				if len(reach) < groups[u.NetworkGroup]-1 || cross < int64(math.Ceil(float64(offered)/float64(ratio))) {
					finding := issue("network", "SITE_REQUIREMENT_CROSS_SU_CAPACITY", u.UnitKey+"/"+plane,
						fmt.Sprintf("%s 平面跨 SU 上联或可达范围不足（目标 ≤ %.2f:1，容量上界 %.0f Gbps，实际对端接入 %.0f Gbps） / Plane %s cross-SU capacity or reach is short (target ≤ %.2f:1, upper bound %.0f Gbps, destination access %.0f Gbps)", plane, ratio, *lane.CrossSuUpperBoundGbps, *lane.CrossSuPeerAccessGbps, plane, ratio, *lane.CrossSuUpperBoundGbps, *lane.CrossSuPeerAccessGbps), 1)
					finding.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: &u.NetworkGroup, Plane: ptr("compute")}
					issues = append(issues, finding)
				}
			}
			u.Planes = append(u.Planes, lane)
		}
		out = append(out, *u)
	}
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
