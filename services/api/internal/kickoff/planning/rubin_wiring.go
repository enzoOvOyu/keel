package planning

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

const rubinLaneRate = 200_000_000_000
const rubinNativeChannelPath = "/native-channel/"
const rubinReferenceLaneRecordBudget = 262_144

func isRubinNativeCage(port cm.CmdbPortTemplate) bool {
	return port.PortKind == "physical" && strings.EqualFold(value(port.Connector), "MMC-16") &&
		strings.HasPrefix(port.TemplatePath, "cpo/connectors/")
}

func rubinNativePort(port cm.CmdbPortTemplate, channel int) cm.CmdbPortTemplate {
	lane := strconv.Itoa(channel)
	port.TemplatePath += rubinNativeChannelPath + lane
	port.Name += " / channel " + lane
	port.PortKind, port.SupportedSpeedBps = "ethernet", []int{rubinLaneRate}
	return port
}

// Switch template coordinates describe a lane. Resolve its physical fiber socket
// independently of whether this hop goes through a shuffle panel.
func rubinSwitchSocket(p cm.CmdbPortTemplate) string {
	if socket, _, ok := strings.Cut(p.TemplatePath, rubinNativeChannelPath); ok {
		return socket
	}
	cage, child, split := strings.Cut(p.TemplatePath, planningModePath)
	if !split {
		return ""
	}
	switch {
	case strings.EqualFold(value(p.Connector), "MMC-16"):
		return cage
	case strings.EqualFold(value(p.Connector), "OSFP"):
		mode, lane, _ := strings.Cut(child, "/")
		n, err := strconv.Atoi(lane)
		if mode == "8x200G" && err == nil && n >= 1 && n <= 8 {
			return fmt.Sprintf("%s/MPO-%d", cage, 1+(n-1)/4)
		}
	}
	return ""
}

// A direct four-channel cable must have the same peer socket on every used
// lane in both directions. Shared or shuffled exits keep their design coordinates.
func qualifyDirectSocketPairs(links []pair) {
	type socket struct{ device, path string }
	peers := make(map[socket]socket)
	fanout := make(map[socket]bool)
	bind := func(local, remote socket) {
		if previous, ok := peers[local]; ok && previous != remote {
			fanout[local] = true
		}
		peers[local] = remote
	}
	for _, link := range links {
		if link.refSocketA == "" || link.refSocketB == "" {
			continue
		}
		a, b := socket{link.a, link.refSocketA}, socket{link.b, link.refSocketB}
		bind(a, b)
		bind(b, a)
	}
	for i := range links {
		link := &links[i]
		link.refDirectSpan = link.refDirectSpan && link.refSocketA != "" && link.refSocketB != "" &&
			!fanout[socket{link.a, link.refSocketA}] && !fanout[socket{link.b, link.refSocketB}]
	}
}

// RubinDesigns attaches the exact inventory and sizing of each alternative to
// the common site plan. A supplied physical schedule keeps its original keys.
func RubinDesigns(base []ReferencePlan, choices []c.KickoffPlanningReferenceChoices) []ReferencePlan {
	if len(choices) == 0 {
		return base
	}
	var designs []ReferencePlan
	for _, source := range base {
		var groups []c.KickoffPlanningReferenceChoices
		scheduled := scheduledComputeGroups(source.Input)
		for _, group := range choices {
			selected := value(networkRequirements(source.Input.SiteConstraints)[networkRequirementKey{group.NetworkGroup, "compute"}].ComputeArchitectureId)
			group.Choices = slices.DeleteFunc(slices.Clone(group.Choices), func(choice c.KickoffComputeArchitectureChoice) bool {
				if !SelectableArchitecture(choice) || selected != "" && value(choice.ArchitectureId) != selected || scheduled[group.NetworkGroup] && !value(choice.Feasible) {
					return true
				}
				var leaves, spines int
				for _, d := range value(choice.DeviceGroups) {
					switch switchGroupRole(d) {
					case "leaf":
						leaves += d.Quantity
					case "spine":
						spines += d.Quantity
					}
				}
				return choice.ReferenceSizing == nil || leaves != choice.ReferenceSizing.LeafCount || spines != choice.ReferenceSizing.SpineCount
			})
			if len(group.Choices) > 0 {
				groups = append(groups, group)
			}
		}
		if len(groups) == 0 {
			designs = append(designs, source)
			continue
		}
		build := func(active int, alternate int) ReferencePlan {
			design := source
			design.Spares = slices.Clone(source.Spares)
			design.Rubin = map[string]c.KickoffComputeReferenceSizing{}
			for i, group := range groups {
				index := 0
				if active == i {
					index = alternate
				}
				choice := group.Choices[index]
				design.Spares = append(design.Spares, NodeFabricSpares(source.Input, group.NetworkGroup, choice)...)
				design.Input = setRubinDesignGroup(design.Input, group.NetworkGroup, choice)
				design.Rubin[group.NetworkGroup] = *choice.ReferenceSizing
				design.Key += "-" + value(choice.ArchitectureId)
			}
			return design
		}
		designs = append(designs, build(-1, 0))
		for i, group := range groups {
			for j := 1; j < len(group.Choices); j++ {
				designs = append(designs, build(i, j))
			}
		}
	}
	return designs
}

