package planning

import (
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
	recipes := matchComputeRecipes(p, in.DeviceGroups, models)
	groups := map[string]int{}
	for i, g := range in.DeviceGroups {
		groups[g.GroupKey] = i
		if len(value(g.PortModes)) == 0 && g.ModelRevisionId != nil {
			model := models[*g.ModelRevisionId]
			if modes := selectedStorageSwitchModes(g, model, storage[value(g.NetworkGroup)].Intent); len(modes) > 0 {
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
		if g.ModelRevisionId == nil || len(value(g.PortModes)) > 0 {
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
		for _, mode := range selection.PortModes {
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
	for _, g := range in.DeviceGroups {
		if g.ModelRevisionId == nil || !usesGPUFabric(g.AssetType, hostPlanningRole(g)) {
			continue
		}
		key := value(g.NetworkGroup)
		if rates[key] == nil {
			rates[key] = map[int]bool{}
		}
		m, _ := planningModel(g, models[*g.ModelRevisionId])
		for _, p := range demandSlots(g, m, models, "compute") {
			for _, rate := range p.SupportedSpeedBps {
				if rate > 0 {
					rates[key][rate] = true
				}
			}
		}
	}
	for i, g := range in.DeviceGroups {
		if g.AssetType != "switch" || g.ModelRevisionId == nil || len(value(g.PortModes)) > 0 || g.Purpose == "oob" || g.Purpose == "management" || g.Purpose == "storage" || value(g.Role) == "oob_switch" || value(g.Role) == "storage_switch" || value(g.Role) == ManagementSwitchRole {
			continue
		}
		modes := compatibleSwitchModes(models[*g.ModelRevisionId], rates[value(g.NetworkGroup)])
		if len(modes) > 0 {
			in.DeviceGroups[i].PortModes = &modes
		}
	}
	return in
}

// A chosen link rate can select a unique breakout documented for the exact
// storage switch revision. The operator's explicit port modes take priority.
func selectedStorageSwitchModes(g c.KickoffInteractiveDeviceGroup, model cm.CmdbModelRevision, intent *c.StorageNetworkIntent) []c.KickoffPlanningPortMode {
	if intent == nil || g.AssetType != "switch" || switchGroupRole(g) != "storage_switch" {
		return nil
	}
	return compatibleSwitchModes(model, map[int]bool{intent.LinkGbps * 1_000_000_000: true})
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
