package planning

import (
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
	"slices"
)

func infiniBandManagementPorts(model cm.CmdbModelRevision) []cm.CmdbPortTemplate {
	return slices.DeleteFunc(Slots(model, "all"), func(port cm.CmdbPortTemplate) bool {
		return port.PortKind != "infiniband"
	})
}

// 管理设备先占同一 IB 组的 Leaf 接入口。后续计算及上联共享这份端口占用记录。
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
	nextLeaf := 0
	for _, manager := range managers {
		peers := map[string]bool{}
		ports := infiniBandManagementPorts(manager.model)
		required := len(ports)
		for _, port := range ports {
			for offset := range leaves {
				index := (nextLeaf + offset) % len(leaves)
				leaf := leaves[index]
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
					nextLeaf = (index + 1) % len(leaves)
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
