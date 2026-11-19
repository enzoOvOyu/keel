package fabric

import (
	"context"
	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
	"net/http"
	"sort"
)

// 端口策略只作用于固定输入中已有的端接；型号端口数量不提供实际绑定。
func (s *Service) connectedPlanningPorts(r *http.Request, w f.FabricWorkspace, ids []uuid.UUID) (map[uuid.UUID][]uuid.UUID, error) {
	out := map[uuid.UUID][]uuid.UUID{}
	if len(ids) == 0 {
		return out, nil
	}
	reader, ok := s.CMDB.(interface {
		ReadFabricInputForDevices(context.Context, iam.Principal, uuid.UUID, *uuid.UUID, uuid.UUID, uuid.UUID, *uuid.UUID, string, string, int, []uuid.UUID) (cm.CmdbFabricInputResponse, error)
	})
	if !ok {
		return out, taskError("FABRIC_INPUT_UNAVAILABLE", "固定版本端接查询暂不可用")
	}
	members := map[uuid.UUID]bool{}
	seen := map[uuid.UUID]bool{}
	for _, id := range ids {
		members[id] = true
	}
	cursor := ""
	for {
		response, e := reader.ReadFabricInputForDevices(r.Context(), *iam.Current(r), w.ProjectId, w.DeploymentId, w.CmdbRevisionId, w.KickoffReleaseId, w.IpPlanRevisionId, "connections", cursor, 200, ids)
		if e != nil {
			return out, e
		}
		page, e := response.AsCmdbFabricConnectionsPage()
		if e != nil {
			return out, e
		}
		for _, v := range page.Items {
			for _, endpoint := range []struct{ asset, port *uuid.UUID }{{v.OwnerAssetAId, v.PhysicalPortAId}, {v.OwnerAssetBId, v.PhysicalPortBId}} {
				if endpoint.asset != nil && endpoint.port != nil && members[*endpoint.asset] && !seen[*endpoint.port] {
					out[*endpoint.asset] = append(out[*endpoint.asset], *endpoint.port)
					seen[*endpoint.port] = true
				}
			}
		}
		if !page.HasMore {
			break
		}
		if page.NextCursor == nil || *page.NextCursor == cursor {
			return out, iam.Conflict
		}
		cursor = *page.NextCursor
	}
	for _, ports := range out {
		sort.Slice(ports, func(i, j int) bool { return ports[i].String() < ports[j].String() })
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
