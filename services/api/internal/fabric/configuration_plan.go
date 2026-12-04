package fabric

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"

	"github.com/google/uuid"
	"keel/services/api/internal/cmdb"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
)

type configurationCompilation struct {
	domains   []string
	profiles  map[uuid.UUID][]f.FabricConfigProfile
	conflicts map[uuid.UUID]bool
	names     map[uuid.UUID]bool
	issues    map[uuid.UUID][]f.FabricConfigurationIssue
	compute   map[uuid.UUID]computeRoutingScope
}

// 配置域是编制单元，交换机才是执行单元；整个范围只生成一个不可变工件。
func (s *Service) buildPlanConfiguration(r *http.Request, in f.FabricConfigurationPlanRequest, taskID uuid.UUID) (out f.FabricConfigurationPlanResult, err error) {
	if _, err = s.scope(r, "fabric.configure", true); err != nil {
		return
	}
	p := *iam.Current(r)
	id := uuid.NewSHA1(taskID, []byte("device-configuration"))
	// 工件已原子保存后，即便项目又有新规划，租约恢复也返回原固定版本，不能重建。
	if existing, e := s.changeSetSummary(r.Context(), p, id); e == nil {
		if int64(existing.WorkspaceRevision) != in.WorkspaceRevision || int64(existing.PlanRevision) != in.PlanRevision {
			return out, iam.Conflict
		}
		count := 0
		if existing.TargetCount != nil {
			count = *existing.TargetCount
		}
		return f.FabricConfigurationPlanResult{ChangesetId: &id, WorkspaceRevision: in.WorkspaceRevision, PlanRevision: in.PlanRevision, TargetCount: count, Groups: []f.FabricConfigurationGroupResult{}}, nil
	} else if !errors.Is(e, iam.Missing) {
		return out, e
	}
	w, err := s.workspace(r.Context(), p)
	if err != nil {
		return
	}
	plan, err := s.plan(r.Context(), w)
	if err != nil {
		return
	}
	if w.Revision != in.WorkspaceRevision || plan.Revision != in.PlanRevision || plan.WorkspaceRevision != w.Revision {
		return out, iam.Conflict
	}
	if plan.Implementation == nil {
		return out, taskError("CONFIGURATION_PLAN_REQUIRED", "请先确认网络规划，再生成交换机配置")
	}
	impl := plan.Implementation
	targetIDs, implementations, err := configurationPlanScope(plan, w.CmdbRevisionId, in.ScopeKey)
	if err != nil {
		return out, err
	}
	targets := make(map[uuid.UUID]bool, len(targetIDs))
	for _, id := range targetIDs {
		targets[id] = true
	}
	compilation := &configurationCompilation{profiles: map[uuid.UUID][]f.FabricConfigProfile{}, conflicts: map[uuid.UUID]bool{}, names: map[uuid.UUID]bool{}, issues: map[uuid.UUID][]f.FabricConfigurationIssue{}}
	compilation.compute = computeRoutingScopes(plan, w.CmdbRevisionId, targets)
	domains := map[string]bool{}
	for _, d := range in.Domains {
		if domains[string(d)] || !slices.ContainsFunc(impl.Domains, func(v f.FabricImplementationPlanDomains) bool { return string(v) == string(d) }) {
			return out, iam.Invalid
		}
		domains[string(d)] = true
		compilation.domains = append(compilation.domains, string(d))
	}
	if len(domains) == 0 {
		return out, iam.Invalid
	}
	out = f.FabricConfigurationPlanResult{WorkspaceRevision: w.Revision, PlanRevision: plan.Revision, TargetCount: len(targetIDs), Groups: []f.FabricConfigurationGroupResult{}}
	legacyIDs := map[uuid.UUID]bool{}
	for _, implementation := range implementations {
		if implementation.ScopedPortIds != nil || !domains["port"] {
			continue
		}
		for _, assignment := range implementation.Assignments {
			if assignment.Domain == "port" && assignment.PortSelectionSource != nil {
				for _, asset := range assignment.AssetIds {
					if targets[asset] {
						legacyIDs[asset] = true
					}
				}
			}
		}
	}
	legacyPorts := map[uuid.UUID][]uuid.UUID{}
	if len(legacyIDs) > 0 {
		connected := make([]uuid.UUID, 0, len(legacyIDs))
		for id := range legacyIDs {
			connected = append(connected, id)
		}
		legacyPorts, err = s.connectedPlanningPorts(r, w, connected)
		if err != nil {
			return out, err
		}
	}
	explicitPorts := map[uuid.UUID][]uuid.UUID{}
	if plan.PortIntents != nil {
		for _, v := range *plan.PortIntents {
			if targets[v.AssetId] && !slices.Contains(explicitPorts[v.AssetId], v.PortId) {
				explicitPorts[v.AssetId] = append(explicitPorts[v.AssetId], v.PortId)
			}
		}
	}
	for asset, ids := range explicitPorts {
		legacyPorts[asset] = ids
	}
	configs := map[uuid.UUID]*scopedDeviceConfiguration{}
	covered := map[string]map[uuid.UUID]bool{}
	type profileVersion struct {
		id       uuid.UUID
		revision int
	}
	profiles := map[profileVersion]f.FabricConfigProfile{}
	var anchor *f.FabricConfigProfile
	for _, implementation := range implementations {
		for _, a := range implementation.Assignments {
			domain := string(a.Domain)
			if !domains[domain] || !slices.ContainsFunc(a.AssetIds, func(id uuid.UUID) bool { return targets[id] }) {
				continue
			}
			if err = r.Context().Err(); err != nil {
				return out, err
			}
			key := profileVersion{a.ProfileId, a.ProfileRevision}
			profile, ok := profiles[key]
			if !ok {
				profile, err = s.configProfile(r.Context(), p, a.ProfileId, a.ProfileRevision)
				if err != nil {
					return out, err
				}
				profiles[key] = profile
			}
			if anchor == nil {
				copy := profile
				anchor = &copy
			}
			if covered[domain] == nil {
				covered[domain] = map[uuid.UUID]bool{}
			}
			group := f.FabricConfigurationGroupResult{DecisionKey: a.DecisionKey, Domain: f.FabricConfigurationGroupResultDomain(domain), State: "generated"}
			missing := 0
			for _, asset := range a.AssetIds {
				if !targets[asset] {
					continue
				}
				group.TargetCount++
				covered[domain][asset] = true
				ports := legacyPorts[asset]
				if implementation.ScopedPortIds != nil {
					ports = (*implementation.ScopedPortIds)[asset.String()]
				}
				config, name, issue := assignmentDeviceConfiguration(a, profile, asset, ports)
				if issue == "" && implementation.ImplementationReview != nil && config.Routing != nil && len(config.Routing.Peers) == 0 {
					issue = "缺少已确认的 BGP 邻居。可先实施该设备的其他配置域"
				}
				if previous := compilation.profiles[asset]; len(previous) > 0 && (profile.Adapter != previous[0].Adapter || profile.NosVersionPrefix != previous[0].NosVersionPrefix) {
					compilation.conflicts[asset] = true
					issue = "同一设备的配置域使用了不同的 NOS 适配器或版本，请核对该设备的配置来源"
				}
				if issue != "" {
					missing++
					compilation.issues[asset] = append(compilation.issues[asset], f.FabricConfigurationIssue{Domain: f.FabricConfigurationIssueDomain(domain), Code: "CONFIGURATION_INPUT_REQUIRED", Message: issue})
					continue
				}
				if configs[asset] == nil {
					configs[asset] = &scopedDeviceConfiguration{}
				}
				problems := configs[asset].add(domain, config)
				if len(problems) > 0 {
					missing++
				}
				for _, problem := range problems {
					compilation.issues[asset] = append(compilation.issues[asset], f.FabricConfigurationIssue{
						Domain: f.FabricConfigurationIssueDomain(domain), Code: "CONFIGURATION_SCOPE_CONFLICT", Message: problem,
					})
				}
				compilation.names[asset] = compilation.names[asset] || name
				compilation.profiles[asset] = append(compilation.profiles[asset], profile)
			}
			if missing == group.TargetCount {
				group.State = "missing_information"
			}
			attention := missing
			group.AttentionCount = &attention
			out.Groups = append(out.Groups, group)
		}
	}
	if anchor == nil {
		return out, taskError("CONFIGURATION_TARGETS_REQUIRED", "当前规划尚无可用的配置来源，请在网络规划中补充实施参数")
	}
	for domain := range domains {
		for _, asset := range planningDomainScope(impl, domain) {
			if targets[asset] && !covered[domain][asset] {
				compilation.issues[asset] = append(compilation.issues[asset], f.FabricConfigurationIssue{Domain: f.FabricConfigurationIssueDomain(domain), Code: "CONFIGURATION_TARGET_MISSING", Message: domainMissingMessage(domain)})
			}
		}
	}
	input := f.FabricConfigPreview{WorkspaceRevision: int(w.Revision), PlanRevision: int(plan.Revision), ProfileId: anchor.ProfileId, ProfileRevision: anchor.Revision, Targets: []f.FabricConfigTargetInput{}}
	addresses := map[uuid.UUID][]f.FabricInterfaceAddressTarget{}
	routingScope := map[uuid.UUID]bool{}
	if domains["routing"] {
		for _, asset := range planningDomainScope(impl, "routing") {
			routingScope[asset] = true
		}
	}
	if impl.AddressTargets != nil {
		for _, target := range *impl.AddressTargets {
			if !targets[target.AssetId] {
				continue
			}
			for _, address := range target.Addressing {
				if domains["baseline"] && address.Purpose == "management" ||
					routingScope[target.AssetId] && address.Purpose == "loopback" ||
					domains["port"] && address.Purpose == "interface" {
					addresses[target.AssetId] = append(addresses[target.AssetId], address)
				}
			}
		}
	}
	for _, asset := range targetIDs {
		config := configs[asset].configuration()
		if values := addresses[asset]; len(values) > 0 {
			config.Addressing = &values
		}
		input.Targets = append(input.Targets, f.FabricConfigTargetInput{AssetId: asset, Configuration: &config})
	}
	_, err = s.buildConfigurationPreviewOptions(r, input, id, true, false, compilation)
	if err != nil {
		return out, err
	}
	out.ChangesetId = &id
	return
}

