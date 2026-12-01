package fabric

import (
	"cmp"
	"encoding/json"
	"slices"
	"sort"
	"strconv"

	"github.com/google/uuid"
	"keel/services/api/internal/cmdb"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
	k "keel/services/api/internal/kickoffclient"
)

func planningImplementationReview(w f.FabricWorkspace, impl f.FabricImplementationPlan, assets []cm.CmdbAsset, preps []f.FabricDevicePreparation, profiles map[string]f.FabricConfigProfile, topology planningTopology) *f.FabricImplementationReview {
	review := &f.FabricImplementationReview{
		KickoffReleaseId: w.KickoffReleaseId, CmdbRevisionId: w.CmdbRevisionId, Connections: topology.Connections,
		Checks: []f.FabricPlanFinding{},
	}
	if topology.scope == nil || topology.scope.Purpose == planningCompute || topology.scope.Purpose == planningStorage {
		byAsset := map[string][]uuid.UUID{}
		targets := map[uuid.UUID]bool{}
		seen := map[uuid.UUID]bool{}
		for _, id := range impl.TargetAssetIds {
			targets[id] = true
		}
		for _, wire := range topology.connectionFacts {
			for _, end := range []cmdb.FabricPlanningEndpoint{wire.A, wire.B} {
				if targets[end.AssetID] && !seen[end.PortID] && topology.rocePorts[planningCoveredPort{wire.ID, end.PortID}] {
					key := end.AssetID.String()
					byAsset[key] = append(byAsset[key], end.PortID)
					seen[end.PortID] = true
				}
			}
		}
		for _, ids := range byAsset {
			sortPlanningAssetIDs(ids)
		}
		if len(byAsset) > 0 {
			review.RocePortIds = &byAsset
		}
	}
	if topology.NetworkGroups != nil {
		review.NetworkGroups = &topology.NetworkGroups
	}
	if len(topology.storageNetworks) > 0 && (topology.scope == nil || topology.scope.Purpose == "storage") {
		review.StorageNetworks = &topology.storageNetworks
	}
	review.Checks = append(review.Checks, topology.NetworkFindings...)
	if groups := planningBonds(topology.connectionFacts, topology.bondFacts); len(groups) > 0 {
		review.PlannedBonds = &groups
	}
	if segments := fixedComputeSegments(topology.connectionFacts); len(segments) > 0 {
		review.ComputeSegments = &segments
		if plan := topology.confirmedPlan; plan != nil && plan.ComputeNetworks != nil {
			groups := map[string]bool{}
			for _, segment := range segments {
				if segment.NetworkGroup == nil {
					groups[""] = true
				} else {
					groups[*segment.NetworkGroup] = true
				}
			}
			var networks []f.KickoffEffectiveComputeNetwork
			for _, network := range *plan.ComputeNetworks {
				if groups[network.NetworkGroup] {
					entry := f.KickoffEffectiveComputeNetwork{NetworkGroup: network.NetworkGroup, Technology: f.KickoffEffectiveComputeNetworkTechnology(network.Technology), PatternId: network.PatternId, ReferenceId: network.ReferenceId, SourceUrl: network.SourceUrl, SpineRequired: network.SpineRequired, DefaultedFields: network.DefaultedFields}
					if network.Technology == "roce" {
						v := 2
						entry.RoceVersion = &v
					}
					if network.RoceMode != nil {
						mode := f.KickoffEffectiveComputeNetworkRoceMode(*network.RoceMode)
						entry.RoceMode = &mode
					}
					networks = append(networks, entry)
				}
			}
			if len(networks) > 0 {
				review.ComputeNetworks = &networks
			}
		}
		if capacity := scopedComputeCapacity(segments, topology.computeUnits); len(capacity) > 0 {
			review.ComputeCapacity = &capacity
		}
	}
	if targets := fixedBreakoutTargets(assets, topology.connectionFacts); len(targets) > 0 {
		review.BreakoutTargets = &targets
	}
	if topology.scope == nil || topology.scope.Purpose == planningOOB {
		if uplinks := fixedOOBUplinks(assets, topology.connectionFacts); len(uplinks) > 0 {
			review.OobUplinks = &uplinks
		}
	}
	findings := map[f.FabricPlanFindingCode][]uuid.UUID{}
	add := func(code f.FabricPlanFindingCode, id uuid.UUID) { findings[code] = append(findings[code], id) }
	for _, ports := range topology.Ports {
		review.ConnectedPorts += len(ports)
	}
	planes := map[uuid.UUID]bool{}
	if impl.NetworkContext != nil {
		for _, group := range impl.NetworkContext.Groups {
			if nonempty(group.PlaneName) {
				for _, id := range group.AssetIds {
					planes[id] = true
				}
			}
		}
	}
	for _, group := range topology.NetworkGroups {
		if group.Purpose != "unknown" {
			for _, id := range group.AssetIds {
				planes[id] = true
			}
		}
	}
	for _, asset := range assets {
		if !planes[asset.CiId] {
			add("network_plane_unknown", asset.CiId)
		}
	}
	for _, v := range preps {
		hasManagement := nonempty(v.ManagementHost)
		if v.Addressing != nil {
			for _, address := range *v.Addressing {
				hasManagement = hasManagement || address.Purpose == "management"
			}
		}
		if !hasManagement {
			add("missing_management_address", v.AssetId)
		}
	}
	type scopeKey struct {
		device uuid.UUID
		domain string
	}
	covered := map[scopeKey]bool{}
	for _, a := range impl.Assignments {
		domain := string(a.Domain)
		profile := profiles[a.ProfileId.String()+":"+strconv.Itoa(a.ProfileRevision)]
		for _, id := range a.AssetIds {
			covered[scopeKey{id, domain}] = true
			switch domain {
			case "port":
				config, _, issue := assignmentDeviceConfiguration(a, profile, id, topology.Ports[id])
				if issue != "" || config.Ports == nil || len(*config.Ports) == 0 {
					add("missing_confirmed_ports", id)
				}
			case "roce":
				config, _, issue := assignmentDeviceConfiguration(a, profile, id, nil)
				if issue != "" || config.Roce == nil {
					add("missing_roce_parameters", id)
				}
			case "routing":
				config, _, issue := assignmentDeviceConfiguration(a, profile, id, nil)
				if issue != "" || config.Routing == nil {
					add("missing_routing_parameters", id)
				} else if len(config.Routing.Peers) == 0 {
					add("missing_routing_peers", id)
				}
			}
		}
	}
	codes := map[string]f.FabricPlanFindingCode{"baseline": "no_baseline_profile", "port": "no_port_policy", "routing": "no_routing_profile", "roce": "no_roce_profile"}
	domains := map[f.FabricPlanFindingCode]f.FabricPlanFindingDomain{
		"no_baseline_profile": "baseline",
		"no_port_policy":      "port", "missing_confirmed_ports": "port",
		"no_routing_profile": "routing", "missing_routing_parameters": "routing", "missing_routing_peers": "routing",
		"no_roce_profile": "roce", "missing_roce_parameters": "roce",
	}
	for _, domain := range impl.Domains {
		for _, id := range planningDomainScope(&impl, string(domain)) {
			if !covered[scopeKey{id, string(domain)}] {
				add(codes[string(domain)], id)
			}
		}
	}
	for code, ids := range findings {
		sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
		finding := f.FabricPlanFinding{Code: code, AssetIds: ids}
		if domain, ok := domains[code]; ok {
			finding.Domain = &domain
		}
		review.Checks = append(review.Checks, finding)
	}
	sort.SliceStable(review.Checks, func(i, j int) bool { return review.Checks[i].Code < review.Checks[j].Code })
	return review
}