func NodeFabricSpares(in c.KickoffInteractiveInput, group string, choice c.KickoffComputeArchitectureChoice) []c.KickoffPlanningIssue {
	used := map[uuid.UUID]int{}
	for _, d := range value(choice.DeviceGroups) {
		if computeSwitchGroup(d) {
			used[value(d.ModelRevisionId)] += d.Quantity
		}
	}
	var spare []c.KickoffPlanningIssue
	for _, d := range in.DeviceGroups {
		if value(d.NetworkGroup) != group || !computeSwitchGroup(d) {
			continue
		}
		id := value(d.ModelRevisionId)
		active := min(d.Quantity, used[id])
		used[id] -= active
		if excess := d.Quantity - active; excess > 0 {
			finding := issue("network", "COMPUTE_SWITCH_SPARES", d.GroupKey,
				"本候选未使用的计算交换机 / Compute switches unused by this candidate", excess)
			if choice.HgxNcpSizing != nil {
				finding.Severity = "info"
			} else {
				finding.Severity = "error"
			}
			finding.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: d.NetworkGroup, ModelRevisionId: d.ModelRevisionId,
				Required: &active, Available: &d.Quantity}
			spare = append(spare, finding)
		}
	}
	return spare
}

func setRubinDesignGroup(in c.KickoffInteractiveInput, group string, choice c.KickoffComputeArchitectureChoice) c.KickoffInteractiveInput {
	site := value(in.SiteConstraints)
	reqs := slices.Clone(value(site.NetworkRequirements))
	i := slices.IndexFunc(reqs, func(req c.KickoffSiteNetworkRequirement) bool {
		return req.Plane == "compute" && req.NetworkGroup == group
	})
	if i < 0 {
		i = len(reqs)
		reqs = append(reqs, c.KickoffSiteNetworkRequirement{Plane: "compute", NetworkGroup: group})
	}
	reqs[i].ComputeReference, reqs[i].ComputeArchitectureId = &choice.Reference.ReferenceId, choice.ArchitectureId
	reqs[i].ComputeTechnology = ptr(c.KickoffGroupRoCE)
	reqs[i].ComputePattern = ptr(c.KickoffSiteNetworkRequirementComputePattern(choice.PatternId))
	site.NetworkRequirements = &reqs
	in.SiteConstraints = &site
	// CPU, storage, OOB and any unrelated fabrics keep their original identities.
	in.DeviceGroups = slices.DeleteFunc(slices.Clone(in.DeviceGroups), func(d c.KickoffInteractiveDeviceGroup) bool {
		return value(d.NetworkGroup) == group && computeSwitchGroup(d)
	})
	for _, d := range value(choice.DeviceGroups) {
		if computeSwitchGroup(d) {
			in.DeviceGroups = append(in.DeviceGroups, d)
		}
	}
	return in
}

