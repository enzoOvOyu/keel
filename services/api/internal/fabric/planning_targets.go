package fabric

import (
	"context"
	"net/http"
	"slices"
	"sort"

	"github.com/google/uuid"
	"keel/services/api/internal/cmdb"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
)

func (s *Service) connectedPlanningPorts(r *http.Request, w f.FabricWorkspace, ids []uuid.UUID) (map[uuid.UUID][]uuid.UUID, error) {
	result, err := s.readPlanningTopology(r, w, ids, nil, f.FabricPlan{})
	return result.Ports, err
}

type planningTopology struct {
	Ports              map[uuid.UUID][]uuid.UUID
	Connections        int
	Links              map[string]int
	DeviceLinks        map[uuid.UUID]map[string]int
	Purposes           map[uuid.UUID][]string
	DevicePeerModels   map[uuid.UUID][]string
	ArchitectureModels []string
	NetworkGroups      []f.FabricReviewNetworkGroup
	NetworkFindings    []f.FabricPlanFinding
	networkByDevice    map[uuid.UUID]*planningDeviceNetwork
}

// 端口策略只作用于固定输入中已有的端接。AI 使用同一批事实汇总，保留上下联角色和平面。
func (s *Service) readPlanningTopology(r *http.Request, w f.FabricWorkspace, ids []uuid.UUID, assets []cm.CmdbAsset, plan f.FabricPlan) (planningTopology, error) {
	out := planningTopology{
		Ports: map[uuid.UUID][]uuid.UUID{}, Links: map[string]int{},
		DeviceLinks: map[uuid.UUID]map[string]int{}, DevicePeerModels: map[uuid.UUID][]string{},
	}
	if len(ids) == 0 {
		return out, nil
	}
	reader, ok := s.CMDB.(interface {
		ReadFabricPlanningFacts(context.Context, iam.Principal, uuid.UUID, *uuid.UUID, uuid.UUID, uuid.UUID, *uuid.UUID, []uuid.UUID, bool) (cmdb.FabricPlanningFacts, error)
	})
	if !ok {
		return out, taskError("FABRIC_INPUT_UNAVAILABLE", "固定版本端接查询暂不可用")
	}
	facts, err := reader.ReadFabricPlanningFacts(r.Context(), *iam.Current(r), w.ProjectId, w.DeploymentId, w.CmdbRevisionId, w.KickoffReleaseId, w.IpPlanRevisionId, ids, len(assets) > 0)
	if err != nil {
		return out, err
	}
	out.Purposes = facts.Purposes
	out.ArchitectureModels = facts.ArchitectureModels
	out.Connections = len(facts.Links)
	members := map[uuid.UUID]bool{}
	seen := map[uuid.UUID]bool{}
	type group struct{ planes, roles []string }
	classes := map[uuid.UUID]group{}
	for _, asset := range assets {
		classes[asset.CiId] = group{planningPlaneNames(asset, plan), planningRoles(asset, plan)}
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
	summarizeEndpoint := func(local, remote cmdb.FabricPlanningEndpoint, technology string) {
		if !members[local.AssetID] || len(assets) == 0 {
			return
		}
		if out.DeviceLinks[local.AssetID] == nil {
			out.DeviceLinks[local.AssetID] = map[string]int{}
		}
		key := string(jsonBytes(map[string]any{
			"technology": technology, "local_purpose": local.Purpose, "peer_asset_type": remote.AssetType, "peer_role": remote.Role, "peer_purpose": remote.Purpose,
			"local_configured_speed_bps": local.ConfiguredSpeedBPS, "local_port_fact_state": local.PortFactState,
			"peer_configured_speed_bps": remote.ConfiguredSpeedBPS, "peer_port_fact_state": remote.PortFactState,
		}))
		out.DeviceLinks[local.AssetID][key]++
		if remote.ModelName != "" && !slices.Contains(out.DevicePeerModels[local.AssetID], remote.ModelName) {
			out.DevicePeerModels[local.AssetID] = append(out.DevicePeerModels[local.AssetID], remote.ModelName)
		}
	}
	for _, link := range facts.Links {
		if len(assets) > 0 {
			a, b := classify(link.A), classify(link.B)
			if a > b {
				a, b = b, a
			}
			out.Links[link.Technology+": "+a+" ↔ "+b]++
		}
		summarizeEndpoint(link.A, link.B, link.Technology)
		summarizeEndpoint(link.B, link.A, link.Technology)
		for _, v := range [...]cmdb.FabricPlanningEndpoint{link.A, link.B} {
			if members[v.AssetID] && v.PortID != uuid.Nil && !seen[v.PortID] {
				out.Ports[v.AssetID] = append(out.Ports[v.AssetID], v.PortID)
				seen[v.PortID] = true
			}
		}
	}
	for _, ports := range out.Ports {
		sort.Slice(ports, func(i, j int) bool { return ports[i].String() < ports[j].String() })
	}
	for _, models := range out.DevicePeerModels {
		sort.Strings(models)
	}
	if len(assets) > 0 {
		out.populateNetworkScope(w.WorkspaceId, ids, assets, plan, facts)
	}
	return out, nil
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
