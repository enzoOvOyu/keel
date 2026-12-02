package fabric

import (
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"sort"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
)

const legacyPlanScope = "legacy"

func (s *Service) listPlanScopes(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.scope(r, "fabric.read", false); err != nil {
		return err
	}
	var in f.FabricPlanScopeQuery
	if err := iam.Decode(r, &in); err != nil || in.WorkspaceRevision < 1 || in.ExpectedPlanRevision < 0 {
		return iam.Invalid
	}
	var ids []uuid.UUID
	if in.TargetAssetIds != nil {
		ids = *in.TargetAssetIds
		if !validPlanningIDs(ids) {
			return iam.Invalid
		}
	}
	actor := *iam.Current(r)
	workspace, err := s.workspace(r.Context(), actor)
	if err != nil {
		return err
	}
	plan, err := s.plan(r.Context(), workspace)
	if err != nil {
		return err
	}
	if in.WorkspaceRevision != workspace.Revision || in.ExpectedPlanRevision != plan.Revision {
		return iam.Conflict
	}
	out := f.FabricPlanScopes{WorkspaceRevision: workspace.Revision, CmdbRevisionId: workspace.CmdbRevisionId, Scopes: []f.FabricPlanScope{}}
	if in.TargetAssetIds != nil && len(ids) == 0 {
		if _, err := s.CMDB.ReadRevision(r.Context(), actor, workspace.CmdbRevisionId); err != nil {
			return err
		}
	} else {
		assets, err := s.preparationAssets(r.Context(), actor, workspace, ids)
		if err != nil {
			return err
		}
		if in.TargetAssetIds == nil {
			for _, asset := range assets {
				ids = append(ids, asset.CiId)
			}
		} else if len(ids) != len(assets) {
			return taskError("PLAN_NETWORK_SCOPE_REQUIRED", "规划范围只能包含固定输入中的网络设备")
		}
		topology, err := s.readPlanningTopology(r, workspace, ids, assets, plan)
		if err != nil {
			return err
		}
		out.Scopes = topology.planScopes(workspace.WorkspaceId)
	}
	iam.JSON(w, 200, out)
	return nil
}

func validPlanningIDs(ids []uuid.UUID) bool {
	if len(ids) > 20000 {
		return false
	}
	seen := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		if id == uuid.Nil || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

func scopeKeyForGroup(workspace uuid.UUID, group f.FabricReviewNetworkGroup) string {
	parts := []any{"fabric:planning-scope", group.Purpose, group.PlaneName}
	if group.PlaneId != nil {
		parts = []any{"fabric:planning-scope", *group.PlaneId}
	}
	if group.FabricId != nil {
		segment := group.PlaneName
		if group.PlaneId != nil {
			segment = nil
		}
		parts = []any{"fabric:planning-scope", *group.FabricId, group.Purpose, group.PlaneId, segment}
	}
	return uuid.NewSHA1(workspace, jsonBytes(parts)).String()
}

func (t planningTopology) planScopes(workspace uuid.UUID) []f.FabricPlanScope {
	type scopedGroups struct {
		scope   f.FabricPlanScope
		members map[uuid.UUID]bool
	}
	groups := map[string]*scopedGroups{}
	for _, group := range t.NetworkGroups {
		key := scopeKeyForGroup(workspace, group)
		block := groups[key]
		if block == nil {
			block = &scopedGroups{scope: f.FabricPlanScope{
				ScopeKey: key, Purpose: f.FabricPlanScopePurpose(group.Purpose), FabricId: group.FabricId, PlaneId: group.PlaneId, PlaneName: group.PlaneName,
				NetworkGroups: []f.FabricReviewNetworkGroup{},
			}, members: map[uuid.UUID]bool{}}
			groups[key] = block
		}
		block.scope.NetworkGroups = append(block.scope.NetworkGroups, group)
		for _, id := range group.AssetIds {
			block.members[id] = true
		}
	}
	out := make([]f.FabricPlanScope, 0, len(groups))
	for _, block := range groups {
		block.scope.AssetIds = planningIDSet(block.members)
		out = append(out, block.scope)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Purpose != out[j].Purpose {
			return out[i].Purpose < out[j].Purpose
		}
		return out[i].ScopeKey < out[j].ScopeKey
	})
	return out
}