// Compiles the reference lane endpoints independently of fiber procurement.
// Switch port paths always begin at a published cage. An integrated CPO
// channel is a reference coordinate and never treated as an installed NOS alias.
func compileRubinWiring(ds []device, sizingByGroup map[string]c.KickoffComputeReferenceSizing, schedule *scheduledCompute) []c.KickoffPlanningIssue {
	if len(sizingByGroup) == 0 {
		return nil
	}
	byGroup := map[string][]device{}
	for _, d := range ds {
		group := value(d.groupInput.NetworkGroup)
		if _, ok := sizingByGroup[group]; ok {
			byGroup[group] = append(byGroup[group], d)
		}
	}
	var issues []c.KickoffPlanningIssue
	remaining := rubinReferenceLaneRecordBudget
	for _, group := range slices.Sorted(maps.Keys(sizingByGroup)) {
		if schedule.groups[group] {
			continue
		}
		// Once a reference is selected the generic compute solver must never substitute different wiring.
		schedule.groups[group] = true
		sizing := sizingByGroup[group]
		sharing := referencePlaneSharing(sizing)
		requested := value(sizing.PlannedAccessLanes) + sizing.LeafCount*sharing*sizing.UplinksPerLeaf
		if requested > remaining {
			finding := issue("network", "RUBIN_REFERENCE_DETAIL_LIMIT", group,
				fmt.Sprintf("参考定容已保留；该组 %d 条 Lane 超出本次逐端口展开容量 %d / Reference sizing is retained; %d lanes exceed this run's remaining detail capacity of %d",
					requested, remaining, requested, remaining), 1)
			finding.Severity = "error"
			finding.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: &group, Plane: ptr("compute"), Required: &requested, Available: ptr(remaining)}
			issues = append(issues, finding)
			continue
		}
		links, err := rubinReferencePairs(group, byGroup[group], sizing)
		if err != nil {
			finding := issue("network", "RUBIN_REFERENCE_PORT_PROFILE_REQUIRED", group, err.Error(), 1)
			finding.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: &group, Plane: ptr("compute")}
			issues = append(issues, finding)
			continue
		}
		remaining -= len(links)
		for _, link := range links {
			schedule.used[link.a+"/"+link.pa] = true
			schedule.used[link.b+"/"+link.pb] = true
		}
		schedule.links = append(schedule.links, links...)
		schedule.groups[group], schedule.upstream[group] = true, true
	}
	return issues
}

func referencePlaneSharing(s c.KickoffComputeReferenceSizing) int {
	if s.PlanesPerSwitch != nil {
		return *s.PlanesPerSwitch
	}
	return max(1, (s.Planes*s.UnitCount*s.Rails)/max(s.LeafCount, 1))
}

// Preview and generation must resolve the same card lanes on the same published revisions.
func rubinSwitchLaneSlots(model cm.CmdbModelRevision, sharing, radix, rate int) []cm.CmdbPortTemplate {
	var slots []cm.CmdbPortTemplate
	if sharing == 4 {
		byPath := map[string]cm.CmdbPortTemplate{}
		for _, port := range value(model.PortTemplates) {
			byPath[port.TemplatePath] = port
		}
		for cage := 1; cage <= radix; cage++ {
			p := byPath["cpo/connectors/"+strconv.Itoa(cage)]
			if p.TemplatePath == "" || !strings.EqualFold(value(p.Connector), "MMC-16") {
				break
			}
			slots = append(slots, p)
		}
	} else {
		for _, p := range switchSlots(model, "compute") {
			if p.PortKind == "ethernet" && slices.Contains(p.SupportedSpeedBps, rate) {
				slots = append(slots, p)
			}
		}
	}
	return slots
}