func domainMissingMessage(domain string) string {
	switch domain {
	case "baseline":
		return "尚未确定该设备的初始化参数"
	case "port":
		return "尚未确定要配置的端口及端口参数"
	case "routing":
		return "尚未提供路由方案所需的VRF、ASN、Router ID及明确邻居参数"
	case "roce":
		return "尚未编制该设备的无损网络参数"
	}
	return "尚未确定配置参数"
}

func assignmentDeviceConfiguration(a f.FabricPlanAssignment, p f.FabricConfigProfile, asset uuid.UUID, ports []uuid.UUID) (c f.FabricNetworkConfiguration, name bool, issue string) {
	_ = json.Unmarshal(jsonBytes(planningTargetBase(a, p)), &c)
	if a.HostnameFromDeviceName != nil && *a.HostnameFromDeviceName {
		name = true
		if c.Baseline == nil {
			c.Baseline = &f.FabricBaselineConfig{}
		}
		c.Baseline.Hostname = nil
	}
	if len(a.AssetIds) > 1 {
		if c.Baseline != nil {
			c.Baseline.Hostname = nil
		}
		if c.Routing != nil {
			c.Routing.RouterId = ""
		}
	}
	if a.DeviceTargets != nil {
		for _, v := range *a.DeviceTargets {
			if v.AssetId == asset {
				if v.PolicyConflict != nil {
					return c, name, *v.PolicyConflict
				}
				if v.PortIds != nil {
					ports = *v.PortIds
				}
				if v.Configuration != nil {
					c = mergeNetworkConfiguration(c, *v.Configuration)
				}
			}
		}
	}
	if a.Domain == "port" && (c.Ports == nil || len(*c.Ports) == 0) {
		defaults := a.PortDefaults
		if defaults == nil && (a.InheritProfileParameters == nil || *a.InheritProfileParameters) {
			defaults = p.PortDefaults
		}
		if defaults == nil || len(ports) == 0 {
			return c, name, "缺少明确的端接端口或端口策略；该设备的其他配置仍可生成"
		}
		values := []f.FabricPortConfig{}
		for _, id := range ports {
			var value f.FabricPortConfig
			_ = json.Unmarshal(jsonBytes(defaults), &value)
			value.PortId = id
			values = append(values, value)
		}
		c.Ports = &values
	}
	if validateConfigurationDomain(string(a.Domain), c) != nil {
		return c, name, domainMissingMessage(string(a.Domain))
	}
	if a.Domain == "routing" {
		if _, e := configurationCommands(c, nil); e != nil {
			return c, name, domainMissingMessage("routing")
		}
	}
	return
}