func (t planningTopology) forPlanScope(workspace f.FabricWorkspace, key *string, ids []uuid.UUID, assets []cm.CmdbAsset, plan f.FabricPlan) (planningTopology, error) {
	if key == nil {
		return t, nil
	}
	scopes := t.planScopes(workspace.WorkspaceId)
	index := slices.IndexFunc(scopes, func(scope f.FabricPlanScope) bool { return scope.ScopeKey == *key })
	selected := slices.Clone(ids)
	sortPlanningAssetIDs(selected)
	if index < 0 || !slices.Equal(scopes[index].AssetIds, selected) {
		return planningTopology{}, taskError("PLAN_NETWORK_SCOPE_REQUIRED", "设备与固定输入的网络范围不匹配，请重新选择范围")
	}
	scope := scopes[index]
	out := planningTopology{
		rocePorts: map[planningCoveredPort]bool{}, scope: &scope, NetworkGroups: scope.NetworkGroups, ArchitectureModels: t.ArchitectureModels, bondFacts: t.bondFacts, computeUnits: t.computeUnits, confirmedPlan: t.confirmedPlan,
		networkByDevice: make(map[uuid.UUID]*planningDeviceNetwork, len(ids)),
		legacyRouting:   make(map[uuid.UUID]bool, len(ids)),
	}
	groups := map[string]bool{}
	ports := map[planningCoveredPort]bool{}
	memberCount, routingCount := map[uuid.UUID]int{}, map[uuid.UUID]int{}
	for _, candidate := range scopes {
		for _, id := range candidate.AssetIds {
			memberCount[id]++
		}
		routingIDs := map[uuid.UUID]bool{}
		for _, group := range candidate.NetworkGroups {
			for id, membership := range t.groupMemberships[group.GroupKey] {
				if membership.routing {
					routingIDs[id] = true
				}
			}
		}
		for id := range routingIDs {
			routingCount[id]++
		}
	}
	confirmed := implementationInScope(plan, workspace, key)
	confirmedRouting := routingIntentAssets(confirmed)
	legacyRouting := routingIntentAssets(legacyImplementation(plan, workspace))
	for _, group := range scope.NetworkGroups {
		groups[group.GroupKey] = true
		role := ""
		if group.Role != nil {
			role = *group.Role
		}
		for _, id := range group.AssetIds {
			accepted := t.groupMemberships[group.GroupKey][id]
			device := out.networkByDevice[id]
			if device == nil {
				device = &planningDeviceNetwork{fact: t.networkByDevice[id].fact}
				out.networkByDevice[id] = device
			}
			device.groupKeys = append(device.groupKeys, group.GroupKey)
			device.addMembership(planningNetworkMembership{purpose: string(group.Purpose), role: role})
			device.roce = device.roce || accepted.roce
			safeLegacyRouting := memberCount[id] == 1 || accepted.routing && routingCount[id] == 1
			out.legacyRouting[id] = out.legacyRouting[id] || safeLegacyRouting
			routingIntent := confirmedRouting[id] || confirmed == nil && memberCount[id] == 1 && legacyRouting[id]
			device.routing = device.routing || accepted.routing || device.active(role) && routingIntent
			for _, covered := range accepted.ports {
				if covered.portID != uuid.Nil {
					ports[covered] = true
					if t.rocePorts[covered] {
						out.rocePorts[covered] = true
					}
				}
			}
		}
	}
	for _, check := range t.NetworkFindings {
		if check.GroupKey != nil && groups[*check.GroupKey] {
			out.NetworkFindings = append(out.NetworkFindings, check)
		}
	}
	storageGroups := map[string]bool{}
	for _, link := range t.connectionFacts {
		if ports[planningCoveredPort{link.ID, link.A.PortID}] || ports[planningCoveredPort{link.ID, link.B.PortID}] {
			out.connectionFacts = append(out.connectionFacts, link)
			storageGroups[link.PlanningNetworkGroup] = true
		}
	}
	if scope.Purpose == "storage" {
		for _, group := range t.storageNetworks {
			if storageGroups[group.NetworkGroup] {
				out.storageNetworks = append(out.storageNetworks, group)
			}
		}
	}
	out.summarizePlanningLinks(ids, assets, plan, out.connectionFacts, ports)
	return out, nil
}

