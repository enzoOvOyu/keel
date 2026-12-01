package fabric

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"sort"

	"github.com/google/uuid"
	"keel/services/api/internal/cmdb"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ports"
	k "keel/services/api/internal/kickoffclient"
)

type fabricPlanningReader interface {
	ReadFabricPlanningFacts(context.Context, iam.Principal, uuid.UUID, *uuid.UUID, uuid.UUID, uuid.UUID, *uuid.UUID, []uuid.UUID, bool) (cmdb.FabricPlanningFacts, error)
}

func (s *Service) connectedPlanningPorts(r *http.Request, w f.FabricWorkspace, ids []uuid.UUID) (map[uuid.UUID][]uuid.UUID, error) {
	result, err := s.readPlanningTopology(r, w, ids, nil, f.FabricPlan{})
	return result.Ports, err
}

type planningTopology struct {
	Ports              map[uuid.UUID][]uuid.UUID
	plannedLineRates   map[uuid.UUID]int64
	rocePorts          map[planningCoveredPort]bool
	Connections        int
	Links              map[string]int
	DeviceLinks        map[uuid.UUID]map[string]int
	Purposes           map[uuid.UUID][]string
	DevicePeerModels   map[uuid.UUID][]string
	ArchitectureModels []string
	NetworkGroups      []f.FabricReviewNetworkGroup
	NetworkFindings    []f.FabricPlanFinding
	storageNetworks    []f.StorageNetworkHandoff
	confirmedPlan      *k.KickoffPlanningSolution
	computeUnits       []k.KickoffComputeUnitPlan
	networkByDevice    map[uuid.UUID]*planningDeviceNetwork
	groupMemberships   map[string]map[uuid.UUID]planningScopedMembership
	connectionFacts    []cmdb.FabricPlanningLink
	bondFacts          []cmdb.FabricPlanningLink
	scope              *f.FabricPlanScope
	legacyRouting      map[uuid.UUID]bool
}

// 端口策略只作用于固定输入中已有的端接。AI 使用同一批事实汇总，保留上下联角色和平面。
func (s *Service) readPlanningTopology(r *http.Request, w f.FabricWorkspace, ids []uuid.UUID, assets []cm.CmdbAsset, plan f.FabricPlan) (planningTopology, error) {
	out := planningTopology{}
	if len(ids) == 0 {
		return out, nil
	}
	reader, ok := s.CMDB.(fabricPlanningReader)
	if !ok {
		return out, taskError("FABRIC_INPUT_UNAVAILABLE", "固定版本端接查询暂不可用")
	}
	facts, err := reader.ReadFabricPlanningFacts(r.Context(), *iam.Current(r), w.ProjectId, w.DeploymentId, w.CmdbRevisionId, w.KickoffReleaseId, w.IpPlanRevisionId, ids, len(assets) > 0)
	if err != nil {
		return out, err
	}
	out.Purposes = facts.Purposes
	out.ArchitectureModels = facts.ArchitectureModels
	out.connectionFacts = facts.Links
	out.bondFacts = facts.BondLinks
	if len(assets) > 0 {
		if reader, ok := s.Releases.(interface {
			ReadNetworkPlanning(context.Context, iam.Principal, ports.ReleaseBinding) ([]k.StorageNetworkHandoff, *k.KickoffPlanningSolution, error)
		}); ok {
			groups, approved, err := reader.ReadNetworkPlanning(r.Context(), *iam.Current(r), ports.ReleaseBinding{
				Scope:     k.KickoffScope{ProjectId: w.ProjectId, DeploymentId: w.DeploymentId},
				ReleaseID: w.KickoffReleaseId, Consumer: "fabric",
				CMDBRevisionID: w.CmdbRevisionId, IPPlanRevisionID: w.IpPlanRevisionId,
			})
			if err != nil {
				return out, err
			}
			out.storageNetworks = fixedStoragePlans(assets, groups)
			out.confirmedPlan = approved
			if approved != nil && approved.ComputeUnits != nil {
				out.computeUnits = *approved.ComputeUnits
			}
		}
		sameInputPlan := plan
		if plan.WorkspaceRevision != w.Revision {
			sameInputPlan.ScopePlans = nil
		}
		out.populateNetworkScope(w.WorkspaceId, ids, assets, sameInputPlan, facts)
	}
	out.summarizePlanningLinks(ids, assets, plan, facts.Links, nil)
	return out, nil
}