// 先拆分现场已识别的父口，再通过发现把实际子口绑定回规划 CI。
func stageCumulusBreakout(config f.FabricNetworkConfiguration, current cmdb.NetworkConfigurationState, cages map[uuid.UUID]cmdb.FabricBreakoutCage, target *f.FabricConfigTarget) f.FabricNetworkConfiguration {
	if config.Ports == nil || len(cages) == 0 {
		return config
	}
	positions := make(map[uuid.UUID]int, len(*config.Ports))
	for index, port := range *config.Ports {
		positions[port.PortId] = index
	}
	ports := slices.Clone(*config.Ports)
	deferred := map[uuid.UUID]bool{}
	for _, port := range *config.Ports {
		if _, observed := current.PortNames[port.PortId]; observed {
			continue
		}
		cage, planned := cages[port.PortId]
		if !planned || current.PortNames[cage.ParentPortID] == "" {
			continue
		}
		mode := f.FabricPortConfigBreakout(strconv.Itoa(cage.ChannelCount) + "x")
		index, exists := positions[cage.ParentPortID]
		if exists {
			explicit := ports[index]
			if explicit.Breakout == nil || *explicit.Breakout != mode ||
				explicit != (f.FabricPortConfig{PortId: cage.ParentPortID, Breakout: explicit.Breakout}) {
				continue
			}
		} else {
			positions[cage.ParentPortID] = len(ports)
			ports = append(ports, f.FabricPortConfig{PortId: cage.ParentPortID, Breakout: &mode})
		}
		deferred[port.PortId] = true
	}
	if len(deferred) > 0 {
		ports = slices.DeleteFunc(ports, func(port f.FabricPortConfig) bool { return deferred[port.PortId] })
		config.Ports = &ports
		appendConfigurationIssue(target, "port", "BREAKOUT_REDISCOVERY_REQUIRED",
			"父口拆分后重新发现此设备，再生成 "+strconv.Itoa(len(deferred))+" 个子端口的配置")
	}
	return config
}