func (s *Service) planSelection(r *http.Request, workspace f.FabricWorkspace, plan f.FabricPlan, ids []uuid.UUID, key *string) ([]cm.CmdbAsset, planningTopology, error) {
	if len(ids) == 0 || !validPlanningIDs(ids) || key != nil && (len(*key) == 0 || len(*key) > 64 || *key == legacyPlanScope) {
		return nil, planningTopology{}, iam.Invalid
	}
	assets, err := s.preparationAssets(r.Context(), *iam.Current(r), workspace, ids)
	if err != nil {
		return nil, planningTopology{}, err
	}
	if len(assets) != len(ids) {
		return nil, planningTopology{}, taskError("PLAN_NETWORK_SCOPE_REQUIRED", "规划目标必须是当前输入中的网络设备")
	}
	topology, err := s.readPlanningTopology(r, workspace, ids, assets, plan)
	if err != nil {
		return nil, planningTopology{}, err
	}
	topology, err = topology.forPlanScope(workspace, key, ids, assets, plan)
	return assets, topology, err
}

func routingIntentAssets(impl *f.FabricImplementationPlan) map[uuid.UUID]bool {
	if impl == nil {
		return nil
	}
	ids := map[uuid.UUID]bool{}
	for _, assignment := range impl.Assignments {
		if assignment.Domain != "routing" {
			continue
		}
		if assignment.Configuration != nil && assignment.Configuration.Routing != nil {
			for _, id := range assignment.AssetIds {
				ids[id] = true
			}
		}
		if assignment.DeviceTargets != nil {
			for _, target := range *assignment.DeviceTargets {
				if target.Configuration != nil && target.Configuration.Routing != nil {
					ids[target.AssetId] = true
				}
			}
		}
	}
	return ids
}

func (t planningTopology) decisionRoles(asset cm.CmdbAsset, plan f.FabricPlan) []string {
	if t.scope == nil {
		return planningRoles(asset, plan)
	}
	roles := []string{}
	if device := t.networkByDevice[asset.CiId]; device != nil {
		for _, m := range device.memberships {
			if m.role != "" && !slices.Contains(roles, m.role) {
				roles = append(roles, m.role)
			}
		}
	}
	slices.Sort(roles)
	return roles
}

func (t planningTopology) decisionPlanes(asset cm.CmdbAsset, plan f.FabricPlan) []string {
	if t.scope == nil {
		return planningPlaneNames(asset, plan)
	}
	if nonempty(t.scope.PlaneName) {
		return []string{*t.scope.PlaneName}
	}
	return nil
}

func (t planningTopology) scopePorts(ids []uuid.UUID) *map[string][]uuid.UUID {
	if t.scope == nil {
		return nil
	}
	ports := make(map[string][]uuid.UUID, len(ids))
	for _, id := range ids {
		ports[id.String()] = append([]uuid.UUID{}, t.Ports[id]...)
	}
	return &ports
}

func scopeContainsEffectivePorts(assignment f.FabricPlanAssignment, profile f.FabricConfigProfile, id uuid.UUID, ports []uuid.UUID) bool {
	value := planningTargetBase(assignment, profile).Ports
	if assignment.DeviceTargets != nil {
		for _, target := range *assignment.DeviceTargets {
			if target.AssetId == id && target.Configuration != nil && target.Configuration.Ports != nil {
				value = target.Configuration.Ports
				break
			}
		}
	}
	return value == nil || !slices.ContainsFunc(*value, func(port f.FabricPortConfig) bool {
		return !slices.Contains(ports, port.PortId)
	})
}

