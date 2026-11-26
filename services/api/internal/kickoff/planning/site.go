package planning

import (
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

func siteStorageModes(site *c.KickoffSitePlanningConstraints) map[string]string {
	out := map[string]string{}
	if site != nil {
		for _, group := range value(site.StorageGroups) {
			out[group.NetworkGroup] = string(group.Mode)
		}
	}
	return out
}

// Use catalog purpose and explicit member selection for both sizing and wiring.
func storageAccessSlot(port cm.CmdbPortTemplate) bool {
	return skill.PlanningPortPurpose(port.TemplatePath, false) == "storage_inband_capable"
}

func siteAccessSlots(management, storage []cm.CmdbPortTemplate, mode string) []cm.CmdbPortTemplate {
	if mode != "converged" {
		return management
	}
	ports := slices.Clone(management)
	for _, port := range storage {
		if storageAccessSlot(port) {
			ports = append(ports, port)
		}
	}
	return ports
}

func filteredStorageSlots(ports []cm.CmdbPortTemplate, bond []string) []cm.CmdbPortTemplate {
	if len(bond) == 0 {
		return ports
	}
	return slices.DeleteFunc(ports, func(p cm.CmdbPortTemplate) bool {
		return !slices.Contains(bond, p.TemplatePath)
	})
}

func siteExternalPairs(ds []device, site *c.KickoffSitePlanningConstraints, used map[string]bool) ([]pair, []c.KickoffPlanningIssue) {
	if site == nil || len(value(site.ExternalLinks)) == 0 {
		return nil, nil
	}
	devices := map[string]device{}
	for _, d := range ds {
		devices[d.key] = d
	}
	endpoint := func(e c.KickoffSiteEndpoint) (device, cm.CmdbPortTemplate, bool) {
		d, ok := devices[e.Device]
		if !ok {
			return d, cm.CmdbPortTemplate{}, false
		}
		for _, p := range Slots(d.model, "all") {
			if p.TemplatePath == e.Port {
				return d, p, true
			}
		}
		return d, cm.CmdbPortTemplate{}, false
	}
	var pairs []pair
	var issues []c.KickoffPlanningIssue
	for _, link := range value(site.ExternalLinks) {
		a, ap, ok := endpoint(link.Local)
		ak := a.key + "/" + ap.Name
		if !ok || used[ak] || a.kind != "switch" || !networkPort(ap, "ethernet") || float32(speed(ap)) < value(link.MinimumGbps)*1e9 {
			issues = append(issues, issue("network", "SITE_HANDOFF_LOCAL_PORT", link.Label, "请选择未占用且速率符合要求的本端交换机端口 / Select a free local switch port meeting the rate", 1))
			continue
		}
		used[ak] = true
		if link.Remote == nil {
			issues = append(issues, issue("network", "SITE_HANDOFF_REMOTE", link.Label, "本端端口已预留，待确认对端后生成线缆和采购项 / Local port reserved; confirm the peer for cabling and procurement", 1))
			continue
		}
		b, bp, ok := endpoint(*link.Remote)
		bk := b.key + "/" + bp.Name
		if !ok || used[bk] || a.key == b.key || !networkPort(bp, "ethernet") || !compatible(ap, bp) || float32(commonSpeed(ap, bp)) < value(link.MinimumGbps)*1e9 {
			issues = append(issues, issue("network", "SITE_HANDOFF_REMOTE_PORT", link.Label, "本端已预留，对端需核对设备、端口、速率或介质 / Local port reserved; verify peer identity, port, rate or media", 1))
			continue
		}
		used[bk] = true
		pairs = append(pairs, pair{a: a.key, b: b.key, pa: ap.Name, pb: bp.Name, ap: ap, bp: bp,
			plane: string(link.Network), purpose: "site_handoff", group: value(a.groupInput.NetworkGroup), technology: "ethernet"})
	}
	return pairs, issues
}

func checkSiteStorage(ds []device, site *c.KickoffSitePlanningConstraints, pairs []pair) []c.KickoffPlanningIssue {
	if site == nil || len(value(site.StorageGroups)) == 0 {
		return nil
	}
	type coverage struct {
		gbps  float32
		peers map[string]bool
	}
	links := map[string]coverage{}
	handoffs := map[string]bool{}
	modes := siteStorageModes(site)
	devices := make(map[string]device, len(ds))
	for _, d := range ds {
		devices[d.key] = d
	}
	for _, e := range pairs {
		if e.purpose == "site_handoff" {
			if e.plane == "storage" || e.plane == "management" && modes[e.group] == "converged" {
				handoffs[e.group] = true
			}
			continue
		}
		for _, end := range []struct {
			key, peer string
			port      cm.CmdbPortTemplate
		}{{e.a, e.b, e.ap}, {e.b, e.a, e.bp}} {
			d := devices[end.key]
			mode := modes[value(d.groupInput.NetworkGroup)]
			if d.kind == "switch" || (mode != "dedicated" || e.plane != "storage") &&
				(mode != "converged" || e.plane != "management" || !storageAccessSlot(end.port)) {
				continue
			}
			entry := links[end.key]
			entry.gbps += float32(commonSpeed(e.ap, e.bp)) / 1e9
			if entry.peers == nil {
				entry.peers = map[string]bool{}
			}
			entry.peers[end.peer] = true
			links[end.key] = entry
		}
	}
	var issues []c.KickoffPlanningIssue
	for _, plan := range value(site.StorageGroups) {
		if plan.Mode == "none" {
			continue
		}
		if value(plan.Source) == "existing" && !handoffs[plan.NetworkGroup] {
			issues = append(issues, issue("network", "SITE_STORAGE_HANDOFF", plan.NetworkGroup, "请确认已有存储接入端接 / Confirm the existing storage handoff", 1))
		}
		plane := "storage"
		if plan.Mode != "dedicated" {
			plane = "management"
		}
		missing := 0
		for _, d := range ds {
			if value(d.groupInput.NetworkGroup) != plan.NetworkGroup || d.kind == "switch" || d.kind == "rack_scale_system" ||
				(d.parent != "" && !hasAssemblyPurpose(d.externalPurposes, plane) &&
					(plan.Mode != "converged" || !hasAssemblyPurpose(d.externalPurposes, "storage"))) {
				continue
			}
			link := links[d.key]
			if link.gbps < value(plan.MinimumHostGbps) || len(link.peers) < max(1, value(plan.MinimumMemberCount)) {
				missing++
			}
		}
		if missing > 0 {
			issues = append(issues, issue("network", "SITE_STORAGE_CAPACITY", plan.NetworkGroup, "主机侧已配链路未满足所需带宽或独立对端数 / Host links do not meet the required bandwidth or independent peer count", missing))
		}
	}
	return issues
}

type sitePowerBudget struct{ limit, load float32 }

func bindSitePower(site *c.KickoffSitePlanningConstraints, racks []*rack, nMinusOne bool) {
	if site == nil {
		return
	}
	lookup := map[string]*rack{}
	for _, rack := range racks {
		lookup[rack.input.ResourceKey] = rack
	}
	for _, group := range value(site.FacilityGroups) {
		if group.Kind != "power" || group.AvailableW == nil {
			continue
		}
		limit := *group.AvailableW
		if nMinusOne && group.AvailableAfterFailureW != nil {
			limit = min(limit, *group.AvailableAfterFailureW)
		}
		budget := &sitePowerBudget{limit: limit}
		for _, key := range group.RackKeys {
			if rack := lookup[key]; rack != nil {
				rack.sharedPower = append(rack.sharedPower, budget)
			}
		}
	}
}

func siteFacilityIssues(in c.KickoffInteractiveInput, ds []device) []c.KickoffPlanningIssue {
	if in.SiteConstraints == nil || len(value(in.SiteConstraints.FacilityGroups)) == 0 {
		return nil
	}
	byRack := map[string][]device{}
	policy := Policy(in)
	for _, d := range ds {
		if d.rack != "" && (d.parent == "" || d.kind == "rack_scale_system") {
			byRack[d.rack] = append(byRack[d.rack], d)
		}
	}
	cooling := map[string]bool{}
	var issues []c.KickoffPlanningIssue
	for _, group := range value(in.SiteConstraints.FacilityGroups) {
		unknown, load := 0, float32(0)
		for _, key := range group.RackKeys {
			if group.Kind == "liquid_cooling" {
				cooling[key] = true
			}
			for _, d := range byRack[key] {
				if d.power == nil {
					unknown++
				}
				load += value(d.power)
			}
		}
		if group.AvailableW == nil || unknown > 0 ||
			(policy.RequireNMinusOne && group.AvailableAfterFailureW == nil) {
			issues = append(issues, issue("power", "SITE_FACILITY_CAPACITY_UNKNOWN", group.Label, "请补确认容量、故障后容量或设备负载 / Confirm capacity, failover capacity or equipment load", 1))
			continue
		}
		if group.Kind == "liquid_cooling" && (load > *group.AvailableW ||
			(policy.RequireNMinusOne && load > value(group.AvailableAfterFailureW))) {
			issues = append(issues, issue("power", "SITE_COOLING_HEAT_SPLIT_REQUIRED", group.Label, "整柜电功率上界超过冷却容量，需确认液冷与风冷分担 / IT power envelope exceeds cooling capacity; confirm the liquid and air heat split", 1))
		}
	}
	for _, d := range ds {
		if len(cooling) > 0 && d.kind == "rack_scale_system" && d.rack != "" && !cooling[d.rack] &&
			(string(value(d.groupInput.Platform)) == "gb200" || string(value(d.groupInput.Platform)) == "gb300") {
			issues = append(issues, issue("placement", "SITE_COOLING_ZONE_REQUIRED", d.rack, "请确认整柜的液冷接入分区 / Confirm the rack-scale system cooling zone", 1))
		}
	}
	return issues
}

func siteInputIssues(in c.KickoffInteractiveInput) []c.KickoffPlanningIssue {
	if in.SiteConstraints == nil {
		return nil
	}
	groups := map[string]int{}
	for _, group := range in.DeviceGroups {
		groups[group.GroupKey] = group.Quantity
	}
	var issues []c.KickoffPlanningIssue
	for _, entry := range value(in.SiteConstraints.BootGroups) {
		if groups[entry.GroupKey] == 0 {
			issues = append(issues, issue("input", "SITE_BOOT_GROUP_UNKNOWN", entry.GroupKey, "请选择现有装机设备组 / Select an existing installation group", 1))
			continue
		}
		missing := []string{}
		for _, item := range []struct {
			label string
			value *string
		}{
			{"DHCP", entry.Dhcp}, {"DNS", entry.Dns}, {"NTP", entry.Ntp}, {"镜像源 / image origin", entry.ImageOrigin},
		} {
			if strings.TrimSpace(value(item.value)) == "" {
				missing = append(missing, item.label)
			}
		}
		if len(missing) > 0 {
			issues = append(issues, issue("contract", "SITE_BOOT_SERVICES", entry.GroupKey, "装机准备需确认 / Confirm for installation: "+strings.Join(missing, ", "), len(missing)))
		}
	}
	return issues
}

func siteExpansionIssues(in c.KickoffInteractiveInput, ds []device, pairs []pair, futureSizing []c.KickoffPlanningIssue) []c.KickoffPlanningIssue {
	if in.SiteConstraints == nil || len(value(in.SiteConstraints.ExpansionGroups)) == 0 {
		return nil
	}
	groups := map[string]c.KickoffInteractiveDeviceGroup{}
	for _, group := range in.DeviceGroups {
		groups[group.GroupKey] = group
	}
	used := map[string]bool{}
	siteExternalPairs(ds, in.SiteConstraints, used)
	for _, pair := range pairs {
		used[pair.a+"/"+pair.pa] = true
		used[pair.b+"/"+pair.pb] = true
	}
	free := map[string]int{}
	for _, d := range ds {
		if d.kind != "switch" || networkRole(d.role) != "leaf" {
			continue
		}
		for _, port := range planningSwitchSlots(d.model, "compute") {
			if !used[d.key+"/"+port.Name] {
				free[value(d.groupInput.NetworkGroup)]++
			}
		}
	}
	var issues []c.KickoffPlanningIssue
	for _, entry := range value(in.SiteConstraints.ExpansionGroups) {
		group, exists := groups[entry.GroupKey]
		if !exists || entry.TargetQuantity < group.Quantity {
			issues = append(issues, issue("network", "SITE_EXPANSION_TARGET_INVALID", entry.GroupKey, "目标规模不能小于本期设备数量 / Target size cannot be below the current quantity", 1))
			continue
		}
		additional := entry.TargetQuantity - group.Quantity
		if additional == 0 {
			continue
		}
		msg := fmt.Sprintf("未来新增 %d 台；所在网络组现有 Leaf 未占用端口 %d 个，须按 Rail 及速率复核 / %d future devices; %d unused Leaf ports in the network group, verify rail and rate",
			additional, free[value(group.NetworkGroup)], additional, free[value(group.NetworkGroup)])
		notice := issue("network", "SITE_EXPANSION_RESERVE", entry.GroupKey, msg, additional)
		notice.Severity = "info"
		issues = append(issues, notice)
	}
	for _, recommendation := range futureSizing {
		if recommendation.Code != "SWITCH_QUANTITY_RECOMMENDED" {
			continue
		}
		recommendation.Code = "SITE_EXPANSION_SWITCH_CAPACITY"
		recommendation.Severity = "info"
		recommendation.Message = fmt.Sprintf("目标规模另需核对 %d 台 %s 交换机；单独列入扩容预算 / Target size needs %d additional %s switches; budget them for expansion separately", recommendation.Count, recommendation.Subject, recommendation.Count, recommendation.Subject)
		issues = append(issues, recommendation)
	}
	return issues
}

func futureSiteSizing(in c.KickoffInteractiveInput, proposal c.KickoffEngineeringProposal, models map[uuid.UUID]cm.CmdbModelRevision) []c.KickoffPlanningIssue {
	if in.SiteConstraints == nil || len(value(in.SiteConstraints.ExpansionGroups)) == 0 {
		return nil
	}
	targets := map[string]int{}
	for _, x := range value(in.SiteConstraints.ExpansionGroups) {
		targets[x.GroupKey] = x.TargetQuantity
	}
	in.DeviceGroups = slices.Clone(in.DeviceGroups)
	for i := range in.DeviceGroups {
		group := &in.DeviceGroups[i]
		group.Quantity = max(group.Quantity, targets[group.GroupKey])
	}
	_, issues := SizeSwitches(in, proposal, models)
	return issues
}

// Use the same medium and shortest distances as cable selection. Only a
// unique documented route contributes confirmed segment demand.
func sitePathIssues(in c.KickoffInteractiveInput, ds []device, pairs []pair, records []c.KickoffPlanningRecord, catalog []cm.CmdbModelRevision) []c.KickoffPlanningIssue {
	paths := value(in.PathSegments)
	if !slices.ContainsFunc(paths, func(p c.KickoffPlanningPath) bool {
		return p.AvailableCables != nil || p.IdentifiedPassiveLossDb != nil
	}) {
		return nil
	}
	devices, rackNodes := map[string]string{}, map[string]string{}
	for _, r := range in.Resources {
		rackNodes[r.ResourceKey] = value(r.PathNode)
	}
	for _, d := range ds {
		devices[d.key] = rackNodes[d.rack]
	}
	selected := map[string]cm.CmdbModelRevision{}
	catalogByID := make(map[string]cm.CmdbModelRevision, len(catalog))
	for _, m := range catalog {
		catalogByID[m.ModelRevisionId.String()] = m
	}
	for _, r := range records {
		if r.Kind == "connection" && r.Item != nil && r.ModelRevisionId != nil {
			selected[r.Item.ItemKey] = catalogByID[r.ModelRevisionId.String()]
		}
	}
	type step struct {
		node string
		path c.KickoffPlanningPath
	}
	graphs := map[string]map[string][]pathEdge{}
	adjacent := map[string]map[string][]step{}
	cache := map[string]map[string]map[string]float32{}
	loads := map[string]int{}
	type routeKey struct{ medium, a, b string }
	type route struct {
		segments []c.KickoffPlanningPath
		exact    bool
	}
	routes := map[routeKey]route{}
	unclear, optical := 0, 0
	for _, e := range pairs {
		a, b := devices[e.a], devices[e.b]
		m, ok := selected[plannedConnectionKey(e)]
		if a == "" || b == "" || a == b || !ok {
			continue
		}
		medium := cableMedium(str(Ext(m), "cable_construction"))
		if graphs[medium] == nil {
			graphs[medium] = mediumGraph(in, medium)
			adjacent[medium] = map[string][]step{}
			cache[medium] = map[string]map[string]float32{}
			for _, segment := range paths {
				if !pathAllowsMedium(segment, medium) {
					continue
				}
				adjacent[medium][segment.FromNode] = append(adjacent[medium][segment.FromNode], step{segment.ToNode, segment})
				adjacent[medium][segment.ToNode] = append(adjacent[medium][segment.ToNode], step{segment.FromNode, segment})
			}
		}
		key := routeKey{medium, a, b}
		r, cached := routes[key]
		if !cached {
			dist := cache[medium][b]
			if dist == nil {
				dist = distances(graphs[medium], b, "")
				cache[medium][b] = dist
			}
			_, r.exact = dist[a]
			for at := a; at != b && r.exact; {
				var matching []step
				for _, next := range adjacent[medium][at] {
					if d, exists := dist[next.node]; exists && d < dist[at] &&
						abs32(dist[at]-d-next.path.LengthM) < .0001 {
						matching = append(matching, next)
					}
				}
				if len(matching) != 1 {
					r.exact = false
					break
				}
				at = matching[0].node
				r.segments = append(r.segments, matching[0].path)
			}
			routes[key] = r
		}
		if !r.exact {
			unclear++
			continue
		}
		hasPassiveLoss := false
		for _, segment := range r.segments {
			loads[segment.SegmentKey]++
			hasPassiveLoss = hasPassiveLoss || value(segment.IdentifiedPassiveLossDb) > 0
		}
		if medium == "fiber" && hasPassiveLoss {
			optical++
		}
	}
	var issues []c.KickoffPlanningIssue
	for _, p := range paths {
		if p.AvailableCables != nil && loads[p.SegmentKey] > *p.AvailableCables {
			count := loads[p.SegmentKey] - *p.AvailableCables
			issues = append(issues, issue("cable", "SITE_PATH_CAPACITY", p.SegmentKey, "规划连接已超过该段申报容量，请调整布线路径 / Routed connections exceed the segment capacity; revise the path", count))
		}
	}
	if unclear > 0 {
		issues = append(issues, issue("cable", "SITE_PATH_UNCONFIRMED", "routing", "部分连接没有唯一登记路径，路径容量待确认 / Some connections have no unique documented route", unclear))
	}
	if optical > 0 {
		issues = append(issues, issue("cable", "SITE_OPTICAL_LOSS_REVIEW", "optical", "光路存在中间连接损耗，请核对所选模块的端到端光功率预算 / Confirm end-to-end optical power budget for paths with passive loss", optical))
	}
	return issues
}

func abs32(v float32) float32 {
	return max(v, -v)
}

func connectionIntent(eng map[string]string) string {
	if eng["network.site_handoff"] == "true" {
		return "site_handoff"
	}
	return eng["network.purpose"]
}
