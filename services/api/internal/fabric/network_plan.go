package fabric

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	k "keel/services/api/internal/kickoffclient"
	"net/http"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"keel/services/api/internal/cmdb"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ports"
)

func planningRoles(a cm.CmdbAsset, plan f.FabricPlan) []string {
	roles := []string{}
	if nonempty(a.DeviceRole) {
		roles = append(roles, *a.DeviceRole)
	} else if a.SourceDetails != nil && nonempty(a.SourceDetails.DeviceRole) {
		roles = append(roles, *a.SourceDetails.DeviceRole)
	}
	for _, v := range plan.Devices {
		if v.AssetId == a.CiId && !slices.Contains(roles, v.Role) {
			roles = append(roles, v.Role)
		}
	}
	sort.Strings(roles)
	return roles
}
func profileApplies(profile f.FabricConfigProfile, a cm.CmdbAsset, plan f.FabricPlan) bool {
	return profileAppliesToRoles(profile, a, planningRoles(a, plan), nil)
}

func profileAppliesToRoles(profile f.FabricConfigProfile, a cm.CmdbAsset, roles []string, scope *f.FabricPlanScope) bool {
	if (a.AssetType != "switch" && a.AssetType != "router") || profile.Status != "published" {
		return false
	}
	if len(profile.ModelRevisionIds) > 0 && (a.ModelRevisionId == nil || !slices.Contains(profile.ModelRevisionIds, *a.ModelRevisionId)) {
		return false
	}
	if len(profile.Roles) > 0 {
		for _, role := range roles {
			if slices.ContainsFunc(profile.Roles, func(v string) bool {
				if v == role || scope != nil && planningNetworkTerm(v) == role {
					return true
				}
				tier := planningComputeTier(v)
				return scope != nil && string(scope.Purpose) == planningCompute && tier != "" && tier == planningComputeTier(role) &&
					planningReservedRole(v) == planningReservedRole(role)
			}) {
				return true
			}
		}
		return false
	}
	return true
}
func (s *Service) publishedPlanningProfiles(ctx context.Context, p iam.Principal, previous f.FabricPlan) ([]f.FabricConfigProfile, error) {
	ids := []uuid.UUID{}
	revisions := []int64{}
	seen := map[string]bool{}
	if previous.Implementation != nil {
		for _, a := range previous.Implementation.Assignments {
			key := a.ProfileId.String() + ":" + strconv.Itoa(a.ProfileRevision)
			if !seen[key] {
				seen[key] = true
				ids = append(ids, a.ProfileId)
				revisions = append(revisions, int64(a.ProfileRevision))
			}
		}
	}
	rows, e := s.IAM.Pool.Query(ctx, `SELECT `+configProfileJSON+` FROM(
 (SELECT DISTINCT ON(p.profile_id)p.* FROM fabric.config_profile_revision p JOIN fabric.config_profile_publication pub USING(profile_id,revision) WHERE p.tenant_id=$1 AND p.project_id=$2 ORDER BY p.profile_id,p.revision DESC)
 UNION SELECT p.* FROM fabric.config_profile_revision p JOIN fabric.config_profile_publication pub USING(profile_id,revision) JOIN unnest($3::uuid[],$4::bigint[]) pinned(id,revision) ON pinned.id=p.profile_id AND pinned.revision=p.revision WHERE p.tenant_id=$1 AND p.project_id=$2
 )p ORDER BY p.profile_id,p.revision DESC`, p.TenantID, p.ProjectID, ids, revisions)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []f.FabricConfigProfile{}
	for rows.Next() {
		var raw []byte
		var v f.FabricConfigProfile
		if e = rows.Scan(&raw); e != nil {
			return nil, e
		}
		if e = json.Unmarshal(raw, &v); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (topology planningTopology) domainApplicable(domain string, id uuid.UUID) bool {
	if device := topology.networkByDevice[id]; device != nil && device.preparationOnly {
		return false
	}
	switch domain {
	case "routing":
		return topology.routingApplicable(id)
	case "roce":
		return topology.roceApplicable(id)
	default:
		return true
	}
}

func buildScopedPlanDecisions(assets []cm.CmdbAsset, previous f.FabricPlan, domains []f.FabricGeneratePlanDomains, profiles []f.FabricConfigProfile, w f.FabricWorkspace, choices []f.FabricPlanChoice, topology planningTopology) ([]f.FabricPlanDecision, error) {
	groups := map[string]*f.FabricPlanDecision{}
	for _, domain := range domains {
		for _, a := range assets {
			if !topology.domainApplicable(string(domain), a.CiId) {
				continue
			}
			deviceRoles := topology.decisionRoles(a, previous)
			roles := strings.Join(deviceRoles, " / ")
			planes := topology.decisionPlanes(a, previous)
			keyParts := []any{domain, a.ModelRevisionId, roles}
			if keys := topology.PurposeGroupKeys(a.CiId); len(keys) > 0 {
				keyParts = append(keyParts, keys)
			} else if keys := planningPlaneKeys(a, previous, topology.Purposes[a.CiId]); len(keys) > 0 {
				keyParts = append(keyParts, keys)
			}
			key := scopedDecisionPrefix(topology.scope) + string(domain) + ":" + uuid.NewSHA1(w.WorkspaceId, jsonBytes(keyParts)).String()
			d := groups[key]
			if d == nil {
				d = &f.FabricPlanDecision{DecisionKey: key, Domain: f.FabricPlanDecisionDomain(domain), ModelName: a.ModelName, Role: textPointer(roles), AssetIds: []uuid.UUID{}, Options: []f.FabricConfigProfile{}, Requirements: []string{}, SelectionSource: "unresolved"}
				if len(planes) > 0 {
					d.PlaneNames = &planes
				}
				for _, profile := range profiles {
					isReference := len(profile.ModelRevisionIds) == 1 &&
						profile.ProfileId == referenceProfileID(w.ProjectId, profile.ModelRevisionIds[0], string(profile.Domain))
					if !isReference && string(profile.Domain) == string(domain) && profileAppliesToRoles(profile, a, deviceRoles, topology.scope) {
						d.Options = append(d.Options, profile)
					}
				}
				if reference, ok := referencePlanningProfile(w, a, string(domain)); ok {
					pinned := previous.Implementation != nil && slices.ContainsFunc(previous.Implementation.Assignments, func(v f.FabricPlanAssignment) bool {
						return v.ProfileId == reference.ProfileId && slices.Contains(v.AssetIds, a.CiId)
					})
					if len(d.Options) == 0 || pinned {
						d.Options = append(d.Options, reference)
					}
				}
				if len(d.Options) == 1 {
					id, rev := d.Options[0].ProfileId, d.Options[0].Revision
					d.SelectedProfileId = &id
					d.SelectedProfileRevision = &rev
					d.SelectionSource = "unique"
				}
				if len(d.Options) == 0 {
					reason := "该型号和角色没有可用的实施档案。核对设备的 NOS 和受支持的适配器。"
					if a.ModelRevisionId == nil {
						reason = "设备尚未绑定型号修订。先在开局输入中确认型号，再发布网络实施输入。"
					} else if topology.scope != nil && topology.scope.Purpose == "unknown" {
						reason = "固定输入未给出可确认的网络归属。补充设备用途或端接后重新发布该范围。"
					}
					d.Requirements = append(d.Requirements, reason)
				}
				groups[key] = d
			}
			d.AssetIds = append(d.AssetIds, a.CiId)
		}
	}
	// Keep a previously confirmed, still-compatible exact target. Regeneration
	// must not replace it with the latest profile or require a redundant choice.
	for _, d := range groups {
		a := previousPlanningAssignment(previous, string(d.Domain), d.DecisionKey, d.AssetIds)
		if a == nil {
			continue
		}
		for _, p := range d.Options {
			if p.ProfileId == a.ProfileId && p.Revision == a.ProfileRevision {
				id, rev := p.ProfileId, p.Revision
				d.SelectedProfileId = &id
				d.SelectedProfileRevision = &rev
				d.SelectionSource = "user"
				break
			}
		}
	}
	for _, choice := range choices {
		d := groups[choice.DecisionKey]
		if d == nil {
			return nil, iam.Invalid
		}
		matched := false
		for _, p := range d.Options {
			if p.ProfileId == choice.ProfileId && p.Revision == choice.ProfileRevision {
				id, rev := p.ProfileId, p.Revision
				d.SelectedProfileId = &id
				d.SelectedProfileRevision = &rev
				d.SelectionSource = "user"
				matched = true
				break
			}
		}
		if !matched {
			return nil, taskError("PLAN_PROFILE_NOT_APPLICABLE", "所选配置方案不属于当前设备组的适用已发布版本")
		}
	}
	keys := []string{}
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := []f.FabricPlanDecision{}
	for _, k := range keys {
		out = append(out, *groups[k])
	}
	return out, nil
}

func previousPlanningAssignment(plan f.FabricPlan, domain, key string, assets []uuid.UUID) *f.FabricPlanAssignment {
	if plan.Implementation == nil {
		return nil
	}
	var inherited *f.FabricPlanAssignment
	for i := range plan.Implementation.Assignments {
		a := &plan.Implementation.Assignments[i]
		if a.DecisionKey == key {
			return a
		}
		if inherited == nil && string(a.Domain) == domain && len(a.AssetIds) >= len(assets) {
			// 原分组细化成不同平面时，已确认参数继续属于原设备。
			if !slices.ContainsFunc(assets, func(id uuid.UUID) bool { return !slices.Contains(a.AssetIds, id) }) {
				inherited = a
			}
		}
	}
	return inherited
}
func planAssignments(decisions []f.FabricPlanDecision) []f.FabricPlanAssignment {
	out := []f.FabricPlanAssignment{}
	for _, d := range decisions {
		if d.SelectedProfileId == nil || d.SelectedProfileRevision == nil || (d.Applicability != nil && *d.Applicability == "not_applicable") {
			continue
		}
		for _, p := range d.Options {
			if p.ProfileId == *d.SelectedProfileId && p.Revision == *d.SelectedProfileRevision {
				a := f.FabricPlanAssignment{DecisionKey: d.DecisionKey, ProfileId: p.ProfileId, ProfileRevision: p.Revision, ProfileName: p.Name, Domain: f.FabricPlanAssignmentDomain(d.Domain), AssetIds: d.AssetIds}
				if d.Domain == "port" && p.PortDefaults != nil {
					selection := f.FabricPlanAssignmentPortSelectionSource("confirmed_connections")
					a.PortSelectionSource = &selection
				}
				if d.Domain == "baseline" || d.Domain == "routing" || d.Domain == "roce" {
					// 复用适配器与方案版本。站点参数仅随已经确认的同一批设备复用。
					inherit := false
					a.InheritProfileParameters = &inherit
				}
				if d.Domain == "baseline" {
					value := true
					a.HostnameFromDeviceName = &value
				}
				out = append(out, a)
				break
			}
		}
	}
	return out
}
func (s *Service) generateNetworkPlan(w http.ResponseWriter, r *http.Request) error {
	var in f.FabricGeneratePlan
	if e := iam.Decode(r, &in); e != nil {
		return e
	}
	result, e := s.buildNetworkPlan(r, in)
	if e != nil {
		return e
	}
	iam.JSON(w, 200, result)
	return nil
}
func (s *Service) buildNetworkPlan(r *http.Request, in f.FabricGeneratePlan) (result f.FabricPlanCandidate, err error) {
	if _, e := s.scope(r, "fabric.blueprint.write", false); e != nil {
		return result, e
	}
	if len(in.TargetAssetIds) == 0 || !validPlanningIDs(in.TargetAssetIds) || len(in.Domains) == 0 || len(in.Domains) > 4 {
		return result, iam.Invalid
	}
	seenDomains := map[string]bool{}
	for _, v := range in.Domains {
		if v != "baseline" && v != "port" && v != "routing" && v != "roce" || seenDomains[string(v)] {
			return result, iam.Invalid
		}
		seenDomains[string(v)] = true
	}
	actor := *iam.Current(r)
	workspace, e := s.workspace(r.Context(), actor)
	if e != nil {
		return result, e
	}
	previous, e := s.planForInput(r, workspace)
	if e != nil {
		return result, e
	}
	if workspace.Revision != in.WorkspaceRevision || previous.Revision != in.ExpectedPlanRevision {
		return result, iam.Conflict
	}
	assets, topology, e := s.planSelection(r, workspace, previous, in.TargetAssetIds, in.ScopeKey)
	if e != nil {
		return result, e
	}
	priorScope := priorPlanForSelection(previous, workspace, in.ScopeKey, topology)
	profiles, e := s.publishedPlanningProfiles(r.Context(), actor, priorScope)
	if e != nil {
		return result, e
	}
	decisions, e := buildScopedPlanDecisions(assets, priorScope, in.Domains, profiles, workspace, in.Choices, topology)
	if e != nil {
		return result, e
	}
	if in.Language == "en" {
		for i := range decisions {
			for j, text := range decisions[i].Requirements {
				decisions[i].Requirements[j] = englishPlanningRequirement(text)
			}
		}
	}
	implementation := f.FabricImplementationPlan{CmdbRevisionId: workspace.CmdbRevisionId, TargetAssetIds: in.TargetAssetIds, Domains: []f.FabricImplementationPlanDomains{}, Summary: fmt.Sprintf("已组织 %d 台网络设备的实施规划", len(assets)), Advice: []f.FabricPlanAdvice{}, References: []f.FabricKnowledgeReference{}, AiStatus: "not_requested"}
	if in.Language == "en" {
		implementation.Summary = fmt.Sprintf("Prepared implementation scope for %d network devices", len(assets))
	}
	for _, d := range in.Domains {
		implementation.Domains = append(implementation.Domains, f.FabricImplementationPlanDomains(d))
	}
	preps, e := s.planPreparation(r, actor, workspace, assets)
	if e != nil {
		return result, e
	}
	captureAddressTargets(&implementation, preps)
	implementation.ScopedPortIds = topology.scopePorts(in.TargetAssetIds)
	networkContext := topology.planNetworkContext(assets, priorScope, preps, workspace)
	implementation.NetworkContext = &networkContext
	scopes := make(map[string][]uuid.UUID, len(in.Domains))
	for _, domain := range in.Domains {
		scopes[string(domain)] = []uuid.UUID{}
	}
	for _, decision := range decisions {
		domain := string(decision.Domain)
		scopes[domain] = append(scopes[domain], decision.AssetIds...)
	}
	implementation.DomainScopes = &scopes
	profileIndex := map[string]f.FabricConfigProfile{}
	for _, decision := range decisions {
		for _, profile := range decision.Options {
			profileIndex[profile.ProfileId.String()+":"+strconv.Itoa(profile.Revision)] = profile
		}
	}
	preparePlanningAssignments(&implementation, decisions, priorScope, topology, profileIndex)
	implementation.ImplementationReview = planningImplementationReview(workspace, implementation, assets, preps, profileIndex, topology)
	if in.UseAi && len(decisions) > 0 {
		s.networkPlanAdvice(r, actor, workspace, assets, &decisions, &implementation, string(in.Language), preps, topology)
		if implementation.AiStatus == "applied" {
			preparePlanningAssignments(&implementation, decisions, priorScope, topology, profileIndex)
			implementation.ImplementationReview = planningImplementationReview(workspace, implementation, assets, preps, profileIndex, topology)
			prunePlanningAdviceFindings(&implementation, decisions)
		}
	}
	return f.FabricPlanCandidate{DeviceCount: len(assets), Decisions: decisions, Plan: f.FabricPlanWrite{ScopeKey: in.ScopeKey, ExpectedRevision: previous.Revision, WorkspaceRevision: workspace.Revision, Planes: previous.Planes, Devices: previous.Devices, Groups: previous.Groups, PortIntents: previous.PortIntents, Implementation: &implementation, ChangeNote: "确认网络实施规划"}}, nil
}

func preparePlanningAssignments(implementation *f.FabricImplementationPlan, decisions []f.FabricPlanDecision, previous f.FabricPlan, topology planningTopology, profiles map[string]f.FabricConfigProfile) {
	implementation.Assignments = planAssignments(decisions)
	// 重新组织范围时保留用户确认的工程参数，型号/角色改变的组不近似关联。
	if previous.Implementation != nil {
		for i := range implementation.Assignments {
			a := &implementation.Assignments[i]
			if v := previousPlanningAssignment(previous, string(a.Domain), a.DecisionKey, a.AssetIds); v != nil && v.ProfileId == a.ProfileId && v.ProfileRevision == a.ProfileRevision {
				a.Configuration, a.PortDefaults, a.HostnameFromDeviceName = v.Configuration, v.PortDefaults, v.HostnameFromDeviceName
				a.InheritProfileParameters = v.InheritProfileParameters
				if v.PortSelectionSource != nil {
					a.PortSelectionSource = v.PortSelectionSource
				}
				if v.DeviceTargets != nil {
					kept := []f.FabricPlanDeviceTarget{}
					for _, t := range *v.DeviceTargets {
						if slices.Contains(a.AssetIds, t.AssetId) {
							kept = append(kept, t)
						}
					}
					a.DeviceTargets = &kept
				}
			} else if topology.scope != nil {
				// 细分后，混合新旧设备的分组仍保留使用同一固定方案的逐设备参数。
				var kept []f.FabricPlanDeviceTarget
				for _, id := range a.AssetIds {
					v := previousPlanningAssignment(previous, string(a.Domain), "", []uuid.UUID{id})
					if v == nil || v.ProfileId != a.ProfileId || v.ProfileRevision != a.ProfileRevision || v.DeviceTargets == nil {
						continue
					}
					for _, target := range *v.DeviceTargets {
						if target.AssetId == id {
							kept = append(kept, target)
							break
						}
					}
				}
				if len(kept) > 0 {
					a.DeviceTargets = &kept
				}
			}
		}
	}
	stagePlanningParameters(implementation)
	for i := range implementation.Assignments {
		a := &implementation.Assignments[i]
		if topology.scope != nil && a.Domain == "port" && (a.InheritProfileParameters == nil || *a.InheritProfileParameters) {
			profile := profiles[a.ProfileId.String()+":"+strconv.Itoa(a.ProfileRevision)]
			if profile.Target.Ports != nil && len(*profile.Target.Ports) > 0 {
				base := planningTargetBase(*a, profile)
				a.Configuration = &base
				*a = scopeLegacyPortOverrides(*a, topology.Ports)
				if a.PortDefaults == nil {
					a.PortDefaults = profile.PortDefaults
				}
				inherit := false
				a.InheritProfileParameters = &inherit
			}
		}
		if a.Domain == "port" && a.PortDefaults != nil && a.PortSelectionSource == nil {
			selection := f.FabricPlanAssignmentPortSelectionSource("confirmed_connections")
			a.PortSelectionSource = &selection
		}
		if a.Domain == "roce" && topology.scope != nil && topology.confirmedPlan != nil {
			var groupMode f.FabricRoCEConfigMode
			profile := profiles[a.ProfileId.String()+":"+strconv.Itoa(a.ProfileRevision)]
			if q := planningTargetBase(*a, profile).Roce; q != nil {
				groupMode = q.Mode
			}
			if topology.scope.Purpose == planningCompute && topology.confirmedPlan.ComputeNetworks != nil {
				if mode := scopedComputeRoCEMode(topology); mode != "" {
					if a.Configuration == nil {
						a.Configuration = &f.FabricNetworkConfiguration{}
					}
					if a.Configuration.Roce == nil {
						a.Configuration.Roce = &f.FabricRoCEConfig{}
					}
					groupMode = switchRoceMode(groupMode, mode)
					a.Configuration.Roce.Mode = groupMode
				}
			}
			if topology.confirmedPlan.ImplementationParameters != nil {
				applyReleasedRoce(a, topology, groupMode)
			}
		}
		if a.Domain == "port" && topology.scope != nil {
			profile := profiles[a.ProfileId.String()+":"+strconv.Itoa(a.ProfileRevision)]
			if !nativeCLI(string(profile.Adapter)) {
				applyFixedPortLineRates(a, profile, topology)
			}
		}
	}
}

// 线速保留在固定端接的 Port CI 上。拆分子口未被发现时，其线速随子口任务保留。
func applyFixedPortLineRates(assignment *f.FabricPlanAssignment, profile f.FabricConfigProfile, topology planningTopology) {
	targets := []f.FabricPlanDeviceTarget{}
	if assignment.DeviceTargets != nil {
		targets = slices.Clone(*assignment.DeviceTargets)
	}
	mtus := map[uuid.UUID]int{}
	if topology.confirmedPlan != nil && topology.confirmedPlan.ImplementationParameters != nil && topology.confirmedPlan.ImplementationParameters.HostNetworks != nil {
		for _, n := range *topology.confirmedPlan.ImplementationParameters.HostNetworks {
			if n.Mtu == nil {
				continue
			}
			for _, link := range topology.connectionFacts {
				if link.Technology == "ethernet" && link.PlanningNetworkGroup == n.NetworkGroup && implementationLinkPurpose(link) == string(n.Purpose) {
					mtus[link.A.PortID] = *n.Mtu
					mtus[link.B.PortID] = *n.Mtu
				}
			}
		}
	}
	for _, asset := range assignment.AssetIds {
		config, _, issue := assignmentDeviceConfiguration(*assignment, profile, asset, topology.Ports[asset])
		if issue != "" || config.Ports == nil {
			continue
		}
		changed := false
		for i := range *config.Ports {
			port := &(*config.Ports)[i]
			if mtu, ok := mtus[port.PortId]; ok && (port.Mtu == nil || *port.Mtu != mtu) {
				port.Mtu = &mtu
				changed = true
			}
			rate := topology.plannedLineRates[port.PortId]
			if port.Speed != nil || rate <= 0 || rate%1_000_000_000 != 0 {
				continue
			}
			if speed := f.FabricPortConfigSpeed(fmt.Sprintf("%dG", rate/1_000_000_000)); speed.Valid() {
				port.Speed = &speed
				changed = true
			}
		}
		if !changed {
			continue
		}
		index := slices.IndexFunc(targets, func(target f.FabricPlanDeviceTarget) bool { return target.AssetId == asset })
		if index < 0 {
			targets = append(targets, f.FabricPlanDeviceTarget{AssetId: asset, Configuration: &config})
		} else {
			targets[index].Configuration = &config
		}
	}
	if len(targets) > 0 {
		assignment.DeviceTargets = &targets
	}
}

// 保存仍沿用旧方案的地址时，只收窄原有且未经编辑的配置分配。历史修订保持可读。
func retainApplicableLegacyAssignments(impl, stored *f.FabricImplementationPlan, topology planningTopology) {
	if stored == nil || stored.ImplementationReview != nil && stored.ImplementationReview.NetworkGroups != nil {
		return
	}
	pinned := make(map[string]f.FabricPlanAssignment, len(stored.Assignments))
	for _, assignment := range stored.Assignments {
		pinned[assignment.DecisionKey] = assignment
	}
	active := make([]f.FabricPlanAssignment, 0, len(impl.Assignments))
	for _, assignment := range impl.Assignments {
		domain := string(assignment.Domain)
		if (domain == "routing" || domain == "roce") && reflect.DeepEqual(assignment, pinned[assignment.DecisionKey]) {
			ids := slices.DeleteFunc(slices.Clone(assignment.AssetIds), func(id uuid.UUID) bool {
				return !topology.domainApplicable(domain, id)
			})
			if len(ids) == 0 {
				continue
			}
			if len(ids) != len(assignment.AssetIds) {
				assignment.AssetIds = ids
				if assignment.DeviceTargets != nil {
					targets := slices.DeleteFunc(slices.Clone(*assignment.DeviceTargets), func(target f.FabricPlanDeviceTarget) bool {
						return !topology.domainApplicable(domain, target.AssetId)
					})
					assignment.DeviceTargets = &targets
				}
			}
		}
		active = append(active, assignment)
	}
	impl.Assignments = active
}

func (s *Service) validateImplementationPlan(r *http.Request, w f.FabricWorkspace, previous f.FabricPlan, impl *f.FabricImplementationPlan, references map[uuid.UUID]f.FabricConfigProfile, assets []cm.CmdbAsset, topology planningTopology) error {
	if impl == nil {
		return nil
	}
	if impl.CmdbRevisionId != w.CmdbRevisionId || len(impl.TargetAssetIds) == 0 || len(impl.Domains) == 0 || len(impl.Domains) > 4 || len(impl.TargetAssetIds) > 20000 {
		return iam.Invalid
	}
	preps, e := s.planPreparation(r, *iam.Current(r), w, assets)
	if e != nil {
		return e
	}
	addressScope := map[uuid.UUID][]f.FabricInterfaceAddressTarget{}
	for _, v := range preps {
		if v.Addressing != nil {
			addressScope[v.AssetId] = *v.Addressing
		}
	}
	if e = validateAddressConflicts(addressScope); e != nil {
		return e
	}
	captureAddressTargets(impl, preps)
	impl.ScopedPortIds = topology.scopePorts(impl.TargetAssetIds)
	networkContext := topology.planNetworkContext(assets, previous, preps, w)
	impl.NetworkContext = &networkContext
	byID := map[uuid.UUID]cm.CmdbAsset{}
	for _, a := range assets {
		if _, duplicate := byID[a.CiId]; duplicate {
			return iam.Invalid
		}
		byID[a.CiId] = a
	}
	if len(byID) != len(impl.TargetAssetIds) {
		return iam.Invalid
	}
	domains := map[string]bool{}
	for _, d := range impl.Domains {
		if d != "baseline" && d != "port" && d != "routing" && d != "roce" || domains[string(d)] {
			return iam.Invalid
		}
		domains[string(d)] = true
	}
	if impl.DomainScopes != nil {
		for domain := range *impl.DomainScopes {
			if !domains[domain] {
				return iam.Invalid
			}
		}
	}
	scopes := make(map[string][]uuid.UUID, len(domains))
	scopeMembers := make(map[string]map[uuid.UUID]bool, len(domains))
	for domain := range domains {
		scopes[domain] = []uuid.UUID{}
		scopeMembers[domain] = map[uuid.UUID]bool{}
		seen := map[uuid.UUID]bool{}
		for _, id := range planningDomainScope(impl, domain) {
			if _, ok := byID[id]; !ok || seen[id] {
				return iam.Invalid
			}
			seen[id] = true
			if topology.domainApplicable(domain, id) {
				scopes[domain] = append(scopes[domain], id)
				scopeMembers[domain][id] = true
			}
		}
	}
	impl.DomainScopes = &scopes
	if topology.scope == nil {
		retainApplicableLegacyAssignments(impl, previous.Implementation, topology)
	}
	for _, advice := range impl.Advice {
		if !validScopeDecision(advice.DecisionKey, topology) {
			return iam.Invalid
		}
	}
	portOwners := map[uuid.UUID]uuid.UUID{}
	used := map[string]bool{}
	profiles := map[string]f.FabricConfigProfile{}
	for index, assignment := range impl.Assignments {
		domain := string(assignment.Domain)
		if !domains[domain] || len(assignment.AssetIds) == 0 || !validScopeDecision(assignment.DecisionKey, topology) {
			return iam.Invalid
		}
		assigned := make(map[uuid.UUID]bool, len(assignment.AssetIds))
		for _, id := range assignment.AssetIds {
			key := id.String() + ":" + domain
			if !scopeMembers[domain][id] || used[key] {
				return taskError("PLAN_PROFILE_NOT_APPLICABLE", "方案与固定版本中的设备和配置域不相符")
			}
			used[key] = true
			assigned[id] = true
		}
		key := assignment.ProfileId.String() + ":" + strconv.Itoa(assignment.ProfileRevision)
		profile, ok := profiles[key]
		if !ok {
			profile, e = s.configProfile(r.Context(), *iam.Current(r), assignment.ProfileId, assignment.ProfileRevision)
			if errors.Is(e, iam.Missing) && assignment.ProfileRevision == 1 {
				first := assignment.AssetIds[0]
				if reference, ok := referencePlanningProfile(w, byID[first], domain); ok && reference.ProfileId == assignment.ProfileId {
					profile, e = reference, nil
					references[reference.ProfileId] = reference
				}
			}
			if e != nil {
				return e
			}
			profiles[key] = profile
		}
		impl.Assignments[index].ProfileName = profile.Name
		if string(profile.Domain) != string(assignment.Domain) {
			return iam.Invalid
		}
		if assignment.Configuration != nil {
			if e = validateConfigurationDomain(string(assignment.Domain), *assignment.Configuration); e != nil {
				return e
			}
		}
		if assignment.HostnameFromDeviceName != nil && assignment.Domain != "baseline" {
			return iam.Invalid
		}
		if (assignment.PortDefaults != nil || assignment.PortSelectionSource != nil) && assignment.Domain != "port" {
			return iam.Invalid
		}
		validateTarget := func(target f.FabricNetworkConfiguration, defaults *f.FabricPortSettings) error {
			body := f.FabricConfigProfileWrite{Name: profile.Name, Domain: f.FabricConfigProfileWriteDomain(profile.Domain), Adapter: f.FabricConfigProfileWriteAdapter(profile.Adapter), NosVersionPrefix: profile.NosVersionPrefix, ModelRevisionIds: profile.ModelRevisionIds, Roles: profile.Roles, Target: target, PortDefaults: defaults, ChangeNote: "确认工程参数", ExpectedRevision: profile.Revision}
			return validateConfiguration("profile", body)
		}
		if assignment.Configuration != nil || assignment.PortDefaults != nil {
			target := planningTargetBase(assignment, profile)
			defaults := profile.PortDefaults
			if assignment.PortDefaults != nil {
				defaults = assignment.PortDefaults
			}
			if e = validateTarget(target, defaults); e != nil {
				return e
			}
		}
		if assignment.DeviceTargets != nil {
			seenTargets := map[uuid.UUID]bool{}
			for _, t := range *assignment.DeviceTargets {
				if !assigned[t.AssetId] || seenTargets[t.AssetId] {
					return iam.Invalid
				}
				seenTargets[t.AssetId] = true
				if t.Configuration != nil {
					base := planningTargetBase(assignment, profile)
					if e = validateTarget(mergeNetworkConfiguration(base, *t.Configuration), nil); e != nil {
						return e
					}
					if e = validateConfigurationDomain(string(assignment.Domain), *t.Configuration); e != nil {
						return e
					}
				}
				if t.PortIds != nil && assignment.Domain != "port" {
					return iam.Invalid
				}
				selectedPorts := []uuid.UUID{}
				if t.PortIds != nil {
					selectedPorts = append(selectedPorts, (*t.PortIds)...)
				}
				if t.Configuration != nil && t.Configuration.Ports != nil {
					for _, p := range *t.Configuration.Ports {
						selectedPorts = append(selectedPorts, p.PortId)
					}
				}
				for _, port := range selectedPorts {
					if topology.scope != nil {
						if !slices.Contains(topology.Ports[t.AssetId], port) {
							return taskError("PLAN_PORT_NOT_IN_SCOPE", "所选端口不属于该设备在当前范围内的已确认端接")
						}
					} else {
						if owner, exists := portOwners[port]; exists && owner != t.AssetId {
							return iam.Invalid
						}
						portOwners[port] = t.AssetId
					}
				}
			}
		}
		for _, id := range assignment.AssetIds {
			if !profileAppliesToRoles(profile, byID[id], topology.decisionRoles(byID[id], previous), topology.scope) {
				return taskError("PLAN_PROFILE_NOT_APPLICABLE", "方案与设备范围、角色或精确型号不相符")
			}
			if topology.scope != nil && assignment.Domain == "port" && !scopeContainsEffectivePorts(assignment, profile, id, topology.Ports[id]) {
				return taskError("PLAN_PORT_NOT_IN_SCOPE", "端口配置只允许引用当前范围内的已确认端接")
			}
		}
	}
	if len(portOwners) > 0 {
		reader, ok := s.CMDB.(interface {
			ReadNetworkConfigurations(context.Context, iam.Principal, []cmdb.NetworkConfigurationRequest) (map[uuid.UUID]cmdb.NetworkConfigurationState, error)
		})
		if !ok {
			return iam.Unavailable
		}
		byAsset := map[uuid.UUID][]uuid.UUID{}
		for port, asset := range portOwners {
			byAsset[asset] = append(byAsset[asset], port)
		}
		requests := []cmdb.NetworkConfigurationRequest{}
		for asset, ports := range byAsset {
			requests = append(requests, cmdb.NetworkConfigurationRequest{AssetID: asset, Ports: ports})
		}
		for start := 0; start < len(requests); start += 200 {
			states, err := reader.ReadNetworkConfigurations(r.Context(), *iam.Current(r), requests[start:min(start+200, len(requests))])
			if err != nil {
				return err
			}
			for _, request := range requests[start:min(start+200, len(requests))] {
				for _, port := range request.Ports {
					if _, exists := states[request.AssetID].PortNames[port]; !exists {
						return taskError("PLAN_PORT_OWNER_MISMATCH", "所选端口不属于该设备的已发现端口，请重新选择")
					}
				}
			}
		}
	}
	impl.ImplementationReview = planningImplementationReview(w, *impl, assets, preps, profiles, topology)
	prunePlanningAdviceFindings(impl, nil)
	return nil
}
func (s *Service) getConfigProfileRevision(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.read", false); e != nil {
		return e
	}
	id, e := iam.ID(r, "profile_id")
	if e != nil {
		return e
	}
	revision, e := strconv.Atoi(r.URL.Query().Get("revision"))
	if e != nil || revision < 1 {
		return iam.Invalid
	}
	profile, e := s.configProfile(r.Context(), *iam.Current(r), id, revision)
	if e != nil {
		return e
	}
	iam.JSON(w, 200, profile)
	return nil
}

func englishPlanningRequirement(v string) string {
	words := map[string]string{
		"尚无适用的已发布配置方案；可先保存规划，补齐该域方案后再准备配置":          "No compatible published profile. Save the plan and add a profile for this domain before preparing changes.",
		"路由实施前录入接口地址、Loopback及明确 ASN、Peer；不从物理连接推导": "Before routing, provide a committed IP plan/interface bindings and explicit ASN/peers; physical cables do not determine these values.",
		"端口策略可以复用固定快照中的已确认端接；下发前核对实际端口":             "Port policies can reuse confirmed connections from the fixed snapshot. Verify actual ports before applying changes.",
		"配置准备时核对实际 NOS、设备能力和当前/目标差异；生成方案不下发命令":      "Check actual NOS, capabilities and current/target differences during preparation. Generation executes no device commands.",
	}
	if text, ok := words[v]; ok {
		return text
	}
	return v
}

// Explicit source memberships and saved intent determine groups. Physical wiring
// never invents a network plane, role or logical adjacency.
func buildNetworkContext(assets []cm.CmdbAsset, plan f.FabricPlan, preps []f.FabricDevicePreparation, w f.FabricWorkspace) f.FabricPlanNetworkContext {
	out := f.FabricPlanNetworkContext{Groups: []f.FabricPlanNetworkGroup{}}
	coverage := map[uuid.UUID]f.FabricDevicePreparation{}
	for _, p := range preps {
		coverage[p.AssetId] = p
	}
	groups := map[string]*f.FabricPlanNetworkGroup{}
	for _, a := range assets {
		type membership struct {
			plane, purpose, technology *string
			roles                      []string
		}
		memberships := map[string]*membership{}
		for _, device := range plan.Devices {
			if device.AssetId == a.CiId {
				for _, plane := range plan.Planes {
					if plane.PlaneId == device.PlaneId {
						key := plane.PlaneId.String()
						m := memberships[key]
						if m == nil {
							m = &membership{plane: textPointer(plane.Name), purpose: textPointer(string(plane.Purpose)), technology: textPointer(string(plane.Technology)), roles: []string{}}
							memberships[key] = m
						}
						if device.Role != "" && !slices.Contains(m.roles, device.Role) {
							m.roles = append(m.roles, device.Role)
						}
					}
				}
			}
		}
		v := coverage[a.CiId]
		if len(memberships) == 0 {
			memberships["source"] = &membership{plane: v.InheritedPlane, roles: planningRoles(a, plan)}
		}
		hasRole, hasPlane := false, false
		for _, m := range memberships {
			sort.Strings(m.roles)
			hasRole = hasRole || len(m.roles) > 0
			hasPlane = hasPlane || nonempty(m.plane)
			key := uuid.NewSHA1(w.WorkspaceId, jsonBytes([]any{m.plane, m.purpose, m.technology, a.ModelRevisionId, m.roles})).String()
			group := groups[key]
			if group == nil {
				group = &f.FabricPlanNetworkGroup{GroupRef: key, PlaneName: m.plane, PlanePurpose: m.purpose, Technology: m.technology, ModelName: a.ModelName, Roles: m.roles, AssetIds: []uuid.UUID{}}
				groups[key] = group
			}
			group.AssetIds = append(group.AssetIds, a.CiId)
			group.RegisteredPorts += v.PortCount
			group.ConnectionEndpointCount += v.ConnectionCount
		}
		if !hasRole {
			out.UnclassifiedRoleCount++
		}
		if !hasPlane {
			out.UnclassifiedPlaneCount++
		}
	}
	keys := []string{}
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		sort.Slice(groups[k].AssetIds, func(i, j int) bool { return groups[k].AssetIds[i].String() < groups[k].AssetIds[j].String() })
		out.Groups = append(out.Groups, *groups[k])
	}
	return out
}