func fixedBreakoutTargets(assets []cm.CmdbAsset, links []cmdb.FabricPlanningLink) []f.FabricPlannedBreakoutTarget {
	type cage struct {
		asset uuid.UUID
		name  string
	}
	revisions := make(map[uuid.UUID]*uuid.UUID, len(assets))
	for _, asset := range assets {
		revisions[asset.CiId] = asset.ModelRevisionId
	}
	targets := map[cage]*f.FabricPlannedBreakoutTarget{}
	add := func(local, peer cmdb.FabricPlanningEndpoint, link cmdb.FabricPlanningLink) {
		revision, inScope := revisions[local.AssetID]
		topology := local.PlannedTopology
		if !inScope || topology == nil || !nonempty(topology.ParentPortName) || !nonempty(topology.ChannelPath) {
			return
		}
		key := cage{local.AssetID, *topology.ParentPortName}
		target := targets[key]
		if target == nil {
			target = &f.FabricPlannedBreakoutTarget{
				AssetId: local.AssetID, ModelRevisionId: revision, ParentPortName: key.name, Modes: []string{},
			}
			targets[key] = target
		}
		if nonempty(topology.PortMode) && !slices.Contains(target.Modes, *topology.PortMode) {
			target.Modes = append(target.Modes, *topology.PortMode)
		}
		member := f.FabricPlannedBreakoutMember{
			PortId: local.PortID, PeerPortId: peer.PortID, ConnectionId: link.ID, ChannelPath: *topology.ChannelPath,
		}
		if link.PlanningLineRateBPS > 0 {
			member.LineRateBps = &link.PlanningLineRateBPS
		}
		target.Members = append(target.Members, member)
	}
	for _, link := range links {
		add(link.A, link.B, link)
		add(link.B, link.A, link)
	}
	out := make([]f.FabricPlannedBreakoutTarget, 0, len(targets))
	for _, target := range targets {
		slices.Sort(target.Modes)
		slices.SortFunc(target.Members, func(a, b f.FabricPlannedBreakoutMember) int {
			return cmp.Or(cmp.Compare(a.ChannelPath, b.ChannelPath), cmp.Compare(a.ConnectionId.String(), b.ConnectionId.String()))
		})
		out = append(out, *target)
	}
	slices.SortFunc(out, func(a, b f.FabricPlannedBreakoutTarget) int {
		return cmp.Or(cmp.Compare(a.AssetId.String(), b.AssetId.String()), cmp.Compare(a.ParentPortName, b.ParentPortName))
	})
	return out
}

