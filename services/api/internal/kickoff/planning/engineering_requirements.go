package planning

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	c "keel/services/api/internal/kickoffclient"
)

type networkRequirementKey struct{ group, plane string }

func networkRequirements(site *c.KickoffSitePlanningConstraints) map[networkRequirementKey]c.KickoffSiteNetworkRequirement {
	out := map[networkRequirementKey]c.KickoffSiteNetworkRequirement{}
	if site != nil {
		for _, r := range value(site.NetworkRequirements) {
			out[networkRequirementKey{r.NetworkGroup, string(r.Plane)}] = r
		}
	}
	return out
}

func rolePlane(role string) string {
	switch networkRole(role) {
	case ManagementSwitchRole:
		return "management"
	case "storage_switch":
		return "storage"
	case "oob_switch", OOBUplinkRole:
		return "oob"
	default:
		return "compute"
	}
}

func requirementIssue(code, subject, message string, req c.KickoffSiteNetworkRequirement, required, available int, met bool) c.KickoffPlanningIssue {
	item := issue("network", code, subject, message, 1)
	if met {
		item.Severity = "info"
	}
	plane := string(req.Plane)
	item.Detail = &c.KickoffPlanningIssueDetail{
		NetworkGroup: ptr(req.NetworkGroup), Plane: &plane, Required: &required, Available: &available,
	}
	return item
}