func (t planningTopology) planNetworkContext(assets []cm.CmdbAsset, plan f.FabricPlan, preps []f.FabricDevicePreparation, workspace f.FabricWorkspace) f.FabricPlanNetworkContext {
	if t.scope == nil {
		return buildNetworkContext(assets, plan, preps, workspace)
	}
	out := f.FabricPlanNetworkContext{Groups: []f.FabricPlanNetworkGroup{}}
	for _, source := range t.NetworkGroups {
		purpose := string(source.Purpose)
		group := f.FabricPlanNetworkGroup{GroupRef: source.GroupKey, AssetIds: source.AssetIds,
			PlaneName: source.PlaneName, PlanePurpose: &purpose, Roles: []string{}}
		if nonempty(source.Role) {
			group.Roles = []string{*source.Role}
		} else {
			out.UnclassifiedRoleCount += len(source.AssetIds)
		}
		if source.PlaneId == nil && !nonempty(source.PlaneName) {
			out.UnclassifiedPlaneCount += len(source.AssetIds)
		}
		for _, id := range source.AssetIds {
			group.RegisteredPorts += len(t.Ports[id])
		}
		group.ConnectionEndpointCount = group.RegisteredPorts
		out.Groups = append(out.Groups, group)
	}
	return out
}

func implementationInScope(plan f.FabricPlan, workspace f.FabricWorkspace, key *string) *f.FabricImplementationPlan {
	if key == nil {
		return plan.Implementation
	}
	if plan.ScopePlans == nil || plan.WorkspaceRevision != workspace.Revision {
		return nil
	}
	for _, branch := range *plan.ScopePlans {
		if branch.ScopeKey == *key && branch.Implementation.CmdbRevisionId == workspace.CmdbRevisionId {
			return &branch.Implementation
		}
	}
	return nil
}

func legacyImplementation(plan f.FabricPlan, workspace f.FabricWorkspace) *f.FabricImplementationPlan {
	if plan.ScopePlans != nil {
		key := legacyPlanScope
		return implementationInScope(plan, workspace, &key)
	}
	if plan.WorkspaceRevision == workspace.Revision && plan.Implementation != nil && plan.Implementation.CmdbRevisionId == workspace.CmdbRevisionId {
		return plan.Implementation
	}
	return nil
}

func priorPlanForSelection(plan f.FabricPlan, workspace f.FabricWorkspace, key *string, topology planningTopology) f.FabricPlan {
	prior := plan
	prior.Implementation = implementationInScope(plan, workspace, key)
	if prior.Implementation != nil || key == nil {
		return prior
	}
	legacy := legacyImplementation(plan, workspace)
	if legacy == nil {
		return prior
	}
	// 只延续同一固定输入中兼容设备的现场值。旧路由若可能属于多个范围，保留给操作员核对。
	inherited := *legacy
	inherited.Assignments = []f.FabricPlanAssignment{}
	for _, assignment := range legacy.Assignments {
		domain := string(assignment.Domain)
		assignment.AssetIds = slices.DeleteFunc(slices.Clone(assignment.AssetIds), func(id uuid.UUID) bool {
			return topology.networkByDevice[id] == nil || !topology.domainApplicable(domain, id) || domain == "routing" && !topology.legacyRouting[id]
		})
		if len(assignment.AssetIds) == 0 {
			continue
		}
		if assignment.Domain == "port" {
			assignment = scopeLegacyPortOverrides(assignment, topology.Ports)
		} else if assignment.DeviceTargets != nil {
			targets := slices.DeleteFunc(slices.Clone(*assignment.DeviceTargets), func(target f.FabricPlanDeviceTarget) bool {
				return !slices.Contains(assignment.AssetIds, target.AssetId)
			})
			assignment.DeviceTargets = &targets
		}
		inherited.Assignments = append(inherited.Assignments, assignment)
	}
	prior.Implementation = &inherited
	return prior
}