func rubinReferencePortInputs(in c.KickoffInteractiveInput, group string, choice c.KickoffComputeArchitectureChoice, models map[uuid.UUID]cm.CmdbModelRevision) error {
	sizing := choice.ReferenceSizing
	rate := sizing.AccessLaneGbps * bitsPerGb
	in.DeviceGroups = value(choice.DeviceGroups)
	in = applyRubinSwitchModes(in, models, map[string]bool{group: true})
	for _, g := range in.DeviceGroups {
		model := models[value(g.ModelRevisionId)]
		switch {
		case computeSwitchGroup(g):
			m, _ := planningModel(g, model)
			radix := value(sizing.LaneRadixPerPlane)
			if len(rubinSwitchLaneSlots(m, referencePlaneSharing(*sizing), radix, rate)) < radix {
				return fmt.Errorf("%s 缺少本方案所需的 %d 个 %dG 通道位置 / %s does not expose the required %d lane positions at %dG", g.GroupKey, radix, sizing.AccessLaneGbps, g.GroupKey, radix, sizing.AccessLaneGbps)
			}
		case g.AssetType == "rack_scale_system":
			var trays int
			for _, member := range value(model.AssemblyTemplates) {
				if member.AssetType != "compute_tray" || !templateAllowsPurpose(member, "compute") {
					continue
				}
				trays += member.Quantity
				tray := applyRubinTrayMode(assemblyMemberModel(model, member, models))
				ports := map[string]bool{}
				for _, p := range value(tray.PortTemplates) {
					if slices.Contains(p.SupportedSpeedBps, rate) {
						ports[p.TemplatePath] = true
					}
				}
				for _, lane := range value(sizing.TrayLanes) {
					path := (rubinTrayLane{cage: lane.Cage, lane: lane.Lane}).templatePath()
					if !ports[path] {
						return fmt.Errorf("%s 的计算托盘缺少 %s 的 %dG 配置 / %s compute tray lacks %s at %dG", g.GroupKey, path, sizing.AccessLaneGbps, g.GroupKey, path, sizing.AccessLaneGbps)
					}
				}
			}
			if sizing.NvlinkDomain == nil || trays != sizing.NvlinkDomain.ComputeTrays {
				return fmt.Errorf("%s 的已发布计算托盘数量与所选架构不符 / %s published compute tray count differs from the design", g.GroupKey, g.GroupKey)
			}
		}
	}
	return nil
}

