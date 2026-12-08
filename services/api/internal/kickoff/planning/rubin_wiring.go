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
				if selected != "" && value(choice.ArchitectureId) != selected || scheduled[group.NetworkGroup] && !value(choice.Feasible) {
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
				design.Spares = append(design.Spares, rubinSwitchSpares(source.Input, group.NetworkGroup, choice)...)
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

func rubinSwitchSpares(in c.KickoffInteractiveInput, group string, choice c.KickoffComputeArchitectureChoice) []c.KickoffPlanningIssue {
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
			finding.Severity = "info"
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
		sizing := sizingByGroup[group]
		sharing := 1
		if sizing.Implementation == "SN6800-LD" {
			sharing = 4
		}
		requested := value(sizing.PlannedAccessLanes) + sizing.LeafCount*sharing*sizing.UplinksPerLeaf
		if requested > remaining {
			finding := issue("network", "RUBIN_REFERENCE_DETAIL_LIMIT", group,
				fmt.Sprintf("参考定容已保留；该组 %d 条 Lane 超出本次逐端口展开容量 %d / Reference sizing is retained; %d lanes exceed this run's remaining detail capacity of %d",
					requested, remaining, requested, remaining), 1)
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
	sharing := 1
	if sizing.Implementation == "SN6800-LD" {
		sharing = 4
	}
	chassisGroups := sizing.Planes / sharing
	leafSlots := map[*[]cm.CmdbPortTemplate][]cm.CmdbPortTemplate{}
	traySlots := map[*[]cm.CmdbPortTemplate]map[string]cm.CmdbPortTemplate{}
	switchPorts := func(d device) []cm.CmdbPortTemplate {
		cacheKey := d.model.PortTemplates
		if slots, ok := leafSlots[cacheKey]; ok {
			return slots
		}
		var slots []cm.CmdbPortTemplate
		if sharing == 4 {
			byPath := map[string]cm.CmdbPortTemplate{}
			for _, port := range value(cacheKey) {
				byPath[port.TemplatePath] = port
			}
			for cage := 1; cage <= 512; cage++ {
				p := byPath["cpo/connectors/"+strconv.Itoa(cage)]
				if p.TemplatePath == "" || !strings.EqualFold(value(p.Connector), "MMC-16") {
					break
				}
				slots = append(slots, p)
			}
		} else {
			for _, p := range switchSlots(d.model, "compute") {
				if p.PortKind == "ethernet" && slices.Contains(p.SupportedSpeedBps, rubinLaneRate) {
					slots = append(slots, p)
				}
			}
		}
		leafSlots[cacheKey] = slots
		return slots
	}
	for _, sw := range slices.Concat(leaves, spines) {
		if len(switchPorts(sw)) < 512 {
			return nil, fmt.Errorf("%s 的已发布配置缺少 512 个可用 Lane 位置 / %s lacks 512 qualified lane positions", sw.key, sw.key)
		}
	}
	switchPort := func(d device, slot, plane int) cm.CmdbPortTemplate {
		p := switchPorts(d)[slot]
		if sharing == 4 {
			return rubinNativePort(p, (plane-1)%sharing+1)
		}
		return p
	}
	links := make([]pair, 0, value(sizing.PlannedAccessLanes)+sizing.LeafCount*sharing*sizing.UplinksPerLeaf)
	add := func(a, b device, ap, bp cm.CmdbPortTemplate, plane, rail int) {
		links = append(links, pair{a: a.key, b: b.key, pa: ap.Name, pb: bp.Name, ap: ap, bp: bp,
			plane: "compute", technology: "ethernet", purpose: "roce", group: group,
			planningPlane: strconv.Itoa(plane), rail: strconv.Itoa(rail), linkRateBPS: rubinLaneRate,
			referenceOnly: true})
	}
	for rackIndex, rack := range racks {
		members := trays[rack.key]
		if len(members) != rubinTraysPerRack {
			return nil, fmt.Errorf("%s 缺少 18 个计算托盘 / %s lacks its 18 compute trays", rack.key, rack.key)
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
			nodeInSU := rackIndex%rubinRacksPerSU*rubinTraysPerRack + trayIndex
			for plane := 1; plane <= sizing.Planes; plane++ {
				for rail := 1; rail <= sizing.Rails; rail++ {
					hostPort := traySlots[key][rubinNCPTrayLane(plane, rail).templatePath()]
					if !slices.Contains(hostPort.SupportedSpeedBps, rubinLaneRate) {
						return nil, fmt.Errorf("%s 必须使用已发布的八平面 200G 托盘配置 / %s requires the published octal-plane 200G profile", tray.key, tray.key)
					}
					slot := (rackIndex/rubinRacksPerSU*sizing.Rails+rail-1)*chassisGroups + (plane-1)/sharing
					leaf := leaves[slot]
					add(tray, leaf, hostPort, switchPort(leaf, nodeInSU, plane), plane, rail)
				}
			}
		}
	}
	// Use the remaining half-radix for uplinks. Peer-major numbering
	// gives each spine the same load and keeps the start of the uplink bank aligned.
	perGroupSpines := sizing.SpineCount / chassisGroups
	lanesPerPeer := sizing.UplinksPerLeaf / perGroupSpines
	for leafIndex, leaf := range leaves {
		chassis := leafIndex % chassisGroups
		leafRank := leafIndex / chassisGroups
		for plane := chassis*sharing + 1; plane <= (chassis+1)*sharing; plane++ {
			for peer := 0; peer < perGroupSpines; peer++ {
				spine := spines[peer*chassisGroups+chassis]
				for lane := 0; lane < lanesPerPeer; lane++ {
					a := 256 + peer*lanesPerPeer + lane
					b := leafRank*lanesPerPeer + lane
					add(leaf, spine, switchPort(leaf, a, plane), switchPort(spine, b, plane), plane, leafRank%sizing.Rails+1)
				}
			}
		}
	}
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