func scopeLegacyPortOverrides(assignment f.FabricPlanAssignment, scopePorts map[uuid.UUID][]uuid.UUID) f.FabricPlanAssignment {
	var groupPorts *[]f.FabricPortConfig
	if assignment.Configuration != nil {
		groupPorts = assignment.Configuration.Ports
		config := *assignment.Configuration
		config.Ports = nil
		assignment.Configuration = &config
	}
	byID := map[uuid.UUID]f.FabricPlanDeviceTarget{}
	if assignment.DeviceTargets != nil {
		for _, target := range *assignment.DeviceTargets {
			byID[target.AssetId] = target
		}
	}
	targets := []f.FabricPlanDeviceTarget{}
	for _, id := range assignment.AssetIds {
		target := byID[id]
		target.AssetId = id
		ports := scopePorts[id]
		if target.PortIds != nil && len(*target.PortIds) > 0 {
			kept := slices.DeleteFunc(slices.Clone(*target.PortIds), func(port uuid.UUID) bool { return !slices.Contains(ports, port) })
			target.PortIds = nil
			if len(kept) > 0 {
				target.PortIds = &kept
			}
		}
		values := groupPorts
		config := f.FabricNetworkConfiguration{}
		if target.Configuration != nil {
			config = *target.Configuration
			if config.Ports != nil {
				values = config.Ports
			}
		}
		if values != nil {
			kept := slices.DeleteFunc(slices.Clone(*values), func(port f.FabricPortConfig) bool { return !slices.Contains(ports, port.PortId) })
			config.Ports = nil
			if len(kept) > 0 {
				config.Ports = &kept
			}
		}
		if config.Ports != nil {
			target.Configuration = &config
		} else {
			target.Configuration = nil
		}
		if target.PortIds != nil || target.Configuration != nil {
			targets = append(targets, target)
		}
	}
	assignment.DeviceTargets = nil
	if len(targets) > 0 {
		assignment.DeviceTargets = &targets
	}
	return assignment
}

func planningIDSet(set map[uuid.UUID]bool) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	sortPlanningAssetIDs(ids)
	return ids
}

func scopedDecisionPrefix(scope *f.FabricPlanScope) string {
	if scope == nil {
		return ""
	}
	return scope.ScopeKey + ":"
}

func residualImplementation(original f.FabricImplementationPlan, keep func(uuid.UUID) bool) f.FabricImplementationPlan {
	impl := original
	filter := func(ids []uuid.UUID) []uuid.UUID {
		return slices.DeleteFunc(slices.Clone(ids), func(id uuid.UUID) bool { return !keep(id) })
	}
	impl.TargetAssetIds = filter(original.TargetAssetIds)
	if slices.Equal(impl.TargetAssetIds, original.TargetAssetIds) {
		return impl
	}
	if original.DomainScopes != nil {
		domains := make(map[string][]uuid.UUID, len(*original.DomainScopes))
		for domain, ids := range *original.DomainScopes {
			domains[domain] = append([]uuid.UUID{}, filter(ids)...)
		}
		impl.DomainScopes = &domains
	}
	impl.Assignments = []f.FabricPlanAssignment{}
	keys := map[string]bool{}
	for _, assignment := range original.Assignments {
		assignment.AssetIds = filter(assignment.AssetIds)
		if len(assignment.AssetIds) == 0 {
			continue
		}
		if assignment.DeviceTargets != nil {
			devices := slices.DeleteFunc(slices.Clone(*assignment.DeviceTargets), func(target f.FabricPlanDeviceTarget) bool {
				return !keep(target.AssetId)
			})
			assignment.DeviceTargets = &devices
		}
		keys[assignment.DecisionKey] = true
		impl.Assignments = append(impl.Assignments, assignment)
	}
	impl.Advice = append([]f.FabricPlanAdvice{}, slices.DeleteFunc(slices.Clone(original.Advice), func(advice f.FabricPlanAdvice) bool {
		return !keys[advice.DecisionKey]
	})...)
	if original.AddressTargets != nil {
		addresses := slices.DeleteFunc(slices.Clone(*original.AddressTargets), func(target f.FabricDeviceAddressTarget) bool {
			return !keep(target.AssetId)
		})
		impl.AddressTargets = &addresses
	}
	impl.ImplementationReview = nil
	impl.NetworkContext = nil
	impl.ScopedPortIds = nil
	impl.Summary = fmt.Sprintf("保留原方案的 %d 台网络设备", len(impl.TargetAssetIds))
	return impl
}