// Access-rate resilience uses planned links and actual switch identities. A
// leaf with a single upstream spine loses its usable path if that spine fails.
func computeRequirementIssues(in c.KickoffInteractiveInput, ds []device, pairs []pair, patterns []string, expected ...map[string]int) []c.KickoffPlanningIssue {
	if in.SiteConstraints == nil || len(value(in.SiteConstraints.NetworkRequirements)) == 0 {
		return nil
	}
	active := networkRequirements(in.SiteConstraints)
	rail := slices.Contains(patterns, "roce-rail-leaf-spine") || slices.Contains(patterns, "ib-rail-leaf-spine")
	type endpoint struct {
		rate int64
		loss map[string]int64
	}
	nodes := map[string]device{}
	hosts := map[string]*endpoint{}
	unplacedGroups := map[string]bool{}
	unplacedSwitches := map[string]map[string]bool{}
	type fabricTierKey struct{ group, plane, device string }
	peers := map[fabricTierKey]map[string]bool{}
	corePeers := map[fabricTierKey]map[string]bool{}
	hasCore := map[string]bool{}
	gb300Racks := map[string]int{}
	domains := map[string]map[string]map[string]bool{}
	for _, d := range ds {
		group := value(d.groupInput.NetworkGroup)
		req := active[networkRequirementKey{group, "compute"}]
		if !value(req.IndependentFailureDomains) && req.MinimumSurvivingGbps == nil {
			continue
		}
		nodes[d.key] = d
		if d.rack == "" && d.switchPlane != 0 && (len(expected) == 0 || expected[0][group] == 0) {
			if unplacedSwitches[group] == nil {
				unplacedSwitches[group] = map[string]bool{}
			}
			unplacedSwitches[group][d.key+" ("+planeLabel(int(d.switchPlane>>1))+")"] = true
		}
		if value(req.ComputeReference) == "gb300-nvl72" && d.kind == "rack_scale_system" {
			gb300Racks[group]++
		}
		if networkRole(d.role) == "super_spine" {
			hasCore[group] = true
		}
		if d.kind != "rack_scale_system" && usesGPUFabric(d.kind, d.role) &&
			(d.parent == "" || hasAssemblyPurpose(d.externalPurposes, "compute")) {
			hosts[d.key] = &endpoint{loss: map[string]int64{}}
			if d.rack == "" {
				unplacedGroups[group] = true
			}
		}
	}
	for _, e := range pairs {
		if e.plane != "compute" {
			continue
		}
		a, b := nodes[e.a], nodes[e.b]
		key := fabricTierKey{e.group, e.planningPlane, a.key}
		if b.rack != "" && pairRate(e) > 0 {
			var peersByTier map[fabricTierKey]map[string]bool
			switch {
			case networkRole(a.role) == "leaf" && networkRole(b.role) == "spine":
				peersByTier = peers
			case networkRole(a.role) == "spine" && networkRole(b.role) == "super_spine":
				peersByTier = corePeers
			}
			if peersByTier != nil {
				if peersByTier[key] == nil {
					peersByTier[key] = map[string]bool{}
				}
				peersByTier[key][b.key] = true
			}
		}
		if e.planningPlane != "" && a.key != "" && b.key != "" {
			if domains[e.group] == nil {
				domains[e.group] = map[string]map[string]bool{}
			}
			for _, d := range []device{a, b} {
				if d.kind == "switch" {
					if d.rack == "" {
						unplacedGroups[e.group] = true
					}
					if domains[e.group][d.key] == nil {
						domains[e.group][d.key] = map[string]bool{}
					}
					domains[e.group][d.key][e.planningPlane] = true
				}
			}
		}
	}
	spines := map[string]bool{}
	for _, d := range nodes {
		if networkRole(d.role) == "spine" {
			spines[value(d.groupInput.NetworkGroup)] = true
		}
	}
	for _, e := range pairs {
		if e.plane != "compute" || hosts[e.a] == nil || nodes[e.b].key == "" {
			continue
		}
		to := peers[fabricTierKey{e.group, e.planningPlane, e.b}]
		switches := domains[e.group]
		singlePlaneRail := rail && e.planningPlane != "A" && e.planningPlane != "B"
		needsUplink := gb300Racks[e.group] != 1 && (spines[e.group] || singlePlaneRail || len(switches) > 2 || hasCore[e.group])
		if needsUplink && len(to) == 0 || nodes[e.a].rack == "" || nodes[e.b].rack == "" {
			continue
		}
		h := hosts[e.a]
		rate := int64(pairRate(e))
		liveSpines, soleSpine := 0, ""
		liveCores := map[string]bool{}
		for spine := range to {
			cores := corePeers[fabricTierKey{e.group, e.planningPlane, spine}]
			if hasCore[e.group] && len(cores) == 0 {
				continue
			}
			liveSpines++
			soleSpine = spine
			for core := range cores {
				liveCores[core] = true
			}
		}
		if needsUplink && liveSpines == 0 {
			continue
		}
		h.rate += rate
		h.loss[e.b] += rate
		if liveSpines == 1 {
			h.loss[soleSpine] += rate
		}
		if len(liveCores) == 1 {
			for core := range liveCores {
				h.loss[core] += rate
			}
		}

	}
	worst := map[string]int64{}
	for key, h := range hosts {
		peakLoss := int64(0)
		for _, loss := range h.loss {
			peakLoss = max(peakLoss, loss)
		}
		group := value(nodes[key].groupInput.NetworkGroup)
		remaining := h.rate - peakLoss
		if prior, ok := worst[group]; !ok || remaining < prior {
			worst[group] = remaining
		}
	}
	var out []c.KickoffPlanningIssue
	for _, req := range value(in.SiteConstraints.NetworkRequirements) {
		if req.Plane != "compute" {
			continue
		}
		group := req.NetworkGroup
		if value(req.IndependentFailureDomains) {
			var count int
			if len(expected) > 0 {
				count = expected[0][group]
			}
			out = append(out, computeSwitchRackFinding(req, domains[group], nodes, unplacedSwitches[group], count))
		}
		if req.MinimumSurvivingGbps != nil {
			gbps := int(worst[group] / 1_000_000_000)
			n := *req.MinimumSurvivingGbps
			msg := fmt.Sprintf("单台计算交换机失效后的最弱节点：要求 %d Gbps，规划可保留 %d Gbps 接入线速 / Weakest node after a switch failure: %d Gbps required, %d Gbps planned access rate retained", n, gbps, n, gbps)
			if unplacedGroups[group] {
				msg = "部分计算设备尚未落位，完成落位后再核查故障保留线速 / Some compute equipment is unplaced; complete placement before checking surviving access rate"
			}
			finding := requirementIssue("SITE_REQUIREMENT_COMPUTE_SURVIVAL", group, msg, req, n, gbps, gbps >= n && !unplacedGroups[group])
			if unplacedGroups[group] {
				finding.Detail.Available = nil
			}
			out = append(out, finding)
		}
	}

	return out
}

