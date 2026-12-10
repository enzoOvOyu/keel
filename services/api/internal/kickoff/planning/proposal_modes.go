package planning

import (
	"slices"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

// AI只选目录中的模式；用户明确输入优先，候选不能修改型号或实际端口事实。
func ApplyProposalModes(in c.KickoffInteractiveInput, p c.KickoffEngineeringProposal, models map[uuid.UUID]cm.CmdbModelRevision) (c.KickoffInteractiveInput, []c.KickoffPlanningIssue) {
	in.DeviceGroups = append([]c.KickoffInteractiveDeviceGroup{}, in.DeviceGroups...)
	issues := []c.KickoffPlanningIssue{}
	p = ApplyNetworkIntent(in, p)
	storage := storagePlans(in.SiteConstraints)
	storageDemands := storageFrontDemands(in.DeviceGroups, models, storage)
	recipes := matchComputeRecipes(p, in.DeviceGroups, models, in.SiteConstraints)
	groups := map[string]int{}
	scheduled := scheduledComputeGroups(in)
	for i, g := range in.DeviceGroups {
		groups[g.GroupKey] = i
		if scheduledComputeDevice(g, scheduled) {
			continue
		}
		if len(value(g.PortModes)) == 0 && g.ModelRevisionId != nil {
			model := models[*g.ModelRevisionId]
			if modes := selectedStorageSwitchModes(g, model, storage[value(g.NetworkGroup)].Intent, storageDemands[value(g.NetworkGroup)]); len(modes) > 0 {
				in.DeviceGroups[i].PortModes = &modes
				continue
			}
			rule := skill.ReferenceWiringForModel(scopeComputeProposal(p, recipes[value(g.NetworkGroup)]), string(value(g.Platform)), model.ModelId)
			if modes := referenceServerModes(rule, g, model); len(modes) > 0 {
				in.DeviceGroups[i].PortModes = &modes
			}
		}
	}
	for _, selection := range value(p.GroupPortModes) {
		i, ok := groups[selection.GroupKey]
		if !ok {
			issues = append(issues, issue("network", "PORT_MODE_GROUP_UNKNOWN", selection.GroupKey, "候选设备组不存在，未应用 / Candidate group not found", 1))
			continue
		}
		g := in.DeviceGroups[i]
		if g.ModelRevisionId == nil || len(value(g.PortModes)) > 0 || scheduledComputeDevice(g, scheduled) {
			continue
		}
		role := switchGroupRole(g)
		if (role == "storage_switch" || role == "storage_backend_switch") && storage[value(g.NetworkGroup)].Intent != nil {
			continue
		}
		allowed := map[string]map[string]bool{}
		for _, port := range value(models[*g.ModelRevisionId].PortTemplates) {
			allowed[port.TemplatePath] = map[string]bool{}
			for _, mode := range value(port.BreakoutModes) {
				if mode.ChildCount > 0 && mode.ChildSpeedBps > 0 {
					allowed[port.TemplatePath][mode.ModeName] = true
				}
			}
		}
		modes := []c.KickoffPlanningPortMode{}
		seen := map[string]bool{}
		rule := skill.ReferenceWiringForModel(scopeComputeProposal(p, recipes[value(g.NetworkGroup)]), string(value(g.Platform)), models[*g.ModelRevisionId].ModelId)
		for _, mode := range selection.PortModes {
			if rule != nil && rule.NativeRailPorts && slices.Contains(rule.RailPortPaths, mode.TemplatePath) {
				continue
			}
			if !allowed[mode.TemplatePath][mode.ModeName] || seen[mode.TemplatePath] {
				issues = append(issues, issue("network", "PORT_MODE_NOT_IN_MODEL", g.GroupKey+"/"+mode.TemplatePath, "架构候选模式不在精确型号中，未应用 / Candidate mode absent from exact revision", 1))
				continue
			}
			seen[mode.TemplatePath] = true
			modes = append(modes, c.KickoffPlanningPortMode{TemplatePath: mode.TemplatePath, ModeName: mode.ModeName})
		}
		if len(modes) > 0 {
			in.DeviceGroups[i].PortModes = &modes
		}
	}
	in = completeSwitchModes(in, models)
	return in, issues
}

// 未被人工或AI指定的交换机组，可从精确型号中选择唯一匹配端点速率的模式。
// 这是约束选型，不创造模式；多个兼容选项不擅自取第一个。
func completeSwitchModes(in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision) c.KickoffInteractiveInput {
	rates := map[string]map[int]bool{}
	managementRates := map[string]map[int]bool{}
	modesByGroup := siteStorageModes(in.SiteConstraints)
	scheduled := scheduledComputeGroups(in)
	for _, g := range in.DeviceGroups {
		if g.ModelRevisionId == nil || !usesGPUFabric(g.AssetType, hostPlanningRole(g)) {
			continue
		}
		key := value(g.NetworkGroup)
		if rates[key] == nil {
			rates[key] = map[int]bool{}
		}
		m, _ := planningModel(g, models[*g.ModelRevisionId])
		if g.AssetType == "rack_scale_system" {
			if managementRates[key] == nil {
				managementRates[key] = map[int]bool{}
			}
			for _, member := range value(m.AssemblyTemplates) {
				if member.AssetType != "compute_tray" {
					continue
				}
				d := device{referenceModelID: m.ModelId, kind: "compute_tray", model: assemblyMemberModel(m, member, models), groupInput: g}
				for _, port := range trayAccessSlots(d, "management", modesByGroup[key]) {
					for _, rate := range port.SupportedSpeedBps {
						managementRates[key][rate] = true
					}
				}
			}
		}
		for _, p := range demandSlots(g, m, models, "compute") {
			for _, rate := range p.SupportedSpeedBps {
				if rate > 0 {
					rates[key][rate] = true
				}
			}
		}
	}
	for i, g := range in.DeviceGroups {
		if g.AssetType != "switch" || g.ModelRevisionId == nil || len(value(g.PortModes)) > 0 || scheduledComputeDevice(g, scheduled) {
			continue
		}
		switch switchGroupRole(g) {
		case ManagementSwitchRole:
			if modes := compatibleSwitchModes(models[*g.ModelRevisionId], managementRates[value(g.NetworkGroup)]); len(modes) > 0 {
				in.DeviceGroups[i].PortModes = &modes
			}
			continue
		case OOBUplinkRole:
			if modes := oobAggregationModes(in, g, models); len(modes) > 0 {
				in.DeviceGroups[i].PortModes = &modes
			}
			continue
		case "oob_switch", "storage_switch", "storage_backend_switch":
			continue
		}
		modes := compatibleSwitchModes(models[*g.ModelRevisionId], rates[value(g.NetworkGroup)])
		if len(modes) > 0 {
			in.DeviceGroups[i].PortModes = &modes
		}
	}
	return in
}

// 从本组接入交换机的实际出口定速，只拆分承载这些上联需要的笼口。
func oobAggregationModes(in c.KickoffInteractiveInput, core c.KickoffInteractiveDeviceGroup, models map[uuid.UUID]cm.CmdbModelRevision) []c.KickoffPlanningPortMode {
	need := map[int]int{}
	for _, access := range in.DeviceGroups {
		if access.AssetType != "switch" || value(access.NetworkGroup) != value(core.NetworkGroup) || switchGroupRole(access) != "oob_switch" {
			continue
		}
		rate := 0
		for _, p := range oobUplinkSlots(models[value(access.ModelRevisionId)], false) {
			rate = max(rate, speed(p))
		}
		if rate > 0 {
			need[rate] += access.Quantity
		}
	}
	model := models[value(core.ModelRevisionId)]
	var result []c.KickoffPlanningPortMode
	claimed := map[string]bool{}
	for _, p := range oobUplinkSlots(model, false) {
		if claimed[p.TemplatePath] {
			continue
		}
		var choices []cm.CmdbBreakoutMode
		for _, m := range value(p.BreakoutModes) {
			if need[m.ChildSpeedBps] > 0 && m.ChildCount > 1 && !slices.ContainsFunc(m.RequiresDisabledTemplatePaths, func(path string) bool { return claimed[path] }) {
				choices = append(choices, m)
			}
		}
		if len(choices) != 1 {
			continue
		}
		m := choices[0]
		result = append(result, c.KickoffPlanningPortMode{TemplatePath: p.TemplatePath, ModeName: m.ModeName})
		claimed[p.TemplatePath] = true
		for _, path := range m.RequiresDisabledTemplatePaths {
			claimed[path] = true
		}
		// OOB access switches may occupy separate racks; allow one independent trunk per access switch.
		need[m.ChildSpeedBps]--
	}
	return result
}

// A chosen link rate can select a unique breakout documented for the exact
// storage switch revision. The operator's explicit port modes take priority.
func selectedStorageSwitchModes(g c.KickoffInteractiveDeviceGroup, model cm.CmdbModelRevision, intent *c.StorageNetworkIntent, demand map[int]int) []c.KickoffPlanningPortMode {
	if intent == nil || g.AssetType != "switch" {
		return nil
	}
	switch switchGroupRole(g) {
	case "storage_switch":
		appliance, host := intent.LinkGbps*1_000_000_000, storageSideRate(intent, false)*1_000_000_000
		if appliance == host {
			return compatibleSwitchModes(model, map[int]bool{host: true})
		}
		// Claim native-only rates before assigning breakouts to physical cages.
		// Each cage belongs to one rate and retains its original mode when unused.
		ports := planningSwitchSlots(model, "storage")
		modes := map[int]map[string]cm.CmdbBreakoutMode{appliance: {}, host: {}}
		for _, port := range ports {
			for _, rate := range []int{appliance, host} {
				var unique cm.CmdbBreakoutMode
				for _, mode := range value(port.BreakoutModes) {
					if mode.ChildCount > 1 && mode.ChildSpeedBps == rate {
						if unique.ChildCount > 0 {
							unique = cm.CmdbBreakoutMode{}
							break
						}
						unique = mode
					}
				}
				if unique.ChildCount > 0 {
					modes[rate][port.TemplatePath] = unique
				}
			}
		}
		rates := []int{appliance, host}
		if len(modes[host]) < len(modes[appliance]) {
			rates[0], rates[1] = rates[1], rates[0]
		}
		claimed := map[string]bool{}
		var selected []c.KickoffPlanningPortMode
		for _, rate := range rates {
			needed := demand[rate]
			for _, port := range ports {
				if needed <= 0 {
					break
				}
				mode, ok := modes[rate][port.TemplatePath]
				if ok && !claimed[port.TemplatePath] && !slices.ContainsFunc(mode.RequiresDisabledTemplatePaths, func(path string) bool { return claimed[path] }) {
					claimed[port.TemplatePath] = true
					for _, path := range mode.RequiresDisabledTemplatePaths {
						claimed[path] = true
					}
					selected = append(selected, c.KickoffPlanningPortMode{TemplatePath: port.TemplatePath, ModeName: mode.ModeName})
					needed -= mode.ChildCount
				}
			}
			for _, port := range ports {
				if needed <= 0 {
					break
				}
				if !claimed[port.TemplatePath] && slices.Contains(port.SupportedSpeedBps, rate) {
					claimed[port.TemplatePath] = true
					needed--
				}
			}
		}
		return selected
	case "storage_backend_switch":
		if intent.BackendLinkGbps != nil {
			return compatibleSwitchModes(model, map[int]bool{*intent.BackendLinkGbps * 1_000_000_000: true})
		}
	}
	return nil
}

func storageFrontDemands(groups []c.KickoffInteractiveDeviceGroup, models map[uuid.UUID]cm.CmdbModelRevision, plans map[string]c.KickoffSiteStorageGroup) map[string]map[int]int {
	totals := map[string]map[int]int{}
	switches := map[string]int{}
	for _, group := range groups {
		key := value(group.NetworkGroup)
		intent := plans[key].Intent
		if intent == nil || intent.HostLinkGbps == nil || *intent.HostLinkGbps == intent.LinkGbps {
			continue
		}
		if group.AssetType == "switch" {
			if switchGroupRole(group) == "storage_switch" {
				switches[key] += group.Quantity
			}
			continue
		}
		model, _ := planningModel(group, models[value(group.ModelRevisionId)])
		device := device{kind: group.AssetType, role: hostPlanningRole(group), model: model, groupInput: group}
		appliance := storageAppliance(device)
		rate := storageSideRate(intent, appliance) * 1_000_000_000
		count := storageFrontLinkDemand(group, model, models, plans[key], rate)
		if totals[key] == nil {
			totals[key] = map[int]int{}
		}
		totals[key][rate] += count * group.Quantity
	}
	for key, demands := range totals {
		if n := switches[key]; n > 0 {
			for rate, count := range demands {
				demands[rate] = (count + n - 1) / n
			}
		}
	}
	return totals
}

// NVL72 的最小链路数属于每个计算托盘。按成员计算后再乘柜数，
// 使交换机拆分模式与最终逐托盘布线使用同一份需求。
func storageFrontLinkDemand(group c.KickoffInteractiveDeviceGroup, model cm.CmdbModelRevision, models map[uuid.UUID]cm.CmdbModelRevision, plan c.KickoffSiteStorageGroup, rate int) int {
	count := func(d device, ports []cm.CmdbPortTemplate) int {
		if !dedicatedStorageTarget(d, ports) {
			return 0
		}
		compatible := 0
		for _, port := range ports {
			if rate == 0 || slices.Contains(port.SupportedSpeedBps, rate) {
				compatible++
			}
		}
		return min(compatible, dedicatedStorageLinkDemand(d, plan, ports))
	}
	if group.AssetType != "rack_scale_system" {
		d := device{kind: group.AssetType, role: hostPlanningRole(group), model: model, groupInput: group}
		return count(d, demandSlots(group, model, models, "storage"))
	}
	total := 0
	for _, member := range value(model.AssemblyTemplates) {
		if !templateAllowsPurpose(member, "storage") {
			continue
		}
		memberModel := assemblyMemberModel(model, member, models)
		memberInput := group
		memberInput.StorageBondPorts = memberStorageBondPorts(group, member)
		d := device{referenceModelID: model.ModelId, kind: string(member.AssetType), model: memberModel, groupInput: memberInput}
		ports := trayAccessSlots(d, "storage", string(plan.Mode))
		total += member.Quantity * count(d, ports)
	}
	return total
}

func compatibleSwitchModes(model cm.CmdbModelRevision, rates map[int]bool) []c.KickoffPlanningPortMode {
	modes := []c.KickoffPlanningPortMode{}
	for _, port := range value(model.PortTemplates) {
		if isManagementPath(port.TemplatePath) {
			continue
		}
		compatible := []cm.CmdbBreakoutMode{}
		for _, mode := range value(port.BreakoutModes) {
			if mode.ChildCount > 1 && rates[mode.ChildSpeedBps] {
				compatible = append(compatible, mode)
			}
		}
		if len(compatible) == 1 {
			modes = append(modes, c.KickoffPlanningPortMode{TemplatePath: port.TemplatePath, ModeName: compatible[0].ModeName})
		}
	}
	return modes
}