func rubinReferencePairs(group string, ds []device, sizing c.KickoffComputeReferenceSizing) ([]pair, error) {
	var racks, leaves, spines []device
	trays := map[string][]device{}
	for _, d := range ds {
		switch d.kind {
		case "rack_scale_system":
			racks = append(racks, d)
		case "compute_tray":
			if hasAssemblyPurpose(d.externalPurposes, "compute") {
				trays[d.parent] = append(trays[d.parent], d)
			}
		case "switch":
			switch networkRole(d.role) {
			case "leaf":
				leaves = append(leaves, d)
			case "spine":
				spines = append(spines, d)
			}
		}
	}
	if len(racks) != sizing.Racks || len(leaves) != sizing.LeafCount || len(spines) != sizing.SpineCount {
		return nil, fmt.Errorf("实际设备范围与参考定容不一致 / Inventory differs from the reference quantities")
	}
	order := func(a, b device) int { return strings.Compare(a.key, b.key) }
	slices.SortFunc(racks, order)
	slices.SortFunc(leaves, order)
	slices.SortFunc(spines, order)
	sharing := referencePlaneSharing(sizing)
	chassisGroups := sizing.Planes / sharing
	radix := value(sizing.LaneRadixPerPlane)
	if radix == 0 {
		radix = 512
	}
	rate := sizing.AccessLaneGbps * bitsPerGb
	traysPerRack := value(sizing.PlannedAccessLanes) / max(1, sizing.Racks*sizing.Rails*sizing.Planes)
	trayLanes := map[[2]int]c.KickoffReferenceTrayLane{}
	for _, c := range value(sizing.TrayLanes) {
		trayLanes[[2]int{c.Plane, c.Rail}] = c
	}
	leafSlots := map[*[]cm.CmdbPortTemplate][]cm.CmdbPortTemplate{}
	traySlots := map[*[]cm.CmdbPortTemplate]map[string]cm.CmdbPortTemplate{}
	switchPorts := func(d device) []cm.CmdbPortTemplate {
		cacheKey := d.model.PortTemplates
		if slots, ok := leafSlots[cacheKey]; ok {
			return slots
		}
		slots := rubinSwitchLaneSlots(d.model, sharing, radix, rate)
		leafSlots[cacheKey] = slots
		return slots
	}
	for _, sw := range slices.Concat(leaves, spines) {
		if len(switchPorts(sw)) < radix {
			return nil, fmt.Errorf("%s 需要 %d 个已登记 Lane 位置 / requires %d qualified lane positions", sw.key, radix, radix)
		}
	}
	switchPort := func(d device, slot, plane int) cm.CmdbPortTemplate {
		p := switchPorts(d)[slot]
		if sharing == 4 {
			lane := rubinNativePort(p, (plane-1)%sharing+1)
			lane.SupportedSpeedBps = []int{rate}
			return lane
		}
		return p
	}
	links := make([]pair, 0, value(sizing.PlannedAccessLanes)+sizing.LeafCount*sharing*sizing.UplinksPerLeaf)
	add := func(a, b device, ap, bp cm.CmdbPortTemplate, plane, rail, unit int, sourceSocket string) {
		socketA, socketB := rubinSwitchSocket(ap), rubinSwitchSocket(bp)
		shuffled := sizing.UplinkShuffle
		if sourceSocket != "" {
			socketA, shuffled = sourceSocket, sizing.AccessShuffle
		}
		links = append(links, pair{a: a.key, b: b.key, pa: ap.Name, pb: bp.Name, ap: ap, bp: bp,
			plane: "compute", technology: "ethernet", purpose: "roce", group: group,
			planningPlane: strconv.Itoa(plane), rail: strconv.Itoa(rail), planningUnit: computeUnitKey(rubinNCPReference, unit), linkRateBPS: rate, refSocketA: socketA, refSocketB: socketB,
			referenceOnly: true, refDirectSpan: !shuffled})
	}
	for rackIndex, rack := range racks {
		members := trays[rack.key]
		if len(members) != traysPerRack {
			return nil, fmt.Errorf("%s 需要 %d 个计算托盘 / expected %d compute trays", rack.key, traysPerRack, traysPerRack)
		}
		slices.SortFunc(members, order)
		for trayIndex, tray := range members {
			key := tray.model.PortTemplates
			if traySlots[key] == nil {
				traySlots[key] = map[string]cm.CmdbPortTemplate{}
				for _, p := range value(key) {
					traySlots[key][p.TemplatePath] = p
				}
			}
			nodeInSU := rackIndex%sizing.RacksPerSu*traysPerRack + trayIndex
			for plane := 1; plane <= sizing.Planes; plane++ {
				for rail := 1; rail <= sizing.Rails; rail++ {
					lane := trayLanes[[2]int{plane, rail}]
					port := rubinTrayLane{cage: lane.Cage, lane: lane.Lane}
					hostPort := traySlots[key][port.templatePath()]
					if lane.Cage == 0 {
						return nil, fmt.Errorf("%s 的参考配线表缺 Plane %d / Rail %d / Reference tray mapping missing for this plane and rail", tray.key, plane, rail)
					}
					if !slices.Contains(hostPort.SupportedSpeedBps, rate) {
						return nil, fmt.Errorf("%s 的端口 %s 未登记 %d Gb/s 模式 / Tray port has no published mode at the design rate", tray.key, port.templatePath(), sizing.AccessLaneGbps)
					}
					slot := (rackIndex/sizing.RacksPerSu*sizing.Rails+rail-1)*chassisGroups + (plane-1)/sharing
					leaf := leaves[slot]
					add(tray, leaf, hostPort, switchPort(leaf, nodeInSU, plane), plane, rail, rackIndex/sizing.RacksPerSu+1, fmt.Sprintf("OSFP-%d / MPO-%d", lane.Cage, lane.Mpo))
				}
			}
		}
	}
	// Use the remaining half-radix for uplinks. Peer-major numbering
	// gives each spine the same load and keeps the start of the uplink bank aligned.
	perGroupSpines := sizing.SpineCount / chassisGroups
	lanesPerPeer := sizing.UplinksPerLeaf / perGroupSpines
	stride := lanesPerPeer
	if sharing == 1 && !sizing.UplinkShuffle {
		// A direct twin-DR4 or MMC socket carries four lanes to the same peer.
		// Use spare lane positions at block boundaries without increasing the
		// number of active uplinks. Check both chassis before reserving padding.
		aligned := ((lanesPerPeer + 3) / 4) * 4
		leafPeers := sizing.LeafCount / chassisGroups
		if aligned*perGroupSpines <= radix-radix/2 && aligned*leafPeers <= radix {
			stride = aligned
		}
	}
	for leafIndex, leaf := range leaves {
		chassis := leafIndex % chassisGroups
		leafRank := leafIndex / chassisGroups
		for plane := chassis*sharing + 1; plane <= (chassis+1)*sharing; plane++ {
			for peer := 0; peer < perGroupSpines; peer++ {
				spine := spines[peer*chassisGroups+chassis]
				for lane := 0; lane < lanesPerPeer; lane++ {
					a := radix/2 + peer*stride + lane
					b := leafRank*stride + lane
					add(leaf, spine, switchPort(leaf, a, plane), switchPort(spine, b, plane), plane, leafRank%sizing.Rails+1, leafRank/sizing.Rails+1, "")
				}
			}
		}
	}
	qualifyDirectSocketPairs(links)
	return links, nil
}

