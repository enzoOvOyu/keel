package planning

import (
	"fmt"
	"maps"
	"math/bits"
	"slices"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

// 历史草稿的接入组曾用于工程输入。新生成与设备核查均从共同的设备清单定容。
func WithoutDraftAccessGrouping(in c.KickoffInteractiveInput) c.KickoffInteractiveInput {
	if in.SiteConstraints == nil || !slices.ContainsFunc(value(in.SiteConstraints.NetworkRequirements), func(r c.KickoffSiteNetworkRequirement) bool { return r.AccessGroupNodes != nil }) {
		return in
	}
	site := *in.SiteConstraints
	requirements := slices.Clone(*site.NetworkRequirements)
	for i := range requirements {
		requirements[i].AccessGroupNodes = nil
	}
	site.NetworkRequirements = &requirements
	in.SiteConstraints = &site
	return in
}

type wiringAlternative struct {
	key  string
	size int
	site *c.KickoffSitePlanningConstraints
}

// 只为同一网络组内全部 GPU 主机均有适用接线规则的网络生成备选。两份共用设备和机柜，只改变各自计算网的接入。
func wiringAlternatives(in c.KickoffInteractiveInput, proposal c.KickoffEngineeringProposal, models map[uuid.UUID]cm.CmdbModelRevision) []wiringAlternative {
	recipes := matchComputeRecipes(proposal, in.DeviceGroups, models, in.SiteConstraints)
	eligible := map[string]bool{}
	nodes := map[string]int{}
	for _, g := range in.DeviceGroups {
		if !usesGPUFabric(g.AssetType, hostPlanningRole(g)) || g.AssetType == "compute_tray" {
			continue
		}
		group := value(g.NetworkGroup)
		nodes[group] += g.Quantity
		if permitted, seen := eligible[group]; seen && !permitted {
			continue
		}
		recipe := recipes[group]
		model, found := models[value(g.ModelRevisionId)]
		rule := skill.ReferenceWiringForModel(scopeComputeProposal(proposal, recipe), string(value(g.Platform)), model.ModelId)
		eligible[group] = found && g.AssetType == "server" && !recipe.conflict && recipe.reference != "" && rackAccessLayout(rule, recipe.pattern == "ethernet-dual-plane", 32).groupNodes != 0
	}
	groups := slices.DeleteFunc(slices.Sorted(maps.Keys(eligible)), func(group string) bool { return !eligible[group] })
	if len(groups) == 0 {
		return []wiringAlternative{{key: engineeringSolutionKey, site: in.SiteConstraints}}
	}
	var choices []wiringAlternative
	for _, size := range []int{32, 64} {
		site := value(in.SiteConstraints)
		requirements := slices.Clone(value(site.NetworkRequirements))
		for _, group := range groups {
			i := slices.IndexFunc(requirements, func(r c.KickoffSiteNetworkRequirement) bool {
				return r.NetworkGroup == group && r.Plane == c.KickoffRequirementCompute
			})
			if i < 0 {
				i = len(requirements)
				requirements = append(requirements, c.KickoffSiteNetworkRequirement{NetworkGroup: group, Plane: c.KickoffRequirementCompute})
			}
			requirements[i].AccessGroupNodes = ptr(c.KickoffSiteNetworkRequirementAccessGroupNodes(size))
			if nodes[group] >= 32 {
				requirements[i].CompactReferenceSu = nil
			}
		}
		site.NetworkRequirements = &requirements
		choices = append(choices, wiringAlternative{key: fmt.Sprintf("access_%d", size), size: size, site: &site})
	}
	return choices
}

// 接入组决定哪些主机可以共用 Leaf。厂商 SU 独立承担算力、机架和跨 SU 核算。
type accessLayout struct {
	groupNodes, blockNodes, planes, railsPerPlane, railsPerLeaf, laneGbps int
}

func rackAccessLayout(rule *skill.WiringProfile, dual bool, size int) accessLayout {
	if rule == nil || (size != 32 && size != 64) {
		return accessLayout{}
	}
	l := accessLayout{groupNodes: size, blockNodes: size, planes: 1, railsPerPlane: 8, railsPerLeaf: 1, laneGbps: rule.LaneRateBps / bitsPerGb}
	switch {
	case rule.SUSize == 32:
		// NDR 的 64 节点交付组由两个独立的 32 节点物理块组成，保留 UFM 端口预算。
		l.blockNodes = rule.SUSize
		return l
	case rule.ReferenceID == "dgx-b300-spectrum" || rule.ReferenceID == "hgx-b300":
		if !dual {
			return accessLayout{}
		}
		l.planes = 2
		if rule.ReferenceID == "hgx-b300" {
			l.blockNodes = 32
		}
	case rule.ReferenceID == "hgx-h100-h200-b200":
		if dual {
			// 八条单通道分成 4+4。原来属于两面的 Rail 1/5 不能配到同一台 Leaf。
			l.planes, l.railsPerPlane = 2, 4
			return l
		}
		l.blockNodes = 32
	default:
		return accessLayout{}
	}
	if l.blockNodes == 32 {
		l.railsPerLeaf = 2
	}
	return l
}

func (l accessLayout) width() int { return l.planes * l.railsPerPlane / l.railsPerLeaf }

func (l accessLayout) leafCount(nodes int) int {
	return (nodes + l.blockNodes - 1) / l.blockNodes * l.width()
}

func (l accessLayout) downlinks(nodes, leaf int) int64 {
	return int64(min(l.blockNodes, nodes-leaf/l.width()*l.blockNodes) * l.railsPerLeaf)
}

func (l accessLayout) bucket(slot railAssignment, block int) int {
	withinPlane := (slot.rail - 1) % (l.railsPerPlane / l.railsPerLeaf)
	return block*l.width() + withinPlane*l.planes + slot.plane
}

func (l accessLayout) option(nodes int) c.KickoffComputeAccessOption {
	return c.KickoffComputeAccessOption{
		GroupNodes: l.groupNodes, BlockNodes: l.blockNodes, GroupCount: (nodes + l.groupNodes - 1) / l.groupNodes,
		LeafCount: l.leafCount(nodes), LeavesPerNode: l.width(), LinksPerNode: l.planes * l.railsPerPlane,
		MaxAffectedNodes: min(nodes, l.blockNodes), NodeLossGbps: l.railsPerLeaf * l.laneGbps, LaneGbps: l.laneGbps,
	}
}

func wiredRailBit(rule *skill.WiringProfile, dual bool, e pair) uint16 {
	slot, ok := referenceRail(rule, e.ap, dual)
	if !ok || slot.label != e.rail || pairRate(e) != rule.LaneRateBps ||
		dual && e.planningPlane != planeLabel(slot.plane) {
		return 0
	}
	return 1 << (slot.plane*8 + slot.rail - 1)
}

// 参考预算按规则计算；每份接法的覆盖及故障影响均从该份最终逐端口端接累加。
func computeAccessReview(units map[string]computeUnit, ds []device, pairs []pair, site *c.KickoffSitePlanningConstraints) *[]c.KickoffComputeAccessReview {
	requirements := networkRequirements(site)
	reviews := map[string]*c.KickoffComputeAccessReview{}
	rules := map[string]*skill.WiringProfile{}
	dual := map[string]bool{}
	hosts := map[string]*c.KickoffComputeAccessReview{}
	leaves := map[string]string{}
	for _, d := range ds {
		if networkRole(d.role) == "leaf" {
			leaves[d.key] = value(d.groupInput.NetworkGroup)
		}
		unit, ok := units[d.key]
		if !ok || d.kind != "server" {
			continue
		}
		group := unit.group
		rule, known := rules[group]
		if !known {
			proposal := c.KickoffEngineeringProposal{ReferenceId: unit.reference.ReferenceId, PatternIds: []string{unit.pattern}}
			rule = skill.ReferenceWiringForModel(proposal, string(value(d.groupInput.Platform)), d.model.ModelId)
			rules[group], dual[group] = rule, unit.pattern == "ethernet-dual-plane"
		}
		if rackAccessLayout(rule, dual[group], 32).groupNodes == 0 {
			continue
		}
		r := reviews[group]
		if r == nil {
			r = &c.KickoffComputeAccessReview{NetworkGroup: group}
			if size := requirements[networkRequirementKey{group, "compute"}].AccessGroupNodes; size != nil {
				r.SelectedGroupNodes = ptr(int(*size))
			}
			reviews[group] = r
		}
		r.PlannedNodes++
		hosts[d.key] = r
	}
	if len(reviews) == 0 {
		return nil
	}
	for group, r := range reviews {
		for _, size := range []int{32, 64} {
			r.Options = append(r.Options, rackAccessLayout(rules[group], dual[group], size).option(r.PlannedNodes))
		}
		r.FullyConnectedNodes = ptr(0)
	}
	railCoverage := map[string]uint16{}
	leafHosts := map[string]map[string]int64{}
	hostPeerCount := map[string]int{}
	for _, edge := range pairs {
		r := hosts[edge.a]
		group, isLeaf := leaves[edge.b]
		if r == nil || !isLeaf || group != r.NetworkGroup || edge.plane != "compute" || edge.rail == "" {
			continue
		}
		r.AccessLinks++
		mask, seen := railCoverage[edge.a]
		if !seen {
			r.ConnectedNodes++
		}
		next := mask | wiredRailBit(rules[group], dual[group], edge)
		if mask != next && bits.OnesCount16(next) == r.Options[0].LinksPerNode {
			(*r.FullyConnectedNodes)++
		}
		railCoverage[edge.a] = next
		if leafHosts[edge.b] == nil {
			leafHosts[edge.b] = map[string]int64{}
			r.ConnectedLeaves++
		}
		loads := leafHosts[edge.b]
		if _, exists := loads[edge.a]; !exists {
			hostPeerCount[edge.a]++
		}
		loads[edge.a] += int64(pairRate(edge))
		r.MaxAffectedNodes = max(r.MaxAffectedNodes, len(loads))
		r.NodeLossGbps = max(r.NodeLossGbps, int(loads[edge.a]/bitsPerGb))
	}
	for host, r := range hosts {
		peers := hostPeerCount[host]
		if r.MinLeafPeersPerNode == nil || peers < *r.MinLeafPeersPerNode {
			r.MinLeafPeersPerNode = ptr(peers)
		}
		if r.MaxLeafPeersPerNode == nil || peers > *r.MaxLeafPeersPerNode {
			r.MaxLeafPeersPerNode = ptr(peers)
		}
	}
	out := make([]c.KickoffComputeAccessReview, 0, len(reviews))
	for _, group := range slices.Sorted(maps.Keys(reviews)) {
		r := reviews[group]
		out = append(out, *r)
	}
	return &out
}