func nextScopedImplementations(previous f.FabricPlan, workspace f.FabricWorkspace, scope *f.FabricPlanScope, impl *f.FabricImplementationPlan, revision int64) []f.FabricScopedImplementation {
	branches := []f.FabricScopedImplementation{}
	if previous.WorkspaceRevision == workspace.Revision {
		if previous.ScopePlans != nil {
			branches = slices.Clone(*previous.ScopePlans)
		} else if scope != nil && previous.Implementation != nil && previous.Implementation.CmdbRevisionId == workspace.CmdbRevisionId {
			branches = append(branches, f.FabricScopedImplementation{ScopeKey: legacyPlanScope, PlanRevision: previous.Revision, Implementation: *previous.Implementation})
		}
	}
	key := legacyPlanScope
	if scope != nil {
		key = scope.ScopeKey
	}
	next := make([]f.FabricScopedImplementation, 0, len(branches)+1)
	for _, branch := range branches {
		if branch.ScopeKey == key {
			continue
		}
		// 无端接的旧角色范围在确认有 Fabric 身份的同用途方案后，只保留尚未归属的设备。
		roleFallback := scope != nil && scope.FabricId != nil && branch.Scope != nil &&
			branch.Scope.Purpose == scope.Purpose && branch.Scope.FabricId == nil &&
			branch.Scope.PlaneId == nil && !nonempty(branch.Scope.PlaneName) &&
			len(branch.Scope.NetworkGroups) > 0 && !slices.ContainsFunc(branch.Scope.NetworkGroups, func(g f.FabricReviewNetworkGroup) bool {
			return g.ConnectionCount != 0
		})
		if scope != nil && (branch.ScopeKey == legacyPlanScope || roleFallback) {
			selected := make(map[uuid.UUID]bool, len(scope.AssetIds))
			for _, id := range scope.AssetIds {
				selected[id] = true
			}
			keep := func(id uuid.UUID) bool { return !selected[id] }
			branch.Implementation = residualImplementation(branch.Implementation, keep)
			if roleFallback && len(branch.Implementation.TargetAssetIds) != len(branch.Scope.AssetIds) {
				rest := *branch.Scope
				rest.AssetIds = branch.Implementation.TargetAssetIds
				rest.NetworkGroups = nil
				for _, group := range branch.Scope.NetworkGroups {
					group.AssetIds = slices.DeleteFunc(slices.Clone(group.AssetIds), func(id uuid.UUID) bool { return selected[id] })
					if len(group.AssetIds) > 0 {
						rest.NetworkGroups = append(rest.NetworkGroups, group)
					}
				}
				branch.Scope = &rest
			}
			if len(branch.Implementation.TargetAssetIds) == 0 {
				continue
			}
		}
		next = append(next, branch)
	}
	if impl != nil {
		next = append(next, f.FabricScopedImplementation{ScopeKey: key, Scope: scope, PlanRevision: revision, Implementation: *impl})
	}
	sort.Slice(next, func(i, j int) bool { return next[i].ScopeKey < next[j].ScopeKey })
	return next
}

