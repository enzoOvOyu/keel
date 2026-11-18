package planning

import (
	"slices"
	"strconv"
	"strings"

	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

const OOBUplinkRole = "oob_aggregation"

func planeLabel(plane int) string {
	if plane == 0 {
		return "A"
	}
	return "B"
}

func connectOOBUplinks(rule *skill.WiringProfile, group string, access, aggregation []device, add func(device, device, cm.CmdbPortTemplate, cm.CmdbPortTemplate) bool) []c.KickoffPlanningIssue {
	if len(aggregation) == 0 {
		return []c.KickoffPlanningIssue{issue("network", "OOB_AGGREGATION_MISSING", group, "已保留管理口接入；请在带外管理设备组指定管理汇聚交换机 / Access links retained; select OOB aggregation switches", len(access)*rule.OOBUplinks)}
	}
	available := func(d device) []cm.CmdbPortTemplate {
		var ports []cm.CmdbPortTemplate
		for _, p := range Slots(d.model, "all") {
			if !isManagementPath(strings.ToLower(p.TemplatePath)) && slices.Contains(p.SupportedSpeedBps, rule.OOBRateBps) {
				ports = append(ports, p)
			}
		}
		return ports
	}
	ports := make(map[string][]cm.CmdbPortTemplate, len(aggregation))
	for _, core := range aggregation {
		ports[core.key] = available(core)
	}
	var issues []c.KickoffPlanningIssue
	for _, leaf := range access {
		peers := map[string]bool{}
		count := 0
		for _, a := range available(leaf) {
			for _, b := range aggregation {
				if peers[b.key] {
					continue
				}
				linked := false
				for _, bp := range ports[b.key] {
					if commonSpeed(a, bp) == rule.OOBRateBps && add(leaf, b, a, bp) {
						peers[b.key] = true
						linked = true
						count++
						break
					}
				}
				if linked {
					break
				}
			}
			if count == rule.OOBUplinks {
				break
			}
		}
		if count < rule.OOBUplinks {
			issues = append(issues, issue("network", "OOB_UPLINK_CAPACITY_GAP", leaf.key, "带外汇聚缺少独立的 100G 端口；已保留可生成上联 / Independent 100G OOB uplink capacity is incomplete", rule.OOBUplinks-count))
		}
	}
	return issues
}

type railAssignment struct {
	group, plane int
	label        string
}

// Rail identity comes from reviewed template paths, independent of list order,
// unselected cages and the resulting number of channels.
func referenceRail(rule *skill.WiringProfile, port cm.CmdbPortTemplate) (railAssignment, bool) {
	parent, mode, split := strings.Cut(port.TemplatePath, planningModePath)
	if !split || speed(port) != rule.LaneRateBps || len(value(port.BreakoutModes)) != 1 || value(port.BreakoutModes)[0].ChildCount != 2 {
		return railAssignment{}, false
	}
	_, lane, _ := strings.Cut(mode, "/")
	if lane != "1" && lane != "2" {
		return railAssignment{}, false
	}
	for i, path := range rule.RailPortPaths {
		if path != parent {
			continue
		}
		for group, rails := range rule.RailGroups {
			for _, rail := range rails {
				if rail == i+1 {
					plane, _ := strconv.Atoi(lane)
					return railAssignment{group: group, plane: plane - 1, label: strconv.Itoa(rail)}, true
				}
			}
		}
	}
	return railAssignment{}, false
}

func referenceServerModes(rule *skill.WiringProfile, g c.KickoffInteractiveDeviceGroup, model cm.CmdbModelRevision) []c.KickoffPlanningPortMode {
	if rule == nil || g.AssetType != "server" || string(value(g.Platform)) != rule.Platform {
		return nil
	}
	var result []c.KickoffPlanningPortMode
	for _, path := range rule.RailPortPaths {
		for _, port := range value(model.PortTemplates) {
			if port.TemplatePath != path {
				continue
			}
			modes := []cm.CmdbBreakoutMode{}
			for _, mode := range value(port.BreakoutModes) {
				if mode.ChildCount == 2 && mode.ChildSpeedBps == rule.LaneRateBps {
					modes = append(modes, mode)
				}
			}
			if len(modes) == 1 {
				result = append(result, c.KickoffPlanningPortMode{TemplatePath: path, ModeName: modes[0].ModeName})
			}
		}
	}
	return result
}