func (s *Service) planPreparation(r *http.Request, p iam.Principal, w f.FabricWorkspace, assets []cm.CmdbAsset) ([]f.FabricDevicePreparation, error) {
	out := []f.FabricDevicePreparation{}
	for start := 0; start < len(assets); start += 200 {
		page, e := s.devicePreparation(r.Context(), p, w, assets[start:min(start+200, len(assets))])
		if e != nil {
			return nil, e
		}
		out = append(out, page...)
	}
	return out, nil
}

// 同一交换机的 QoS 模式作用于整机。只有当前范围内的所有计算组明确采用同一模式时才能下发。
func scopedComputeRoCEMode(t planningTopology) f.FabricRoCEConfigMode {
	groups := map[string]bool{}
	for _, link := range t.connectionFacts {
		if fixedLinkPurpose(link) == planningCompute {
			groups[link.PlanningNetworkGroup] = true
		}
	}
	var mode f.FabricRoCEConfigMode
	for _, n := range *t.confirmedPlan.ComputeNetworks {
		if !groups[n.NetworkGroup] {
			continue
		}
		if n.Technology != "roce" || n.RoceMode == nil {
			return ""
		}
		current := f.FabricRoCEConfigMode(*n.RoceMode)
		if mode != "" && mode != current {
			return ""
		}
		mode = current
		delete(groups, n.NetworkGroup)
	}
	if len(groups) > 0 {
		return ""
	}
	return mode
}

