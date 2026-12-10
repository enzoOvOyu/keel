package planning

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

const OOBUplinkRole = "oob_aggregation"

func referenceForGroups(p c.KickoffEngineeringProposal, groups []c.KickoffInteractiveDeviceGroup, models map[uuid.UUID]cm.CmdbModelRevision) (*skill.WiringProfile, bool) {
	var selected *skill.WiringProfile
	unmatchedPlatform := false
	for _, g := range groups {
		if (g.AssetType != "server" && g.AssetType != "rack_scale_system") || !usesGPUFabric(g.AssetType, hostPlanningRole(g)) {
			continue
		}
		platform := string(value(g.Platform))
		model := models[value(g.ModelRevisionId)]
		rule := skill.ReferenceWiringForModel(p, platform, model.ModelId)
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
	if rule.SwitchOPN != "" && str(Ext(model), "manufacturer_part_number") != rule.SwitchOPN {
		return nil
	}
	var eligible []cm.CmdbPortTemplate
	for _, port := range ports {
		if rule.FabricManagementPorts && strings.HasPrefix(strings.ToLower(port.TemplatePath), "fnm/") {
			continue
		}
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

func oobUplinkSlots(model cm.CmdbModelRevision, rackExternal bool) []cm.CmdbPortTemplate {
	var ports []cm.CmdbPortTemplate
	for _, p := range Slots(model, "all") {
		path := strings.ToLower(p.TemplatePath)
		rackUplink := rackExternal && strings.HasPrefix(path, "oob/") && speed(p) > 1_000_000_000
		if rackUplink || !isManagementPath(path) && (!isCopperAccess(p) || speed(p) > 1_000_000_000) {
			ports = append(ports, p)
		}
	}
	return ports
}

func connectOOBUplinks(rule *skill.WiringProfile, access, aggregation []device, add func(device, device, cm.CmdbPortTemplate, cm.CmdbPortTemplate) bool, minimumPeers int) []c.KickoffPlanningIssue {
	requiredUplinks := max(1, minimumPeers)
	rate, target := 0, requiredUplinks
	if rule != nil {
		rate, target = rule.OOBRateBps, max(requiredUplinks, rule.OOBUplinks)
	}
	available := func(d device) []cm.CmdbPortTemplate {
		ports := oobUplinkSlots(d.model, d.parent != "" && hasAssemblyPurpose(d.externalPurposes, "oob"))
		if rate > 0 {
			slices.SortStableFunc(ports, func(a, b cm.CmdbPortTemplate) int {
				if slices.Contains(a.SupportedSpeedBps, rate) == slices.Contains(b.SupportedSpeedBps, rate) {
					return 0
				}
				if slices.Contains(a.SupportedSpeedBps, rate) {
					return -1
				}
				return 1
			})
		}
		return ports
	}
	ports := make(map[string][]cm.CmdbPortTemplate, len(aggregation))
	for _, core := range aggregation {
		ports[core.key] = available(core)
		slices.SortStableFunc(ports[core.key], func(a, b cm.CmdbPortTemplate) int {
			if isPlannedChannel(a) == isPlannedChannel(b) {
				return 0
			}
			if isPlannedChannel(a) {
				return -1
			}
			return 1
		})
	}
	var issues []c.KickoffPlanningIssue
	trunkDestination := map[string]string{}
	for _, leaf := range access {
		limit, expected, uplinkRate := target, requiredUplinks, rate
		if leaf.parent != "" {
			expected = target
		}
		ncpToR := leaf.assemblyPath == ncpBF4ToR || leaf.assemblyPath == ncpHostToR
		if rule := leaf.assemblyWiring.MemberRule(leaf.assemblyPath, ""); rule != nil && rule.Peer == "@aggregation" {
			limit, expected, uplinkRate = max(requiredUplinks, rule.Count), max(requiredUplinks, rule.Count), int(rule.Rate)
			ncpToR = true
		} else if leaf.assemblyWiring == nil && ncpToR {
			limit, expected, uplinkRate = max(limit, 2), max(expected, 2), 100*bitsPerGb
		}
		peers := map[string]bool{}
		count := 0
		for _, a := range available(leaf) {
			for _, b := range aggregation {
				if peers[b.key] && (!ncpToR || requiredUplinks > 1) {
					continue
				}
				linked := false
				candidates := ports[b.key]
				dest := leaf.rack
				if dest == "" {
					dest = leaf.key
				}
				trunkRank := func(p cm.CmdbPortTemplate) int {
					if !isPlannedChannel(p) {
						return 2
					}
					switch trunkDestination[opticPhysicalKey(b.key, p)] {
					case dest:
						return 0
					case "":
						return 1
					default:
						return 3
					}
				}
				candidates = slices.Clone(candidates)
				slices.SortStableFunc(candidates, func(a, b cm.CmdbPortTemplate) int { return trunkRank(a) - trunkRank(b) })
				for _, bp := range candidates {
					if isCopperAccess(a) != isCopperAccess(bp) ||
						uplinkRate > 0 && (!slices.Contains(a.SupportedSpeedBps, uplinkRate) || !slices.Contains(bp.SupportedSpeedBps, uplinkRate)) {
						continue
					}
					if add(leaf, b, a, bp) {
						if isPlannedChannel(bp) {
							trunkDestination[opticPhysicalKey(b.key, bp)] = dest
						}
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
			if count >= limit {
				break
			}
		}
		if count < expected {
			groups := []string{leaf.group}
			for _, peer := range aggregation {
				if !slices.Contains(groups, peer.group) {
					groups = append(groups, peer.group)
				}
			}
			rateName := ""
			if uplinkRate > 0 {
				rateName = fmt.Sprintf(" %d Gbps", uplinkRate/bitsPerGb)
			}
			message := fmt.Sprintf("带外上联需要 %d 个对端，已接 %d 个。请核对接入和汇聚两端剩余的%s 兼容端口 / OOB uplinks have %d of %d peers. Review unused compatible%s ports on both the access and aggregation switches.", expected, count, rateName, count, expected, rateName)
			if ncpToR && requiredUplinks == 1 {
				message = fmt.Sprintf("带外 ToR 需要 %d 条 %d Gb/s 上联，已规划 %d 条 / Management ToR requires %d uplinks at %d Gb/s; %d planned", expected, uplinkRate/bitsPerGb, count, expected, uplinkRate/bitsPerGb, count)
			}
			i := issue("network", "OOB_UPLINK_CAPACITY_GAP", leaf.key, message, expected-count)
			i.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: leaf.groupInput.NetworkGroup, Plane: ptr("oob"),
				GroupKeys: &groups, ModelRevisionId: leaf.groupInput.ModelRevisionId, Required: ptr(expected), Available: ptr(count)}
			issues = append(issues, i)
		}
	}
	return issues
}

type railAssignment struct {
	group, plane, rail int
	label              string
}

// 小规模项目可在各自的平面内共享 Leaf，同时保留原端口的 Rail 标识。
func referenceLeafCohortCount(rule *skill.WiringProfile, nodes int, dual bool) int {
	if !dual {
		return len(rule.RailGroups)
	}
	if rule.ShareLeafBelowReferenceSize && len(rule.ReferenceSizes) > 0 && nodes < slices.Min(rule.ReferenceSizes) {
		return 2
	}
	return 2 * len(rule.RailGroups)
}

// A compact DGX B300 can stay within its two Leaf switches only when
// each plane's eight channels per node fit on its own selected switch.
func compactB300Direct(rule *skill.WiringProfile, nodes int, leafChannels []int) bool {
	if rule == nil || rule.ReferenceID != "dgx-b300-spectrum" || nodes <= 0 ||
		nodes >= dgxB300ReferenceNodes || len(leafChannels) == 0 {
		return false
	}
	for _, n := range leafChannels[:min(2, len(leafChannels))] {
		if n < nodes*len(rule.RailPortPaths) {
			return false
		}
	}
	return true
}

// A cohort owns one Leaf per Rail and plane. Its full uplink budget is
// reserved even when the final cohort is only partially populated.
type dualReferenceLayout struct {
	nodesPerCohort  int
	downlinks       int64
	minimumSpines   int
	usesLocalSpines bool
}

const dgxB300ReferenceNodes = 64

const dgxIBReferenceNodesWithUFM = 31

// 优先占用未满 SU 同一 Rail 的剩余口，避免挤占前面满组的 GPU 接入。
func ufmLeafStart(nodes, unitSize, rails int) int {
	if nodes > 0 && nodes%unitSize != 0 {
		return nodes / unitSize * rails
	}
	return 0
}

const gb200ReferenceRacks = 8

func referenceDualLayout(rule *skill.WiringProfile, nodes int) dualReferenceLayout {
	if rule == nil {
		return dualReferenceLayout{}
	}
	switch rule.ReferenceID {
	case "dgx-b300-spectrum":
		if nodes < dgxB300ReferenceNodes {
			return dualReferenceLayout{}
		}
		units := (nodes + dgxB300ReferenceNodes - 1) / dgxB300ReferenceNodes
		return dualReferenceLayout{nodesPerCohort: dgxB300ReferenceNodes, downlinks: dgxB300ReferenceNodes, minimumSpines: units * 8, usesLocalSpines: true}
	case "gb300-nvl72":
		for _, tier := range rule.SpineTiers {
			if tier.MaxNodes == 0 || nodes <= tier.MaxNodes {
				return dualReferenceLayout{
					nodesPerCohort: rule.NodesPerLeafCohort, downlinks: rule.DownlinksPerNode,
					minimumSpines: tier.Spines, usesLocalSpines: tier.Spines > 0,
				}
			}
		}
		// 超出公开档位后按实际 Leaf、Spine 和 Core 端口预算核算。
		return dualReferenceLayout{nodesPerCohort: rule.NodesPerLeafCohort, downlinks: rule.DownlinksPerNode, usesLocalSpines: true}
	}
	return dualReferenceLayout{}
}

// 每组 Leaf 最多服务两柜。奇数规模的最后一组按一柜的实际接入核算。
func (l dualReferenceLayout) leafDownlinks(rule *skill.WiringProfile, nodes, index int) int64 {
	if rule.ReferenceID != "gb300-nvl72" {
		return l.downlinks
	}
	cohort := index / (2 * len(rule.RailGroups))
	return int64(min(l.nodesPerCohort, nodes-cohort*l.nodesPerCohort)) * l.downlinks
}

func (l dualReferenceLayout) leafCount(rule *skill.WiringProfile, nodes int) int {
	return ((nodes + l.nodesPerCohort - 1) / l.nodesPerCohort) * 2 * len(rule.RailGroups)
}

func computeCohort(rule *skill.WiringProfile, port cm.CmdbPortTemplate, ordinal, rails, unit int, dual bool) (railAssignment, int, bool) {
	if rule == nil {
		return railAssignment{plane: ordinal % 2}, ordinal % rails, true
	}
	slot, ok := referenceRail(rule, port, dual)
	planes := 1
	if dual {
		planes = 2
	}
	return slot, (unit*len(rule.RailGroups)+slot.group)*planes + slot.plane, ok
}

// Rail identity comes from reviewed template paths, independent of list order,
// unselected cages and the resulting number of channels.
func referenceRail(rule *skill.WiringProfile, port cm.CmdbPortTemplate, dual bool) (railAssignment, bool) {
	if rule.NativeRailPorts {
		for i, path := range rule.RailPortPaths {
			if port.TemplatePath == path && speed(port) == rule.LaneRateBps {
				return railAssignment{group: i, rail: i + 1, label: strconv.Itoa(i + 1)}, true
			}
		}
		return railAssignment{}, false
	}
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
					return railAssignment{group: group, plane: plane, rail: rail, label: strconv.Itoa(rail)}, true
				}
			}
		}
	}
	return railAssignment{}, false
}

func referenceServerModes(rule *skill.WiringProfile, g c.KickoffInteractiveDeviceGroup, model cm.CmdbModelRevision) []c.KickoffPlanningPortMode {
	if rule == nil || rule.NativeRailPorts || (g.AssetType != "server" && g.AssetType != "rack_scale_system") || !rule.Supports(string(value(g.Platform))) || g.Purpose == "management" || g.Purpose == "storage" {
		return nil
	}
	var result []c.KickoffPlanningPortMode
	paths := rule.RailPortPaths
	if g.AssetType == "rack_scale_system" {
		paths = nil
		for _, member := range value(model.AssemblyTemplates) {
			if member.AssetType != "compute_tray" || !templateAllowsPurpose(member, "compute") || member.PortTemplatePrefix == nil {
				continue
			}
			for _, path := range rule.RailPortPaths {
				paths = append(paths, *member.PortTemplatePrefix+"/"+path)
			}
		}
	}
	for _, path := range paths {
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