func fixedOOBUplinks(assets []cm.CmdbAsset, links []cmdb.FabricPlanningLink) []f.FabricOobUplinkReview {
	type review struct {
		row          f.FabricOobUplinkReview
		peers, wires map[uuid.UUID]bool
	}
	access := map[uuid.UUID]review{}
	for _, asset := range assets {
		if !networkDevice(asset.AssetType) || asset.SourceDetails == nil || asset.SourceDetails.Engineering == nil {
			continue
		}
		role := inheritedPreparation(asset).InheritedRole
		if role == nil || planningNetworkTerm(*role) != "oob_switch" {
			continue
		}
		var constraint k.KickoffSiteNetworkRequirement
		if json.Unmarshal([]byte((*asset.SourceDetails.Engineering)["network.planning_requirements"]), &constraint) != nil ||
			constraint.Plane != "oob" || constraint.MinimumUplinkPeers == nil || *constraint.MinimumUplinkPeers < 1 {
			continue
		}
		access[asset.CiId] = review{row: f.FabricOobUplinkReview{
			AssetId: asset.CiId, AssetName: asset.DisplayName, MinimumPeers: *constraint.MinimumUplinkPeers, NetworkGroup: textPointer(constraint.NetworkGroup),
		}, peers: map[uuid.UUID]bool{}, wires: map[uuid.UUID]bool{}}
	}
	if len(access) == 0 {
		return nil
	}
	for _, link := range links {
		if fixedLinkPurpose(link) != planningOOB {
			continue
		}
		for _, pair := range [][2]cmdb.FabricPlanningEndpoint{{link.A, link.B}, {link.B, link.A}} {
			local, peer := pair[0], pair[1]
			target, found := access[local.AssetID]
			if !found || target.row.NetworkGroup != nil && *target.row.NetworkGroup != link.PlanningNetworkGroup {
				continue
			}
			switch planningNetworkTerm(peer.Role) {
			case "oob_aggregation", "oob_spine", "oob_border":
				target.peers[peer.AssetID], target.wires[link.ID] = true, true
			}
		}
	}
	out := make([]f.FabricOobUplinkReview, 0, len(access))
	for _, target := range access {
		target.row.PeerAssetIds = planningIDSet(target.peers)
		target.row.ConnectionIds = planningIDSet(target.wires)
		out = append(out, target.row)
	}
	slices.SortFunc(out, func(a, b f.FabricOobUplinkReview) int {
		return cmp.Or(cmp.Compare(a.AssetName, b.AssetName), cmp.Compare(a.AssetId.String(), b.AssetId.String()))
	})
	return out
}

