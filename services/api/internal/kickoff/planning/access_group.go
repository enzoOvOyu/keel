package planning

import (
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
	if in.SiteConstraints == nil || !slices.ContainsFunc(value(in.SiteConstraints.NetworkRequirements), func(r c.KickoffSiteNetworkRequirement) bool {
		return r.AccessGroupNodes != nil || r.AccessWiring != nil
	}) {
		return in
	}
	site := *in.SiteConstraints
	requirements := slices.Clone(*site.NetworkRequirements)
	for i := range requirements {
		requirements[i].AccessGroupNodes = nil
		if requirements[i].ComputeArchitectureId == nil {
			requirements[i].AccessWiring = nil
		}
	}
	site.NetworkRequirements = &requirements
	in.SiteConstraints = &site
	return in
}

// ApplyWiringLayout attaches a generated access design before sizing its switch roles.
func ApplyWiringLayout(in c.KickoffInteractiveInput, proposal c.KickoffEngineeringProposal, models map[uuid.UUID]cm.CmdbModelRevision) c.KickoffInteractiveInput {
	if in.SiteConstraints != nil && slices.ContainsFunc(value(in.SiteConstraints.NetworkRequirements), func(r c.KickoffSiteNetworkRequirement) bool { return r.AccessWiring != nil }) {
		in.SiteConstraints = officialAccessGroups(in, proposal, models)
	}
	return in
}

// 接入组描述物理布线块。SU 归属单独由匹配的厂商参考计算。
func officialAccessGroups(in c.KickoffInteractiveInput, proposal c.KickoffEngineeringProposal, models map[uuid.UUID]cm.CmdbModelRevision) *c.KickoffSitePlanningConstraints {
	recipes := matchComputeRecipes(proposal, in.DeviceGroups, models, in.SiteConstraints)
	site := value(in.SiteConstraints)
	requirements := slices.Clone(value(site.NetworkRequirements))
	for i := range requirements {
		r := &requirements[i]
		if r.Plane != c.KickoffRequirementCompute {
			continue
		}
		recipe := recipes[r.NetworkGroup]
		if recipe.conflict {
			continue
		}
		r.AccessGroupNodes = nil
		size := 0
		switch recipe.reference {
		case "dgx-h100-superpod-ib", "dgx-h200-superpod-ib", "dgx-b200-superpod-ib":
			size = 32
			switch value(r.AccessWiring) {
			case basepodNDR:
				size = 8
			}
		case "dgx-b300-spectrum":
			if value(r.AccessWiring) == pairedRails {
				size = 32
			} else if !value(r.CompactReferenceSu) {
				size = 64
			}
		case "hgx-b300", "hgx-h100-h200-b200":
			// Enterprise RA 的 SU 为四台；完整机架式接线图按每 32 台一块复制。
			if recipe.pattern != "ethernet-dual-plane" || recipe.reference == "hgx-b300" {
				size = 32
			}
		}
		if size > 0 {
			r.AccessGroupNodes = ptr(c.KickoffSiteNetworkRequirementAccessGroupNodes(size))
		}
	}
	if len(requirements) == 0 {
		return in.SiteConstraints
	}
	site.NetworkRequirements = &requirements
	return &site
}

// 接入组决定哪些主机可以共用 Leaf。厂商 SU 独立承担算力、机架和跨 SU 核算。
type accessLayout struct {
	groupNodes, blockNodes, planes, railsPerPlane, railsPerLeaf, laneGbps int
}

func rackAccessLayout(rule *skill.WiringProfile, dual bool, size int) accessLayout {
	if rule == nil || (size != 32 && size != 64 && !(rule.SUSize == 32 && size == 8)) {
		return accessLayout{}
	}
	l := accessLayout{groupNodes: size, blockNodes: size, planes: 1, railsPerPlane: 8, railsPerLeaf: 1, laneGbps: rule.LaneRateBps / bitsPerGb}
	switch {
	case rule.SUSize == 32:
		// NDR 的 64 节点交付组由两个独立的 32 节点物理块组成，保留 UFM 端口预算。
		if size < rule.SUSize {
			l.railsPerLeaf = rule.SUSize / size
		} else {
			l.blockNodes = rule.SUSize
		}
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
	spines := map[string]string{}
	for _, d := range ds {
		if networkRole(d.role) == "leaf" {
			leaves[d.key] = value(d.groupInput.NetworkGroup)
		}
		if networkRole(d.role) == "spine" {
			spines[d.key] = value(d.groupInput.NetworkGroup)
		}
		unit, ok := units[d.key]
		if !ok || (d.kind != "server" && d.kind != "compute_tray") {
			continue
		}
		group := unit.group
		rule, known := rules[group]
		if !known {
			proposal := c.KickoffEngineeringProposal{ReferenceId: unit.reference.ReferenceId, PatternIds: []string{unit.pattern}}
			model := d.model.ModelId
			if d.kind == "compute_tray" {
				model = d.referenceModelID
			}
			rule = skill.ReferenceWiringForModel(proposal, string(value(d.groupInput.Platform)), model)
			rules[group], dual[group] = rule, unit.pattern == "ethernet-dual-plane"
		}
		if rule == nil || len(rule.RailGroups) == 0 {
			continue
		}
		r := reviews[group]
		if r == nil {
			r = &c.KickoffComputeAccessReview{NetworkGroup: group, NodeKind: ptr(c.KickoffComputeAccessReviewNodeKind(d.kind))}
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
	expected := map[string]int{}
	for group, r := range reviews {
		r.Options = []c.KickoffComputeAccessOption{}
		rule := rules[group]
		for _, rails := range rule.RailGroups {
			expected[group] += len(rails)
		}
		if dual[group] && len(rule.PortRails) == 0 {
			expected[group] *= 2
		}
		if layout := rackAccessLayout(rule, dual[group], value(r.SelectedGroupNodes)); layout.groupNodes != 0 {
			r.Options = append(r.Options, layout.option(r.PlannedNodes))
		}
		r.FullyConnectedNodes = ptr(0)
	}
	railCoverage := map[string]uint16{}
	leafHosts := map[string]map[string]int64{}
	hostPeerCount := map[string]int{}
	hostRate := map[string]int64{}
	uplinks := map[string]uplinkBudget{}
	for _, edge := range pairs {
		if edge.plane != "compute" {
			continue
		}
		if group, ok := leaves[edge.a]; ok {
			if other, spine := spines[edge.b]; spine && other == group && pairRate(edge) > 0 {
				budget := uplinks[edge.a]
				budget.add(edge)
				uplinks[edge.a] = budget
			}
		}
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
		if mask != next && bits.OnesCount16(next) == expected[group] {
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
		hostRate[edge.a] += int64(pairRate(edge))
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
	addFailureCases(reviews, leaves, leafHosts, hostRate, uplinks)
	out := make([]c.KickoffComputeAccessReview, 0, len(reviews))
	for _, group := range slices.Sorted(maps.Keys(reviews)) {
		r := reviews[group]
		out = append(out, *r)
	}
	return &out
}