func computeSwitchRackFinding(req c.KickoffSiteNetworkRequirement, switches map[string]map[string]bool, nodes map[string]device, unplaced map[string]bool, expected int) c.KickoffPlanningIssue {
	byRack := map[string]map[string]bool{}
	switchesByRack := map[string][]string{}
	conflicts, sharedSwitches := map[string]bool{}, map[string]bool{}
	planes := map[string]bool{}
	for key, labels := range switches {
		plane := strings.Join(sortedStringKeys(labels), "+")
		for label := range labels {
			planes[label] = true
		}
		if len(labels) > 1 {
			sharedSwitches[key] = true
		}
		rack := nodes[key].rack
		if rack == "" {
			if unplaced == nil {
				unplaced = map[string]bool{}
			}
			unplaced[key+" ("+plane+")"] = true
			continue
		}
		if byRack[rack] == nil {
			byRack[rack] = map[string]bool{}
		}
		for label := range labels {
			byRack[rack][label] = true
		}
		switchesByRack[rack] = append(switchesByRack[rack], key+" ("+plane+")")
		if len(byRack[rack]) > 1 {
			conflicts[rack] = true
		}
	}
	labels := []string{"A", "B"}
	if expected > 0 {
		labels = nil
		for i := 1; i <= expected; i++ {
			labels = append(labels, strconv.Itoa(i))
		}
	}
	var zh, en []string
	if len(conflicts) > 0 {
		var entries []string
		for _, rack := range sortedStringKeys(conflicts) {
			members := switchesByRack[rack]
			slices.Sort(members)
			entries = append(entries, rack+" ["+strings.Join(members, ", ")+"]")
		}
		racks := strings.Join(entries, " · ")
		zh = append(zh, "跨平面交换机共柜："+racks)
		en = append(en, "Planes share racks: "+racks)
	}
	if len(sharedSwitches) > 0 {
		names := strings.Join(sortedStringKeys(sharedSwitches), ", ")
		zh = append(zh, "多个平面共用交换机："+names)
		en = append(en, "Planes share switches: "+names)
	}
	if len(unplaced) > 0 {
		names := strings.Join(sortedStringKeys(unplaced), ", ")
		zh = append(zh, "交换机未落位："+names)
		en = append(en, "Switches without rack placement: "+names)
	}
	missing := false
	for _, label := range labels {
		if !planes[label] {
			missing = true
			zh = append(zh, label+" 平面未生成交换机端接")
			en = append(en, "No switch connections generated for plane "+label)
		}
	}
	passes := len(zh) == 0
	available := 0
	message := strings.Join(zh, " · ") + " / " + strings.Join(en, " · ")
	if passes {
		available = len(labels)
		message = strings.Join(labels, "/") + " 平面交换机已分柜 / Switches occupy separate racks by plane"
	}
	finding := requirementIssue("SITE_REQUIREMENT_COMPUTE_DOMAINS", req.NetworkGroup, message, req, len(labels), available, passes)
	if len(conflicts) > 0 {
		finding.Detail.RackKeys = ptr(sortedStringKeys(conflicts))
	} else if missing {
		finding.Code = "SITE_REQUIREMENT_COMPUTE_PLANE_MISSING"
	}
	return finding
}