func aggregateScopedImplementations(branches []f.FabricScopedImplementation, cmdbRevision uuid.UUID) *f.FabricImplementationPlan {
	if len(branches) == 0 {
		return nil
	}
	if len(branches) == 1 {
		out := branches[0].Implementation
		return &out
	}
	out := f.FabricImplementationPlan{CmdbRevisionId: cmdbRevision, Assignments: []f.FabricPlanAssignment{},
		Advice: []f.FabricPlanAdvice{}, References: []f.FabricKnowledgeReference{}, AiStatus: "not_requested"}
	devices := map[uuid.UUID]bool{}
	domains := map[string]map[uuid.UUID]bool{}
	addresses := map[uuid.UUID]f.FabricDeviceAddressTarget{}
	references := map[uuid.UUID]bool{}
	for _, branch := range branches {
		impl := branch.Implementation
		for _, id := range impl.TargetAssetIds {
			devices[id] = true
		}
		for _, domain := range impl.Domains {
			key := string(domain)
			if domains[key] == nil {
				domains[key] = map[uuid.UUID]bool{}
			}
			for _, id := range planningDomainScope(&impl, key) {
				domains[key][id] = true
			}
		}
		out.Assignments = append(out.Assignments, impl.Assignments...)
		out.Advice = append(out.Advice, impl.Advice...)
		for _, ref := range impl.References {
			if !references[ref.ChunkId] {
				out.References = append(out.References, ref)
				references[ref.ChunkId] = true
			}
		}
		if impl.AddressTargets != nil {
			for _, entry := range *impl.AddressTargets {
				if prev, found := addresses[entry.AssetId]; !found || entry.PreparationRevision > prev.PreparationRevision {
					addresses[entry.AssetId] = entry
				}
			}
		}
		if impl.AiStatus == "applied" || out.AiStatus == "not_requested" && impl.AiStatus == "unavailable" {
			out.AiStatus = impl.AiStatus
		}
	}
	out.TargetAssetIds = planningIDSet(devices)
	domainScopes := map[string][]uuid.UUID{}
	for _, name := range []string{"baseline", "port", "routing", "roce"} {
		if members, found := domains[name]; found {
			out.Domains = append(out.Domains, f.FabricImplementationPlanDomains(name))
			domainScopes[name] = planningIDSet(members)
		}
	}
	out.DomainScopes = &domainScopes
	targets := []f.FabricDeviceAddressTarget{}
	for _, id := range out.TargetAssetIds {
		if target, ok := addresses[id]; ok {
			targets = append(targets, target)
		}
	}
	out.AddressTargets = &targets
	out.Summary = fmt.Sprintf("已确认 %d 个方案范围，覆盖 %d 台网络设备", len(branches), len(out.TargetAssetIds))
	return &out
}

func samePlanImplementation(a, b *f.FabricImplementationPlan) bool {
	return reflect.DeepEqual(a, b)
}

func sameScopePlanIntent(previous f.FabricPlan, in f.FabricPlanWrite) bool {
	return reflect.DeepEqual(previous.Planes, in.Planes) && reflect.DeepEqual(previous.Devices, in.Devices) &&
		reflect.DeepEqual(previous.Groups, in.Groups) && reflect.DeepEqual(previous.PortIntents, in.PortIntents)
}

func overlapsPlanScopes(branches []f.FabricScopedImplementation, impl *f.FabricImplementationPlan) bool {
	if impl == nil {
		return false
	}
	targets := make(map[uuid.UUID]bool, len(impl.TargetAssetIds))
	for _, id := range impl.TargetAssetIds {
		targets[id] = true
	}
	for _, branch := range branches {
		if branch.ScopeKey != legacyPlanScope && slices.ContainsFunc(branch.Implementation.TargetAssetIds, func(id uuid.UUID) bool { return targets[id] }) {
			return true
		}
	}
	return false
}

