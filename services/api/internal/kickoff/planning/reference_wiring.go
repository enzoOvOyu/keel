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

func referenceForGroups(p c.KickoffEngineeringProposal, groups []c.KickoffInteractiveDeviceGroup) (*skill.WiringProfile, bool) {
	var selected *skill.WiringProfile
	unmatchedPlatform := false
	for _, g := range groups {
		if g.AssetType != "server" || g.Purpose == "storage" || g.Purpose == "management" {
			continue
		}
		platform := string(value(g.Platform))
		rule := skill.ReferenceWiring(p, platform)
		switch {
		case rule == nil:
			unmatchedPlatform = unmatchedPlatform || platform != ""
		case selected != nil && selected != rule:
			return nil, true
		default:
			selected = rule
		}
	}
	return selected, selected != nil && unmatchedPlatform
}

func referenceSwitchPorts(rule *skill.WiringProfile, model cm.CmdbModelRevision, ports []cm.CmdbPortTemplate) []cm.CmdbPortTemplate {
	var eligible []cm.CmdbPortTemplate
	for _, port := range ports {
		if speed(port) != rule.LaneRateBps {
			continue
		}
		if rule.SwitchASIC != "" {
			kind := "ethernet"
			if rule.SUSize > 0 {
				kind = "infiniband"
			}
			infra := value(model.Specification.Infrastructure)
			knownASIC := strings.HasPrefix(strings.ToLower(value(infra.SwitchAsic)), strings.ToLower(rule.SwitchASIC))
			if port.PortKind != kind && (port.PortKind != "physical" || !knownASIC) {
				continue
			}
		}
		eligible = append(eligible, port)
	}
	return eligible
}

type switchCapacityGroup struct {
	key      string
	count    int
	capacity int64
}

// A full round adds one unit to each cohort without changing how later
// groups are distributed. Only the possible partial final round needs trying.
func additionalSwitches(demand []int64, minimum int, fleet []switchCapacityGroup, key string, unit int64) int {
	groups := append([]switchCapacityGroup(nil), fleet...)
	groups = append(groups, switchCapacityGroup{key: key, capacity: unit})
	slices.SortStableFunc(groups, func(a, b switchCapacityGroup) int { return strings.Compare(a.key, b.key) })
	width := len(demand)
	best := int(^uint(0) >> 1)
	for remainder := 0; remainder < width && remainder < best; remainder++ {
		left := slices.Clone(demand)
		count := 0
		for _, g := range groups {
			n := g.count
			if n == 0 && g.key == key {
				n = remainder
			}
			for i := range left {
				offset := (i - count%width + width) % width
				covered := (n + width - 1 - offset) / width
				left[i] -= int64(covered) * g.capacity
			}
			count += n
		}
		rounds := max(0, (minimum-count+width-1)/width)
		for _, gap := range left {
			if gap > 0 {
				rounds = max(rounds, int((gap-1)/unit+1))
			}
		}
		best = min(best, remainder+width*rounds)
	}
	return best
}

func planeLabel(plane int) string {
	if plane == 0 {
		return "A"
	}
	return "B"
}

func connectOOBUplinks(rule *skill.WiringProfile, access, aggregation []device, add func(device, device, cm.CmdbPortTemplate, cm.CmdbPortTemplate) bool) []c.KickoffPlanningIssue {
	// The existing input selects aggregation devices, but has no dedicated OOB
	// redundancy requirement. One supported uplink fulfills that explicit intent.
	const requiredUplinks = 1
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
		if count < requiredUplinks {
			issues = append(issues, issue("network", "OOB_UPLINK_CAPACITY_GAP", leaf.key, "带外汇聚缺少独立的 100G 端口；已保留可生成上联 / Independent 100G OOB uplink capacity is incomplete", requiredUplinks-count))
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
func referenceRail(rule *skill.WiringProfile, port cm.CmdbPortTemplate, dual bool) (railAssignment, bool) {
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
		channel, _ := strconv.Atoi(lane)
		railNumber, plane := i+1, 0
		if len(rule.PortRails) > 0 {
			railNumber = rule.PortRails[i][channel-1]
			if dual {
				// Two disjoint sets of four GPU channels in an explicitly selected dual plane.
				plane = (railNumber - 1) / 4
			}
		} else if dual {
			plane = channel - 1
		}
		for group, rails := range rule.RailGroups {
			for _, rail := range rails {
				if rail == railNumber {
					return railAssignment{group: group, plane: plane, label: strconv.Itoa(rail)}, true
				}
			}
		}
	}
	return railAssignment{}, false
}

func referenceServerModes(rule *skill.WiringProfile, g c.KickoffInteractiveDeviceGroup, model cm.CmdbModelRevision) []c.KickoffPlanningPortMode {
	if rule == nil || g.AssetType != "server" || !rule.Supports(string(value(g.Platform))) || g.Purpose == "management" || g.Purpose == "storage" {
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