// 汇总固定双端覆盖，避免按两端设备重复计算同一条线。
func fixedComputeSegments(links []cmdb.FabricPlanningLink) []f.FabricComputeSegment {
	type key struct {
		fabric, planeID                     uuid.UUID
		group, plane, unit, rail, pod, tech string
	}
	counts := map[key]int{}
	seen := map[uuid.UUID]bool{}
	for _, link := range links {
		if seen[link.ID] || fixedLinkPurpose(link) != planningCompute {
			continue
		}
		seen[link.ID] = true
		counts[key{link.PlanningFabricID, link.PlanningPlaneID, link.PlanningNetworkGroup, link.PlanningPlane,
			link.PlanningUnit, link.PlanningRail, link.ComputePod, link.Technology}]++
	}
	keys := make([]key, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b key) int {
		return cmp.Or(cmp.Compare(a.group, b.group), cmp.Compare(a.pod, b.pod), cmp.Compare(a.plane, b.plane),
			cmp.Compare(a.unit, b.unit), cmp.Compare(a.rail, b.rail), cmp.Compare(a.tech, b.tech),
			cmp.Compare(a.fabric.String(), b.fabric.String()), cmp.Compare(a.planeID.String(), b.planeID.String()))
	})
	out := make([]f.FabricComputeSegment, 0, len(keys))
	for _, k := range keys {
		entry := f.FabricComputeSegment{NetworkGroup: textPointer(k.group), Plane: textPointer(k.plane),
			Unit: textPointer(k.unit), Rail: textPointer(k.rail), Pod: textPointer(k.pod), Technology: textPointer(k.tech), Connections: counts[k]}
		if k.fabric != uuid.Nil {
			entry.FabricId = &k.fabric
		}
		if k.planeID != uuid.Nil {
			entry.PlaneId = &k.planeID
		}
		out = append(out, entry)
	}
	return out
}

func scopedComputeCapacity(segments []f.FabricComputeSegment, units []k.KickoffComputeUnitPlan) []f.FabricComputeCapacity {
	type scope struct{ group, plane, unit string }
	matched := map[scope]bool{}
	for _, segment := range segments {
		if !nonempty(segment.Plane) {
			continue
		}
		var key scope
		key.plane = *segment.Plane
		if nonempty(segment.NetworkGroup) {
			key.group = *segment.NetworkGroup
		}
		if nonempty(segment.Unit) {
			key.unit = *segment.Unit
		}
		// 默认网络组允许为空，仍可沿固定端接上的 SU 标识还原该单元的容量。
		if key.group != "" || key.unit != "" {
			matched[key] = true
		}
	}
	var out []f.FabricComputeCapacity
	for _, unit := range units {
		for _, plane := range unit.Planes {
			if !matched[scope{unit.NetworkGroup, plane.Plane, unit.UnitKey}] && !matched[scope{unit.NetworkGroup, plane.Plane, ""}] {
				continue
			}
			out = append(out, f.FabricComputeCapacity{
				NetworkGroup: unit.NetworkGroup, Unit: unit.UnitKey, Plane: plane.Plane,
				PlannedNodes: unit.PlannedNodes, ReferenceNodes: unit.ReferenceNodes,
				AccessGbps: plane.AccessGbps, LeafUplinkGbps: plane.LeafUplinkGbps,
				CrossSuUpperBoundGbps: plane.CrossSuUpperBoundGbps, CrossSuPeerAccessGbps: plane.CrossSuPeerAccessGbps,
				CrossSuOversubscriptionLowerBound: plane.CrossSuOversubscriptionLowerBound, ReachableUnits: plane.ReachableUnits,
			})
		}
	}
	return out
}

// 方案参数生效后，解释只关联当前仍存在且属于同一决策范围的缺项。
func prunePlanningAdviceFindings(impl *f.FabricImplementationPlan, decisions []f.FabricPlanDecision) {
	if len(impl.Advice) == 0 {
		return
	}
	codesInReview := map[string]bool{}
	for _, check := range impl.ImplementationReview.Checks {
		codesInReview[string(check.Code)] = true
	}
	scopes := map[string]f.FabricPlanDecision{}
	for _, assignment := range impl.Assignments {
		scopes[assignment.DecisionKey] = f.FabricPlanDecision{Domain: f.FabricPlanDecisionDomain(assignment.Domain), AssetIds: assignment.AssetIds}
	}
	for _, decision := range decisions {
		scopes[decision.DecisionKey] = decision
	}
	activeAdvice := impl.Advice[:0]
	for _, advice := range impl.Advice {
		if advice.FindingCodes == nil {
			activeAdvice = append(activeAdvice, advice)
			continue
		}
		scope, scoped := scopes[advice.DecisionKey]
		var current []string
		if scoped {
			current = planningReviewScope(scope, impl.ImplementationReview).findingCodes
		}
		codes := slices.DeleteFunc(*advice.FindingCodes, func(code string) bool {
			if scoped {
				return !slices.Contains(current, code)
			}
			return !codesInReview[code]
		})
		if len(codes) > 0 {
			advice.FindingCodes = &codes
			activeAdvice = append(activeAdvice, advice)
		}
	}
	impl.Advice = activeAdvice
}