func (s *Service) refreshPlanScopeAddresses(r *http.Request, actor iam.Principal, workspace f.FabricWorkspace, branches []f.FabricScopedImplementation, revision int64) ([]f.FabricScopedImplementation, error) {
	impl := aggregateScopedImplementations(branches, workspace.CmdbRevisionId)
	if impl == nil {
		return branches, nil
	}
	assets, err := s.preparationAssets(r.Context(), actor, workspace, impl.TargetAssetIds)
	if err != nil {
		return nil, err
	}
	if len(assets) != len(impl.TargetAssetIds) {
		return nil, iam.Denied
	}
	preps, err := s.planPreparation(r, actor, workspace, assets)
	if err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]f.FabricDevicePreparation, len(preps))
	addressScope := map[uuid.UUID][]f.FabricInterfaceAddressTarget{}
	for _, prep := range preps {
		byID[prep.AssetId] = prep
		if prep.Addressing != nil {
			addressScope[prep.AssetId] = *prep.Addressing
		}
	}
	if err := validateAddressConflicts(addressScope); err != nil {
		return nil, err
	}
	updated := slices.Clone(branches)
	for i := range updated {
		branch := &updated[i]
		selected := make([]f.FabricDevicePreparation, 0, len(branch.Implementation.TargetAssetIds))
		for _, id := range branch.Implementation.TargetAssetIds {
			selected = append(selected, byID[id])
		}
		before := branch.Implementation
		captureAddressTargets(&branch.Implementation, selected)
		refreshScopedManagementChecks(&branch.Implementation, selected)
		if !samePreparedAddresses(before.AddressTargets, branch.Implementation.AddressTargets) ||
			!reflect.DeepEqual(before.ImplementationReview, branch.Implementation.ImplementationReview) {
			branch.PlanRevision = revision
		}
	}
	return updated, nil
}

func samePreparedAddresses(a, b *[]f.FabricDeviceAddressTarget) bool {
	byID := func(targets *[]f.FabricDeviceAddressTarget) map[uuid.UUID]f.FabricDeviceAddressTarget {
		out := map[uuid.UUID]f.FabricDeviceAddressTarget{}
		if targets != nil {
			for _, target := range *targets {
				out[target.AssetId] = target
			}
		}
		return out
	}
	return reflect.DeepEqual(byID(a), byID(b))
}

func refreshScopedManagementChecks(impl *f.FabricImplementationPlan, preps []f.FabricDevicePreparation) {
	if impl.ImplementationReview == nil {
		return
	}
	review := *impl.ImplementationReview
	review.Checks = slices.DeleteFunc(slices.Clone(review.Checks), func(check f.FabricPlanFinding) bool {
		return check.Code == f.MissingManagementAddress
	})
	var missing []uuid.UUID
	for _, prep := range preps {
		if nonempty(prep.ManagementHost) || prep.Addressing != nil && slices.ContainsFunc(*prep.Addressing, func(address f.FabricInterfaceAddressTarget) bool {
			return address.Purpose == "management"
		}) {
			continue
		}
		missing = append(missing, prep.AssetId)
	}
	if len(missing) > 0 {
		sortPlanningAssetIDs(missing)
		review.Checks = append(review.Checks, f.FabricPlanFinding{Code: f.MissingManagementAddress, AssetIds: missing})
	}
	sort.SliceStable(review.Checks, func(i, j int) bool { return review.Checks[i].Code < review.Checks[j].Code })
	impl.ImplementationReview = &review
	impl.Advice = slices.Clone(impl.Advice)
	for i := range impl.Advice {
		if impl.Advice[i].FindingCodes != nil {
			codes := slices.Clone(*impl.Advice[i].FindingCodes)
			impl.Advice[i].FindingCodes = &codes
		}
	}
	prunePlanningAdviceFindings(impl, nil)
}

func validScopeDecision(key string, t planningTopology) bool {
	prefix := scopedDecisionPrefix(t.scope)
	return prefix == "" || strings.HasPrefix(key, prefix) && len(key) > len(prefix)
}