func ApplyRubinDesignModes(in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision, design ReferencePlan) c.KickoffInteractiveInput {
	if len(design.Rubin) == 0 {
		return in
	}
	groups := make(map[string]bool, len(design.Rubin))
	for group := range design.Rubin {
		groups[group] = true
	}
	return applyRubinSwitchModes(in, models, groups)
}

// Physical material demand is counted at the occupied chassis cage or connector
// pair. One cage can carry several independent Plane/Rail records.
func referenceOpticalMaterials(links []pair, devices map[string]device, catalog []cm.CmdbModelRevision) []c.KickoffPlanningRecord {
	type socket struct{ device, path string }
	type material struct{ group, kind, connectorA, connectorB string }
	cages := map[material]map[socket]bool{}
	spans := map[material]map[[2]socket]bool{}
	useByGroup := map[material]map[string]c.KickoffPlannedMaterialUse{}
	recordUse := func(k material, link pair, side string) {
		u := plannedMaterialUse(link, devices[link.a], devices[link.b])
		if side != "" {
			u.InstalledSide = ptr(c.KickoffPlannedMaterialUseInstalledSide(side))
		}
		if useByGroup[k] == nil {
			useByGroup[k] = map[string]c.KickoffPlannedMaterialUse{}
		}
		useByGroup[k][strings.Join([]string{u.Application, u.EndpointARole, u.EndpointBRole, side}, "|")] = u
	}
	usesFor := func(k material) *[]c.KickoffPlannedMaterialUse {
		var uses []c.KickoffPlannedMaterialUse
		for _, id := range slices.Sorted(maps.Keys(useByGroup[k])) {
			uses = append(uses, useByGroup[k][id])
		}
		return &uses
	}
	sortKeys := func(a, b material) int {
		if a.group != b.group {
			return strings.Compare(a.group, b.group)
		}
		if a.kind != b.kind {
			return strings.Compare(a.kind, b.kind)
		}
		if a.connectorA != b.connectorA {
			return strings.Compare(a.connectorA, b.connectorA)
		}
		return strings.Compare(a.connectorB, b.connectorB)
	}
	for _, link := range links {
		if !link.referenceOnly {
			continue
		}
		for _, ep := range []struct {
			device string
			port   cm.CmdbPortTemplate
		}{{link.a, link.ap}, {link.b, link.bp}} {
			cage, _, split := strings.Cut(ep.port.TemplatePath, planningModePath)
			if !split || !strings.EqualFold(value(ep.port.Connector), "OSFP") {
				continue
			}
			kind := "tray"
			if link.nodeFabric {
				kind = "hgx-host"
				if devices[ep.device].kind == "switch" {
					kind = "hgx-switch"
				}
			} else if devices[ep.device].kind != "compute_tray" {
				// SN6600-LD supports this RHS twin DR4 module. Integrated CPO has no switch module.
				if str(Ext(devices[ep.device].model), "manufacturer_part_number") != "920-9N62F-00LI-GC1" {
					continue
				}
				kind = "switch"
			}
			key := material{group: link.group, kind: kind}
			side := "a"
			if ep.device == link.b {
				side = "b"
			}
			recordUse(key, link, side)
			if cages[key] == nil {
				cages[key] = map[socket]bool{}
			}
			cages[key][socket{ep.device, cage}] = true
		}
		if link.refDirectSpan {
			kind := "uplink"
			if link.nodeFabric && networkRole(devices[link.b].role) == "super_spine" {
				kind = "core"
			}
			if devices[link.a].kind == "compute_tray" || link.nodeFabric && devices[link.a].kind == "server" {
				kind = "access"
			}
			connector := func(path string) string {
				if strings.Contains(path, "MPO-") {
					return "MPO-12/APC"
				}
				return "MMC-16"
			}
			key := material{link.group, kind, connector(link.refSocketA), connector(link.refSocketB)}
			recordUse(key, link, "")
			if spans[key] == nil {
				spans[key] = map[[2]socket]bool{}
			}
			spans[key][[2]socket{{link.a, link.refSocketA}, {link.b, link.refSocketB}}] = true
		}
	}
	var optic *uuid.UUID
	for _, m := range catalog {
		if IsRubinReferenceOptic(m) {
			if optic != nil && *optic != m.ModelRevisionId {
				optic = nil
				break
			}
			optic = ptr(m.ModelRevisionId)
		}
	}
	var rows []c.KickoffPlanningRecord
	for _, key := range slices.SortedFunc(maps.Keys(cages), sortKeys) {
		msg := "托盘 OSFP / Occupied compute tray cages"
		if key.kind == "switch" {
			msg = "交换机 OSFP / Occupied switch cages"
		}
		label, selected := rubinTrayOpticOPN, optic
		if strings.HasPrefix(key.kind, "hgx-") {
			label = "800G OSFP · 2 × 400G DR4"
			selected = nil
			msg = "按已用模块笼口去重；具体料号随服务器或交换机配置匹配"
		}
		rows = append(rows, c.KickoffPlanningRecord{
			Kind: "bom", RecordKey: "52-reference-" + key.kind + "-optics:" + key.group, Label: label,
			MaterialUses: usesFor(key), GroupKey: ptr(key.group), Plane: ptr("compute"), Quantity: ptr(len(cages[key])), ModelRevisionId: selected,
			ProcurementKind: ptr(c.KickoffPlanningRecordProcurementKind("optic_requirement")),
			QuantityBasis:   ptr(c.KickoffPlanningRecordQuantityBasisPhysicalEndpointRequirement),
			Status:          "reference_requirement", Message: ptr(msg),
		})
	}
	for _, key := range slices.SortedFunc(maps.Keys(spans), sortKeys) {
		label := "Leaf–Spine"
		if key.kind == "core" {
			label = "Spine–SuperSpine"
		}
		if key.kind == "access" {
			label = "计算节点–Leaf"
		}
		label += " · " + key.connectorA + " ↔ " + key.connectorB
		rows = append(rows, c.KickoffPlanningRecord{
			Kind: "bom", RecordKey: "52-reference-" + key.kind + "-spans:" + key.group, Label: label,
			MaterialUses: usesFor(key), GroupKey: ptr(key.group), Plane: ptr("compute"), Quantity: ptr(len(spans[key])),
			ConnectorA: ptr(key.connectorA), ConnectorB: ptr(key.connectorB), Medium: ptr("singlemode"),
			Status: "reference_requirement", Message: ptr("唯一连接器对；待匹配项目长度和线缆料号 / Unique connector pairs; project length and cable SKU pending"),
		})
	}
	return rows
}
