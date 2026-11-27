package planning

import (
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

// 管理设备使用同一 IB 组的剩余 Leaf 端口，不占用已经承诺给计算或上联的端口。
func connectInfiniBandManagers(
	group string, managers, leaves []device, switchPorts map[string][]cm.CmdbPortTemplate,
	connect func(device, device, cm.CmdbPortTemplate, cm.CmdbPortTemplate) bool,
) []c.KickoffPlanningIssue {
	if len(managers) == 0 {
		finding := issue("network", "REFERENCE_IB_UFM_UNPLANNED", group,
			"请在设备需求中为此网络组选定 UFM 管理设备 / Select a UFM appliance for this network group", 1)
		finding.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: &group, Plane: ptr("compute")}
		return []c.KickoffPlanningIssue{finding}
	}
	var findings []c.KickoffPlanningIssue
	for _, manager := range managers {
		peers := map[string]bool{}
		required := 0
		for _, port := range Slots(manager.model, "all") {
			if port.PortKind != "infiniband" {
				continue
			}
			required++
			for _, leaf := range leaves {
				if peers[leaf.key] {
					continue
				}
				for _, target := range switchPorts[leaf.key] {
					if connect(manager, leaf, port, target) {
						peers[leaf.key] = true
						break
					}
				}
				if peers[leaf.key] {
					break
				}
			}
		}
		if required == 0 || len(peers) < required {
			finding := issue("network", "REFERENCE_IB_UFM_UNPLANNED", manager.key,
				"核对 UFM 的 IB 端口及 Leaf 可用接入口 / Check UFM InfiniBand ports and available Leaf access", max(1, required-len(peers)))
			finding.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: &group, Plane: ptr("compute"),
				GroupKeys: ptr([]string{manager.group}), Required: &required, Available: ptr(len(peers))}
			findings = append(findings, finding)
		}
	}
	return findings
}
