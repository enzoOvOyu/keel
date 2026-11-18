package planning

import (
	"fmt"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

func switchRolePending(group c.KickoffInteractiveDeviceGroup) bool {
	role := value(group.Role)
	return group.AssetType == "switch" && (role == "" || role == "unassigned")
}

func switchRolePendingMessage(quantity int, language string) string {
	if language == "en" {
		return fmt.Sprintf("%d switches remain outside this plan without roles. In Device Demand, adjust this group's quantity or split it and assign Leaf or Spine.", quantity)
	}
	return fmt.Sprintf("%d 台交换机未分配角色，未纳入本次方案。请在设备需求中调整该组数量，或拆分设备组并指定 Leaf / Spine。", quantity)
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
			role := networkRole(value(group.Role))
			if role == "" || role == "unassigned" {
				switch group.Purpose {
				case "management", "oob":
					role = "oob_switch"
				case "storage":
					role = "storage_switch"
				}
			}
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
	input, modeIssues := ApplyProposalModes(in, proposal, models)
	for _, item := range modeIssues {
		checks = append(checks, item.Message)
	}
	sized := AssignSwitches(input, proposal, models)
	original := map[string]bool{}
	for _, group := range in.DeviceGroups {
		original[group.GroupKey] = true
	}
	for _, group := range sized.DeviceGroups {
		if switchRolePending(group) && in.ComputePattern != nil {
			checks = append(checks, group.GroupKey+" · "+switchRolePendingMessage(group.Quantity, language))
			continue
		}
		if original[group.GroupKey] || !strings.Contains(group.GroupKey, "recommended-") {
			continue
		}
		role := map[string]string{
			"leaf": "Leaf", "spine": "Spine",
			"oob_switch":     local("带外管理交换机", "OOB switch"),
			"storage_switch": local("存储交换机", "Storage switch"),
		}[value(group.Role)]
		scope := value(group.NetworkGroup)
		if scope != "" {
			role = scope + " · " + role
		}
		current := currentRoleCount(in.DeviceGroups, group)
		checks = append(checks, fmt.Sprintf(local("%s：当前 %d 台，建议 %d 台。", "%s: %d entered, %d recommended."), role, current, current+group.Quantity))
	}
	if len(checks) == networkStart {
		checks = append(checks, local("已核对设备数量，现有容量估算未发现数量缺口。", "The capacity estimate found no quantity shortfall."))
	}
	return checks
}

func currentRoleCount(groups []c.KickoffInteractiveDeviceGroup, target c.KickoffInteractiveDeviceGroup) int {
	count := 0
	for _, group := range groups {
		if group.AssetType == "switch" && value(group.NetworkGroup) == value(target.NetworkGroup) && networkRole(value(group.Role)) == value(target.Role) {
			count += group.Quantity
		}
	}
	return count
}