func densityRequirementIssues(in c.KickoffInteractiveInput, ds []device) []c.KickoffPlanningIssue {
	caps := map[string]int{}
	for _, g := range in.DeviceGroups {
		if value(g.MaxDevicesPerRack) > 0 {
			caps[g.GroupKey] = *g.MaxDevicesPerRack
		}
	}
	if len(caps) == 0 {
		return nil
	}
	peak, missing := map[string]int{}, map[string]int{}
	counts := map[[2]string]int{}
	for _, d := range ds {
		if d.parent != "" || caps[d.group] == 0 {
			continue
		}
		if d.rack == "" {
			missing[d.group]++
			continue
		}
		key := [2]string{d.group, d.rack}
		counts[key]++
		peak[d.group] = max(peak[d.group], counts[key])
	}
	var issues []c.KickoffPlanningIssue
	for _, g := range in.DeviceGroups {
		if limit := caps[g.GroupKey]; limit > 0 {
			group := g.GroupKey
			msg := fmt.Sprintf("每柜上限 %d 台，规划最高 %d 台，未落位 %d 台 / Limit %d per rack, highest planned %d, unplaced %d", limit, peak[group], missing[group], limit, peak[group], missing[group])
			i := issue("placement", "SITE_REQUIREMENT_RACK_DENSITY", group, msg, 1)
			if peak[group] <= limit && missing[group] == 0 {
				i.Severity = "info"
			}
			i.Detail = &c.KickoffPlanningIssueDetail{GroupKeys: ptr([]string{group}), Required: ptr(limit), Available: ptr(peak[group])}
			issues = append(issues, i)
		}
	}
	return issues
}

func oobRequirementIssue(req c.KickoffSiteNetworkRequirement, leaves, aggregation []device, pairs []pair) c.KickoffPlanningIssue {
	access := map[string]map[string]bool{}
	for _, d := range leaves {
		access[d.key] = map[string]bool{}
	}
	core := map[string]bool{}
	for _, d := range aggregation {
		core[d.key] = true
	}
	for _, e := range pairs {
		if e.plane == "oob" && e.group == req.NetworkGroup && core[e.b] && access[e.a] != nil {
			access[e.a][e.b] = true
		}
	}
	available := math.MaxInt
	for _, peers := range access {
		available = min(available, len(peers))
	}
	if len(access) == 0 {
		available = 0
	}
	n := *req.MinimumUplinkPeers
	msg := fmt.Sprintf("OOB 每台接入交换机要求 %d 个独立上联对端，规划最少 %d 个 / OOB access switches require %d distinct upstream peers; lowest planned count is %d", n, available, n, available)
	return requirementIssue("SITE_REQUIREMENT_OOB_UPLINKS", req.NetworkGroup, msg, req, n, available, available >= n)
}

// Report hard material coverage and preference uptake from the selected SKU
// for each real link, including links fulfilled by a shared breakout assembly.
func materialRequirementIssue(in c.KickoffInteractiveInput, records []c.KickoffPlanningRecord, index *cableIndex) *c.KickoffPlanningIssue {
	site := in.SiteConstraints
	if site == nil || (len(value(site.AllowedCableMedia)) == 0 && site.PreferredCabling == nil) {
		return nil
	}
	var links, matched, preferred int
	for _, row := range records {
		if row.Kind != "connection" || (value(row.Plane) != "compute" && value(row.Plane) != "storage") {
			continue
		}
		links++
		id := value(row.ModelRevisionId)
		if id == uuid.Nil && row.Status == "assembly_sku" && row.Item != nil {
			id, _ = uuid.Parse(value(row.Item.Attributes.Engineering)["expected.cable_assembly.model_revision_id"])
		}
		model, exists := index.models[id]
		if !exists || !permittedCable(model, in) {
			continue
		}
		matched++
		if preferredCable(model, in) {
			preferred++
		}
	}
	if links == 0 {
		return nil
	}
	msg := fmt.Sprintf("计算与独立存储端接：%d/%d 条已匹配符合允许介质的线缆 / Compute and dedicated storage: %d/%d links matched an allowed cable medium", matched, links, matched, links)
	if site.PreferredCabling != nil && *site.PreferredCabling != "shortest_compatible" && (in.CablingMethod == nil || *in.CablingMethod == "recommend") {
		msg = fmt.Sprintf("计算与独立存储端接：%d/%d 条已匹配，其中 %d 条符合方案偏好 / Compute and dedicated storage: %d/%d links matched, %d use the preferred method", matched, links, preferred, matched, links, preferred)
	}
	item := issue("cable", "SITE_REQUIREMENT_CABLE_MATERIALS", "", msg, 1)
	if matched == links {
		item.Severity = "info"
	}
	item.Detail = &c.KickoffPlanningIssueDetail{Required: ptr(links), Available: ptr(matched)}
	return &item
}