func appendConfigurationIssue(target *f.FabricConfigTarget, domain, code, message string) {
	issues := []f.FabricConfigurationIssue{}
	if target.ModuleIssues != nil {
		issues = *target.ModuleIssues
	}
	issues = append(issues, f.FabricConfigurationIssue{Domain: f.FabricConfigurationIssueDomain(domain), Code: code, Message: message})
	target.ModuleIssues = &issues
}

// 单个模块参数错误只省略该模块，不丢掉同一设备已完整的初始化/端口/QoS配置。
func compileDeviceModules(config f.FabricNetworkConfiguration, names map[uuid.UUID]string, target *f.FabricConfigTarget) (valid f.FabricNetworkConfiguration, commands [][]string) {
	return compileDeviceModulesFor(cumulusAdapter, config, names, target)
}

func compileDeviceModulesFor(adapter string, config f.FabricNetworkConfiguration, names map[uuid.UUID]string, target *f.FabricConfigTarget) (valid f.FabricNetworkConfiguration, commands [][]string) {
	commands = [][]string{}
	compile := configurationCompiler(adapter)
	if config.Addressing != nil {
		lines, e := compile(f.FabricNetworkConfiguration{Addressing: config.Addressing}, names)
		if e == nil {
			valid.Addressing = config.Addressing
			commands = append(commands, lines...)
		} else {
			appendConfigurationIssue(target, "routing", "INVALID_ADDRESS_TARGET", e.Error())
		}
	}
	modules := []struct {
		domain string
		config f.FabricNetworkConfiguration
	}{{"baseline", f.FabricNetworkConfiguration{Baseline: config.Baseline}}, {"port", f.FabricNetworkConfiguration{Ports: config.Ports}}, {"routing", f.FabricNetworkConfiguration{Routing: config.Routing}}, {"roce", f.FabricNetworkConfiguration{Roce: config.Roce}}}
	for _, module := range modules {
		if validateConfigurationDomain(module.domain, module.config) != nil {
			continue
		}
		if module.domain == "port" {
			ports, missing := []f.FabricPortConfig{}, 0
			for _, port := range *module.config.Ports {
				if names[port.PortId] == "" {
					missing++
					continue
				}
				ports = append(ports, port)
			}
			if missing > 0 {
				appendConfigurationIssue(target, "port", "CONFIG_PORT_IDENTITY_MISSING",
					strconv.Itoa(missing)+" 个规划端口尚未与现场接口对应，请重新发现设备")
			}
			if len(ports) == 0 {
				continue
			}
			module.config.Ports = &ports
		}
		lines, e := compile(module.config, names)
		if e != nil {
			appendConfigurationIssue(target, module.domain, "CONFIGURATION_MODULE_INCOMPLETE", e.Error())
			continue
		}
		valid = mergeNetworkConfiguration(valid, module.config)
		commands = append(commands, lines...)
	}
	return
}

// 旧工件和单 Profile 预览继续使用批次绑定。
func (c *configurationCompilation) adapterFor(asset uuid.UUID, fallback f.FabricConfigProfile) f.FabricConfigProfile {
	if c != nil && len(c.profiles[asset]) > 0 {
		return c.profiles[asset][0]
	}
	return fallback
}
