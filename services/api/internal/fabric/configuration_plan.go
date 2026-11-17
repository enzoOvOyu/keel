package fabric

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	"github.com/google/uuid"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
)

// 配置生成以已确认规划为入口，Profile只是固定版本的后台配置来源。
// 沿用现有ChangeSet和后台任务；每组独立保存，正确组不被另一组缺项阻断。
func (s *Service) buildPlanConfiguration(r *http.Request, in f.FabricConfigurationPlanRequest, taskID uuid.UUID) (out f.FabricConfigurationPlanResult, err error) {
	if _, err = s.scope(r, "fabric.configure", true); err != nil {
		return
	}
	p := *iam.Current(r)
	workspace, err := s.workspace(r.Context(), p)
	if err != nil {
		return out, err
	}
	plan, err := s.plan(r.Context(), workspace)
	if err != nil {
		return out, err
	}
	if workspace.Revision != in.WorkspaceRevision || plan.Revision != in.PlanRevision {
		return out, iam.Conflict
	}
	if plan.Implementation == nil {
		return out, taskError("CONFIGURATION_PLAN_REQUIRED", "请先确认网络规划，再生成交换机配置")
	}
	domains := map[string]bool{}
	for _, domain := range in.Domains {
		d := string(domain)
		if domains[d] || !slices.Contains([]string{"baseline", "port", "routing", "roce"}, d) {
			return out, iam.Invalid
		}
		planned := false
		for _, v := range plan.Implementation.Domains {
			if string(v) == d {
				planned = true
			}
		}
		if !planned {
			return out, taskError("CONFIGURATION_DOMAIN_NOT_PLANNED", "本次配置类别不在已确认网络规划中")
		}
		domains[d] = true
	}
	if len(domains) == 0 {
		return out, iam.Invalid
	}
	out = f.FabricConfigurationPlanResult{WorkspaceRevision: workspace.Revision, PlanRevision: plan.Revision, TargetCount: len(plan.Implementation.TargetAssetIds), Groups: []f.FabricConfigurationGroupResult{}}
	ports := map[uuid.UUID][]uuid.UUID{}
	selected := []uuid.UUID{}
	for _, a := range plan.Implementation.Assignments {
		if domains[string(a.Domain)] && a.PortSelectionSource != nil {
			selected = append(selected, a.AssetIds...)
		}
	}
	if len(selected) > 0 {
		ports, err = s.connectedPlanningPorts(r, workspace, selected)
		if err != nil {
			return out, err
		}
	}
	intentPorts := map[uuid.UUID][]uuid.UUID{}
	if plan.PortIntents != nil {
		for _, v := range *plan.PortIntents {
			if !slices.Contains(intentPorts[v.AssetId], v.PortId) {
				intentPorts[v.AssetId] = append(intentPorts[v.AssetId], v.PortId)
			}
		}
	}
	for id, ids := range intentPorts {
		ports[id] = ids
	}
	covered := map[string]map[uuid.UUID]bool{}
	for _, a := range plan.Implementation.Assignments {
		if !domains[string(a.Domain)] {
			continue
		}
		if err = r.Context().Err(); err != nil {
			return out, err
		}
		d := string(a.Domain)
		if covered[d] == nil {
			covered[d] = map[uuid.UUID]bool{}
		}
		for _, id := range a.AssetIds {
			covered[d][id] = true
		}
		group := f.FabricConfigurationGroupResult{DecisionKey: a.DecisionKey, Domain: f.FabricConfigurationGroupResultDomain(d), TargetCount: len(a.AssetIds), State: "generated"}
		// 尚未采用的参数候选没有设备命令；直接保留组级待确认项，不创建空ChangeSet。
		if a.InheritProfileParameters != nil && !*a.InheritProfileParameters && a.Configuration == nil && a.PortDefaults == nil && (a.HostnameFromDeviceName == nil || !*a.HostnameFromDeviceName) && (a.DeviceTargets == nil || len(*a.DeviceTargets) == 0) {
			group.State = "missing_information"
			message := "尚未确认此组设备的配置参数，请在网络规划中确定实施目标。"
			for _, advice := range plan.Implementation.Advice {
				if advice.DecisionKey == a.DecisionKey {
					message = advice.Recommendation
					break
				}
			}
			group.Message = &message
			out.Groups = append(out.Groups, group)
			continue
		}
		childID := uuid.NewSHA1(taskID, []byte(a.DecisionKey))
		// 租约恢复复用已保存工件，不重建配置、不重发任何设备命令。
		change, e := s.changeSetSummary(r.Context(), p, childID)
		if errors.Is(e, iam.Missing) {
			input := f.FabricConfigPreview{WorkspaceRevision: int(workspace.Revision), PlanRevision: int(plan.Revision), ProfileId: a.ProfileId, ProfileRevision: a.ProfileRevision, Targets: []f.FabricConfigTargetInput{}}
			profile, readErr := s.configProfile(r.Context(), p, a.ProfileId, a.ProfileRevision)
			if readErr != nil {
				return out, readErr
			}
			overrides := map[uuid.UUID]f.FabricPlanDeviceTarget{}
			if a.DeviceTargets != nil {
				for _, v := range *a.DeviceTargets {
					overrides[v.AssetId] = v
				}
			}
			for _, asset := range a.AssetIds {
				target := f.FabricConfigTargetInput{AssetId: asset, Port: 22}
				if d == "port" && len(ports[asset]) > 0 {
					ids := ports[asset]
					target.PortIds = &ids
				}
				if v, exists := overrides[asset]; exists && v.PortIds != nil {
					target.PortIds = v.PortIds
				}
				config := planningTargetBase(a, profile)
				if d == "port" && a.PortDefaults != nil {
					configuredPorts := []f.FabricPortConfig{}
					if target.PortIds != nil {
						for _, id := range *target.PortIds {
							var port f.FabricPortConfig
							_ = json.Unmarshal(jsonBytes(a.PortDefaults), &port)
							port.PortId = id
							configuredPorts = append(configuredPorts, port)
						}
					}
					if len(configuredPorts) > 0 {
						config.Ports = &configuredPorts
					}
				}
				if a.HostnameFromDeviceName != nil && *a.HostnameFromDeviceName {
					if config.Baseline == nil {
						config.Baseline = &f.FabricBaselineConfig{}
					}
					config.Baseline.Hostname = nil
				}
				// 设备身份参数只能由明确的逐设备目标提供，不向多台复制模板身份。
				if len(a.AssetIds) > 1 {
					if config.Baseline != nil {
						config.Baseline.Hostname = nil
					}
					if config.Routing != nil {
						config.Routing.RouterId = ""
					}
				}
				if v, exists := overrides[asset]; exists && v.Configuration != nil {
					config = mergeNetworkConfiguration(config, *v.Configuration)
				}
				if d == "port" && (config.Ports == nil || len(*config.Ports) == 0) && profile.PortDefaults != nil && (a.InheritProfileParameters == nil || *a.InheritProfileParameters) && target.PortIds != nil {
					values := []f.FabricPortConfig{}
					for _, id := range *target.PortIds {
						var v f.FabricPortConfig
						_ = json.Unmarshal(jsonBytes(profile.PortDefaults), &v)
						v.PortId = id
						values = append(values, v)
					}
					config.Ports = &values
				}
				target.Configuration = &config
				input.Targets = append(input.Targets, target)
			}
			change, e = s.buildConfigurationPreviewTargets(r, input, childID, true, a.HostnameFromDeviceName != nil && *a.HostnameFromDeviceName)
		}
		if e != nil {
			if r.Context().Err() != nil {
				return out, r.Context().Err()
			}
			group.State = "failed"
			message := e.Error()
			var failure *iam.Failure
			if errors.As(e, &failure) {
				message = failure.Message
			}
			group.Message = &message
		} else {
			group.ChangesetId = &childID
			// 生成工件不等于设备可执行；返回实际目标状态计数供前端准确展示。
			counts := map[string]int{}
			if change.TargetCounts != nil {
				counts = *change.TargetCounts
			}
			if len(change.Targets) > 0 {
				counts = map[string]int{}
				for _, target := range change.Targets {
					counts[string(target.Status)]++
				}
			}
			ready, unchanged, attention := counts["ready"], counts["unchanged"], counts["missing_information"]+counts["unsupported"]+counts["conflict"]+counts["failed"]
			group.ReadyCount, group.UnchangedCount, group.AttentionCount = &ready, &unchanged, &attention
		}
		out.Groups = append(out.Groups, group)
	}
	// 只报告实际缺少目标的设备/域，不把未定义参数的设备伪装成已生成。
	for _, domain := range in.Domains {
		missing := 0
		for _, asset := range planningDomainScope(plan.Implementation, string(domain)) {
			if !covered[string(domain)][asset] {
				missing++
			}
		}
		if missing > 0 {
			message := "该组设备尚未确认此类配置目标，请在网络规划补充后重新生成；其他配置组可以继续实施。"
			out.Groups = append(out.Groups, f.FabricConfigurationGroupResult{DecisionKey: string(domain) + ":unconfigured", Domain: f.FabricConfigurationGroupResultDomain(domain), TargetCount: missing, State: "missing_information", Message: &message})
		}
	}
	return out, nil
}