// 新版规划约束已经写在同一快照的交换机资产上。旧发布仍可提供历史速率，
// 同组若出现互相冲突的资产数据，则保留发布值。
func fixedStoragePlans(assets []cm.CmdbAsset, released []k.StorageNetworkHandoff) []f.StorageNetworkHandoff {
	adapt := func(intent *k.StorageNetworkIntent) *f.StorageNetworkIntent {
		if intent == nil {
			return nil
		}
		var version *int
		if intent.Transport == "roce" {
			v := 2
			version = &v
		}
		return &f.StorageNetworkIntent{RoceVersion: version,
			Solution: f.StorageNetworkIntentSolution(intent.Solution), Transport: f.StorageNetworkIntentTransport(intent.Transport),
			LinkGbps: intent.LinkGbps, HostLinkGbps: intent.HostLinkGbps, BackendLinkGbps: intent.BackendLinkGbps,
		}
	}
	confirmed := map[string]f.StorageNetworkHandoff{}
	for _, group := range released {
		var mode *f.StorageNetworkHandoffMode
		if group.Mode != nil {
			value := f.StorageNetworkHandoffMode(*group.Mode)
			mode = &value
		}
		confirmed[group.NetworkGroup] = f.StorageNetworkHandoff{
			NetworkGroup: group.NetworkGroup, Mode: mode, Intent: adapt(group.Intent),
			MinimumHostGbps: group.MinimumHostGbps, MinimumMemberCount: group.MinimumMemberCount,
			AggregateReadGbps: group.AggregateReadGbps, AggregateWriteGbps: group.AggregateWriteGbps,
		}
	}
	fixed := map[string]string{}
	conflicted := map[string]bool{}
	for _, asset := range assets {
		if asset.SourceDetails == nil || asset.SourceDetails.Engineering == nil {
			continue
		}
		raw := (*asset.SourceDetails.Engineering)["network.storage_plan"]
		var group k.KickoffSiteStorageGroup
		if raw == "" || json.Unmarshal([]byte(raw), &group) != nil || (group.Mode != "dedicated" && group.Mode != "converged") {
			continue
		}
		if prev, ok := fixed[group.NetworkGroup]; ok && prev != raw {
			conflicted[group.NetworkGroup] = true
			continue
		}
		fixed[group.NetworkGroup] = raw
	}
	for id, raw := range fixed {
		if conflicted[id] {
			continue
		}
		var group k.KickoffSiteStorageGroup
		_ = json.Unmarshal([]byte(raw), &group)
		entry, published := confirmed[id]
		if !published && group.Mode == "dedicated" && group.Intent == nil {
			continue
		}
		entry.NetworkGroup = id
		mode := f.StorageNetworkHandoffMode(group.Mode)
		if entry.Mode == nil {
			entry.Mode = &mode
		}
		if entry.MinimumHostGbps == nil {
			entry.MinimumHostGbps = group.MinimumHostGbps
		}
		if entry.MinimumMemberCount == nil {
			entry.MinimumMemberCount = group.MinimumMemberCount
		}
		if entry.AggregateReadGbps == nil {
			entry.AggregateReadGbps = group.AggregateReadGbps
		}
		if entry.AggregateWriteGbps == nil {
			entry.AggregateWriteGbps = group.AggregateWriteGbps
		}
		if !published {
			entry.Intent = adapt(group.Intent)
		}
		confirmed[id] = entry
	}
	out := make([]f.StorageNetworkHandoff, 0, len(confirmed))
	for _, group := range confirmed {
		out = append(out, group)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].NetworkGroup < out[j].NetworkGroup })
	return out
}

