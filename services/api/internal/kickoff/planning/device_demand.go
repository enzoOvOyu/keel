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

func switchRolePending(group c.KickoffInteractiveDeviceGroup) bool {
	role := value(group.Role)
	return group.AssetType == "switch" && (role == "" || role == "unassigned")
}

func switchRolePendingMessage(quantity int, language string) string {
	if language == "en" {
		return fmt.Sprintf("%d switches have no assigned role and remain outside compute wiring. In Device Demand, adjust this group's quantity or split it and assign Leaf or Spine.", quantity)
	}
	return fmt.Sprintf("%d 台交换机未分配角色，保留为设备，暂不分配计算网端接。请在设备需求中调整该组数量，或拆分设备组并指定 Leaf / Spine。", quantity)
}

// CheckDeviceDemand runs capacity sizing on a copy of the draft. Only the
// engineer's selected model revisions are eligible for numerical suggestions.
func CheckDeviceDemand(in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision, language string) []string {
	local := func(zh, en string) string {
		if language == "en" {
			return en
		}
		return zh
	}
	if len(in.DeviceGroups) == 0 {
		return []string{local("先添加设备并选择型号。", "Add devices and select their models first.")}
	}
	checks := checkDevicePower(in, models, local)
	networkStart := len(checks)
	unresolved, servers, switches := 0, 0, 0
	switchRoles := map[string]int{}
	for _, group := range in.DeviceGroups {
		if group.ModelRevisionId == nil || models[*group.ModelRevisionId].ModelRevisionId == uuid.Nil || group.Quantity <= 0 {
			unresolved++
		}
		switch group.AssetType {
		case "server", "rack_scale_system", "storage":
			servers += group.Quantity
		case "switch":
			switches += group.Quantity
			role := switchGroupRole(group)
			switchRoles[role] += group.Quantity
		}
	}
	if unresolved > 0 {
		checks = append(checks, fmt.Sprintf(local("%d 个设备组需要确认已发布型号或数量。", "%d device groups need a published model or valid quantity."), unresolved))
	}
	if servers == 0 {
		checks = append(checks, local("尚无服务器或整柜系统，无法核算接入需求。", "Add servers or rack-scale systems to size network access."))
	}
	if switches == 0 {
		checks = append(checks, local("尚未填写交换机。请按网络用途从型号库选择交换机，再核算数量。", "No switches entered. Select catalog models for the required network planes to size quantities."))
	}
	if in.ComputePattern == nil {
		checks = append(checks, local("尚未明确计算网络架构，Leaf 和 Spine 数量需在选择架构后核算。", "Select a compute network pattern to size Leaf and Spine."))
	}
	if unresolved > 0 || servers == 0 || switches == 0 {
		return checks
	}
	autoSwitches := switchRoles[""] + switchRoles["unassigned"]
	if in.ComputePattern != nil && autoSwitches == 0 && switchRoles["leaf"] == 0 {
		checks = append(checks, local("计算网缺少明确的 Leaf 型号与数量。", "Select a Leaf model and quantity for the compute network."))
	} else if in.ComputePattern != nil && autoSwitches == 0 && switchRoles["spine"] == 0 &&
		(string(*in.ComputePattern) != "ethernet-dual-plane" || switchRoles["leaf"] > 2) {
		checks = append(checks, local("当前计算网络架构需要核查 Spine，请选择型号与数量。", "Select a Spine model and quantity to check uplink capacity for this pattern."))
	}
	if value(in.IncludeOob) && switchRoles["oob_switch"] == 0 {
		checks = append(checks, local("带外管理网络尚缺交换机型号与数量。", "Select an OOB switch model and quantity."))
	}
	if value(in.IncludeStorage) && switchRoles["storage_switch"] == 0 {
		checks = append(checks, local("存储网络尚缺交换机型号与数量。", "Select a storage switch model and quantity."))
	}
	proposal := ApplyNetworkIntent(in, c.KickoffEngineeringProposal{})
	var references []string
	if in.ComputePattern != nil {
		for _, g := range in.DeviceGroups {
			if candidate := skill.PreferredReference(string(value(g.Platform)), models[value(g.ModelRevisionId)].ModelId); candidate != "" && !slices.Contains(references, candidate) {
				references = append(references, candidate)
			}
		}
	}
	if len(references) > 0 {
		proposal.ReferenceId = references[0]
		proposal.ReferenceIds = &references
	}
	input, modeIssues := ApplyProposalModes(in, proposal, models)
	for _, item := range modeIssues {
		checks = append(checks, item.Message)
	}
	sized, suggestions := SizeSwitches(input, proposal, models)
	for _, group := range sized.DeviceGroups {
		if switchRolePending(group) && in.ComputePattern != nil {
			checks = append(checks, group.GroupKey+" · "+switchRolePendingMessage(group.Quantity, language))
		}
	}
	appendIssue := func(item c.KickoffPlanningIssue) {
		zh, en, ok := strings.Cut(item.Message, " / ")
		message := zh
		if language == "en" && ok {
			message = en
		}
		checks = append(checks, fmt.Sprintf("%s · %s (%d)", item.Subject, message, item.Count))
	}
	for _, item := range suggestions {
		appendIssue(item)
	}
	devices, _ := planningDevices(sized, models, Policy(sized))
	_, issues := network(devices, proposal)
	for _, item := range issues {
		if item.Code != "FAILURE_DOMAIN_UNEVALUATED" && item.Code != "REFERENCE_SCALE_ADAPTED" && item.Code != "REFERENCE_DUAL_PLANE_ADAPTED" {
			appendIssue(item)
		}
	}
	if len(checks) == networkStart {
		checks = append(checks, local("已核对设备数量，现有容量估算未发现数量缺口。", "The capacity estimate found no quantity shortfall."))
	}
	return checks
}