func implementationLinkPurpose(l cmdb.FabricPlanningLink) string {
	return ports.ProvisionNetworkPurpose(l.PlanningFabricType, l.PlanningPlane, l.PlanningPurpose)
}

// 单池是交换机无损模式的一种；主机发布只描述有损/无损，不改变已确认的缓冲池策略。
func switchRoceMode(current, released f.FabricRoCEConfigMode) f.FabricRoCEConfigMode {
	if current == "lossless-single-ipool" && released == "lossless" {
		return current
	}
	return released
}

func applyReleasedRoce(a *f.FabricPlanAssignment, t planningTopology, groupMode f.FabricRoCEConfigMode) {
	byGroup := map[string]k.KickoffRoceSetting{}
	for _, n := range t.confirmedPlan.ImplementationParameters.Networks {
		if string(n.Purpose) != string(t.scope.Purpose) || n.RoceVersion != nil && *n.RoceVersion != 2 {
			continue
		}
		if n.PfcPriorities != nil {
			priorities := sortedPFCPriorities(*n.PfcPriorities)
			n.PfcPriorities = &priorities
		} else if n.PfcPriority != nil {
			n.PfcPriorities = &[]int{*n.PfcPriority}
		}
		byGroup[n.NetworkGroup] = n
	}
	if len(byGroup) == 0 {
		return
	}
	byAsset := map[uuid.UUID]k.KickoffRoceSetting{}
	conflict := map[uuid.UUID]bool{}
	for _, l := range t.connectionFacts {
		if !scopedRoceLink(*t.scope, l) {
			continue
		}
		n, ok := byGroup[l.PlanningNetworkGroup]
		if !ok {
			continue
		}
		for _, end := range []cmdb.FabricPlanningEndpoint{l.A, l.B} {
			if !t.rocePorts[planningCoveredPort{l.ID, end.PortID}] {
				continue
			}
			id := end.AssetID
			merged := n
			if prev, found := byAsset[id]; found {
				if prev.Mode != n.Mode || prev.PfcPriorities != nil && n.PfcPriorities != nil && !slices.Equal(*prev.PfcPriorities, *n.PfcPriorities) ||
					!compatibleOptionalValue(prev.EcnEnabled, n.EcnEnabled) || !compatibleOptionalValue(prev.TrafficMark, n.TrafficMark) {
					conflict[id] = true
					continue
				}
				if merged.PfcPriorities == nil {
					merged.PfcPriorities = prev.PfcPriorities
				}
				if merged.EcnEnabled == nil {
					merged.EcnEnabled = prev.EcnEnabled
				}
				if merged.TrafficMark == nil {
					merged.TrafficMark = prev.TrafficMark
				}
			}
			byAsset[id] = merged
		}
	}
	targets := []f.FabricPlanDeviceTarget{}
	if a.DeviceTargets != nil {
		targets = *a.DeviceTargets
	}
	index := map[uuid.UUID]int{}
	for i := range targets {
		index[targets[i].AssetId] = i
		targets[i].PolicyConflict = nil
	}
	for _, asset := range a.AssetIds {
		policy, ok := byAsset[asset]
		if !ok {
			continue
		}
		i, found := index[asset]
		if !found {
			i = len(targets)
			targets = append(targets, f.FabricPlanDeviceTarget{AssetId: asset})
		}
		target := &targets[i]
		if conflict[asset] {
			message := "本交换机已发布网络组的全局 RoCE 参数冲突，请在实施参数中核对"
			target.PolicyConflict = &message
			continue
		}
		if target.Configuration == nil {
			target.Configuration = &f.FabricNetworkConfiguration{}
		}
		if target.Configuration.Roce == nil {
			target.Configuration.Roce = &f.FabricRoCEConfig{}
		}
		q := target.Configuration.Roce
		current := q.Mode
		if current == "" {
			current = groupMode
		}
		q.Mode = switchRoceMode(current, f.FabricRoCEConfigMode(policy.Mode))
		if m := policy.TrafficMark; m != nil {
			q.TrafficMark = &f.KickoffTrafficMark{Field: f.KickoffTrafficMarkField(m.Field), Value: m.Value, Priority: m.Priority}
		}
		if policy.PfcPriorities != nil && len(*policy.PfcPriorities) > 0 {
			q.PfcPriorities = policy.PfcPriorities
		}
		if policy.EcnEnabled != nil {
			q.EcnEnabled = policy.EcnEnabled
		}
	}
	a.DeviceTargets = &targets
}
func compatibleOptionalValue[T comparable](a, b *T) bool {
	return a == nil || b == nil || *a == *b
}