func (t *planningTopology) summarizePlanningLinks(ids []uuid.UUID, assets []cm.CmdbAsset, plan f.FabricPlan, links []cmdb.FabricPlanningLink, allowed map[planningCoveredPort]bool) {
	t.Connections = 0
	t.Ports = map[uuid.UUID][]uuid.UUID{}
	t.plannedLineRates = map[uuid.UUID]int64{}
	t.Links = map[string]int{}
	t.DeviceLinks = map[uuid.UUID]map[string]int{}
	t.DevicePeerModels = map[uuid.UUID][]string{}
	members := map[uuid.UUID]bool{}
	seen := map[uuid.UUID]bool{}
	type group struct{ planes, roles []string }
	classes := map[uuid.UUID]group{}
	for _, asset := range assets {
		classes[asset.CiId] = group{t.decisionPlanes(asset, plan), t.decisionRoles(asset, plan)}
	}
	for _, id := range ids {
		members[id] = true
	}
	classify := func(v cmdb.FabricPlanningEndpoint) string {
		g := classes[v.AssetID]
		if len(g.roles) == 0 && v.Role != "" {
			g.roles = []string{v.Role}
		}
		return string(jsonBytes([]any{v.AssetType, g.planes, g.roles, v.Purpose}))
	}
	summarizeEndpoint := func(local, remote cmdb.FabricPlanningEndpoint, link cmdb.FabricPlanningLink) {
		if !members[local.AssetID] || len(assets) == 0 {
			return
		}
		if t.DeviceLinks[local.AssetID] == nil {
			t.DeviceLinks[local.AssetID] = map[string]int{}
		}
		key := string(jsonBytes(map[string]any{
			"technology": link.Technology, "local_purpose": local.Purpose, "peer_asset_type": remote.AssetType, "peer_role": remote.Role, "peer_purpose": remote.Purpose,
			"local_configured_speed_bps": local.ConfiguredSpeedBPS, "local_port_fact_state": local.PortFactState,
			"planned_line_rate_bps": link.PlanningLineRateBPS, "planning_unit": link.PlanningUnit, "compute_pod": link.ComputePod,
			"peer_configured_speed_bps": remote.ConfiguredSpeedBPS, "peer_port_fact_state": remote.PortFactState,
			"planning_network_group": link.PlanningNetworkGroup, "planning_plane": link.PlanningPlane, "planning_rail": link.PlanningRail,
		}))
		t.DeviceLinks[local.AssetID][key]++
		if remote.ModelName != "" && !slices.Contains(t.DevicePeerModels[local.AssetID], remote.ModelName) {
			t.DevicePeerModels[local.AssetID] = append(t.DevicePeerModels[local.AssetID], remote.ModelName)
		}
	}
	for _, link := range links {
		used := func(v cmdb.FabricPlanningEndpoint) bool {
			return members[v.AssetID] && (allowed == nil || allowed[planningCoveredPort{link.ID, v.PortID}])
		}
		aUsed, bUsed := used(link.A), used(link.B)
		if !aUsed && !bUsed {
			continue
		}
		t.Connections++
		if len(assets) > 0 {
			a, b := classify(link.A), classify(link.B)
			if a > b {
				a, b = b, a
			}
			t.Links[link.Technology+": "+a+" ↔ "+b]++
		}
		if aUsed {
			summarizeEndpoint(link.A, link.B, link)
		}
		if bUsed {
			summarizeEndpoint(link.B, link.A, link)
		}
		for _, v := range [...]cmdb.FabricPlanningEndpoint{link.A, link.B} {
			if !used(v) || v.PortID == uuid.Nil {
				continue
			}
			if v.PlannedTopology != nil && link.PlanningLineRateBPS > 0 {
				rate, exists := t.plannedLineRates[v.PortID]
				if !exists {
					t.plannedLineRates[v.PortID] = link.PlanningLineRateBPS
				} else if rate != link.PlanningLineRateBPS {
					t.plannedLineRates[v.PortID] = 0
				}
			}
			if !seen[v.PortID] {
				t.Ports[v.AssetID] = append(t.Ports[v.AssetID], v.PortID)
				seen[v.PortID] = true
			}
		}
	}
	for _, ports := range t.Ports {
		sortPlanningAssetIDs(ports)
	}
	for _, models := range t.DevicePeerModels {
		sort.Strings(models)
	}
}
func planningDomainScope(impl *f.FabricImplementationPlan, domain string) []uuid.UUID {
	if impl.DomainScopes != nil {
		if ids, ok := (*impl.DomainScopes)[domain]; ok {
			return ids
		}
	}
	return impl.TargetAssetIds
}
func planningTargetBase(a f.FabricPlanAssignment, p f.FabricConfigProfile) f.FabricNetworkConfiguration {
	target := p.Target
	if a.InheritProfileParameters != nil && !*a.InheritProfileParameters {
		target = f.FabricNetworkConfiguration{}
	}
	if a.Configuration != nil {
		target = mergeNetworkConfiguration(target, *a.Configuration)
	}
	return target
}

// AI参数进入待确认规划，不是正式事实或设备执行；一次确认Plan后即可编译。
// 已确认的项目参数优先，缺少现场地址的路由建议仍然只是文字缺项。
func stagePlanningParameters(impl *f.FabricImplementationPlan) {
	if impl.AiStatus != "applied" {
		return
	}
	advice := map[string]f.FabricPlanAdvice{}
	for _, v := range impl.Advice {
		advice[v.DecisionKey] = v
	}
	for i := range impl.Assignments {
		a := &impl.Assignments[i]
		v, ok := advice[a.DecisionKey]
		if !ok || (v.Applicability != nil && *v.Applicability == "not_applicable") {
			continue
		}
		if v.ConfigurationSuggestion != nil {
			target := planningConfigurationProposal(*v.ConfigurationSuggestion)
			if a.Configuration != nil {
				target = mergeNetworkConfiguration(target, *a.Configuration)
			}
			a.Configuration = &target
		}
		if a.PortDefaults == nil {
			a.PortDefaults = v.PortDefaultsSuggestion
		}
		if a.HostnameFromDeviceName == nil {
			a.HostnameFromDeviceName = v.HostnameFromDeviceNameSuggestion
		}
		if a.PortSelectionSource == nil && v.PortSelectionSourceSuggestion != nil {
			source := f.FabricPlanAssignmentPortSelectionSource(*v.PortSelectionSourceSuggestion)
			a.PortSelectionSource = &source
		}
	}
}

// 当前NVUE适配器由mode调用ASIC预设；厂商示例的动态ECN/Buffer数值
// 不是逐设备显式配置，不能放入待下发目标冒充已编译的命令。
func planningConfigurationProposal(value f.FabricNetworkConfiguration) f.FabricNetworkConfiguration {
	// 现场IP来自用户/已确认资料，不接受模型从厂商示例补造地址。
	value.Addressing = nil
	if value.Roce != nil {
		value.Roce = &f.FabricRoCEConfig{Mode: value.Roce.Mode}
	}
	return value
}
