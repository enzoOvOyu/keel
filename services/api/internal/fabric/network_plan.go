package fabric

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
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
	if (a.AssetType != "switch" && a.AssetType != "router") || profile.Status != "published" {
		return false
	}
	if len(profile.ModelRevisionIds) > 0 && (a.ModelRevisionId == nil || !slices.Contains(profile.ModelRevisionIds, *a.ModelRevisionId)) {
		return false
	}
	if len(profile.Roles) > 0 {
		for _, role := range planningRoles(a, plan) {
			if slices.Contains(profile.Roles, role) {
				return true
			}
		}
		return false
	}
	return true
}
func (s *Service) publishedPlanningProfiles(ctx context.Context, p iam.Principal) ([]f.FabricConfigProfile, error) {
	rows, e := s.IAM.Pool.Query(ctx, `SELECT `+configProfileJSON+` FROM(SELECT DISTINCT ON(p.profile_id)p.* FROM fabric.config_profile_revision p JOIN fabric.config_profile_publication pub USING(profile_id,revision) WHERE p.tenant_id=$1 AND p.project_id=$2 ORDER BY p.profile_id,p.revision DESC)p ORDER BY p.profile_id`, p.TenantID, p.ProjectID)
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
func buildPlanDecisions(assets []cm.CmdbAsset, previous f.FabricPlan, domains []f.FabricGeneratePlanDomains, profiles []f.FabricConfigProfile, w f.FabricWorkspace, choices []f.FabricPlanChoice) ([]f.FabricPlanDecision, error) {
	groups := map[string]*f.FabricPlanDecision{}
	for _, domain := range domains {
		for _, a := range assets {
			roles := strings.Join(planningRoles(a, previous), " / ")
			key := string(domain) + ":" + uuid.NewSHA1(w.WorkspaceId, jsonBytes([]any{domain, a.ModelRevisionId, roles})).String()
			d := groups[key]
			if d == nil {
				d = &f.FabricPlanDecision{DecisionKey: key, Domain: f.FabricPlanDecisionDomain(domain), ModelName: a.ModelName, Role: textPointer(roles), AssetIds: []uuid.UUID{}, Options: []f.FabricConfigProfile{}, Requirements: []string{}, SelectionSource: "unresolved"}
				for _, profile := range profiles {
					if string(profile.Domain) == string(domain) && profileApplies(profile, a, previous) {
						d.Options = append(d.Options, profile)
					}
				}
				if len(d.Options) == 1 {
					id, rev := d.Options[0].ProfileId, d.Options[0].Revision
					d.SelectedProfileId = &id
					d.SelectedProfileRevision = &rev
					d.SelectionSource = "unique"
				}
				if len(d.Options) == 0 {
					d.Requirements = append(d.Requirements, "尚无适用的已发布配置方案；可先保存规划，补齐该域方案后再准备配置")
				}
				if domain == "routing" && w.IpPlanRevisionId == nil {
					d.Requirements = append(d.Requirements, "路由实施前需要正式 IP 规划/接口绑定及明确 ASN、Peer；不从物理连接推导")
				}
				if domain == "port" {
					d.Requirements = append(d.Requirements, "配置准备时选择已发现的稳定端口，不把型号预期端口冒充实际端口")
				}
				d.Requirements = append(d.Requirements, "配置准备时核对实际 NOS、设备能力和当前/目标差异；生成方案不下发命令")
				groups[key] = d
			}
			d.AssetIds = append(d.AssetIds, a.CiId)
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
func planAssignments(decisions []f.FabricPlanDecision) []f.FabricPlanAssignment {
	out := []f.FabricPlanAssignment{}
	for _, d := range decisions {
		if d.SelectedProfileId == nil || d.SelectedProfileRevision == nil {
			continue
		}
		for _, p := range d.Options {
			if p.ProfileId == *d.SelectedProfileId && p.Revision == *d.SelectedProfileRevision {
				out = append(out, f.FabricPlanAssignment{DecisionKey: d.DecisionKey, ProfileId: p.ProfileId, ProfileRevision: p.Revision, ProfileName: p.Name, Domain: f.FabricPlanAssignmentDomain(d.Domain), AssetIds: d.AssetIds})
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
	if len(in.TargetAssetIds) == 0 || len(in.TargetAssetIds) > 20000 || len(in.Domains) == 0 || len(in.Domains) > 4 {
		return result, iam.Invalid
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range in.TargetAssetIds {
		if seen[id] {
			return result, iam.Invalid
		}
		seen[id] = true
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
	previous, e := s.plan(r.Context(), workspace)
	if e != nil {
		return result, e
	}
	if workspace.Revision != in.WorkspaceRevision || previous.Revision != in.ExpectedPlanRevision {
		return result, iam.Conflict
	}
	assets, e := s.preparationAssets(r.Context(), actor, workspace, in.TargetAssetIds)
	if e != nil {
		return result, e
	}
	if len(assets) != len(in.TargetAssetIds) {
		return result, taskError("PLAN_NETWORK_SCOPE_REQUIRED", "规划目标必须是当前输入中的网络设备，不能混入服务器或范围外设备")
	}
	profiles, e := s.publishedPlanningProfiles(r.Context(), actor)
	if e != nil {
		return result, e
	}
	decisions, e := buildPlanDecisions(assets, previous, in.Domains, profiles, workspace, in.Choices)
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
	implementation := f.FabricImplementationPlan{CmdbRevisionId: workspace.CmdbRevisionId, TargetAssetIds: in.TargetAssetIds, Assignments: planAssignments(decisions), Domains: []f.FabricImplementationPlanDomains{}, Summary: fmt.Sprintf("已组织 %d 台网络设备、%d 个配置域的实施规划", len(assets), len(in.Domains)), Advice: []f.FabricPlanAdvice{}, References: []f.FabricKnowledgeReference{}, AiStatus: "not_requested"}
	if in.Language == "en" {
		implementation.Summary = fmt.Sprintf("Prepared implementation scope for %d network devices across %d configuration domains", len(assets), len(in.Domains))
	}
	for _, d := range in.Domains {
		implementation.Domains = append(implementation.Domains, f.FabricImplementationPlanDomains(d))
	}
	if in.UseAi {
		s.networkPlanAdvice(r, actor, workspace, assets, &decisions, &implementation, string(in.Language))
	}
	implementation.Assignments = planAssignments(decisions)
	candidate := f.FabricPlanCandidate{DeviceCount: len(assets), Decisions: decisions, Plan: f.FabricPlanWrite{ExpectedRevision: previous.Revision, WorkspaceRevision: workspace.Revision, Planes: previous.Planes, Devices: previous.Devices, Groups: previous.Groups, PortIntents: previous.PortIntents, Implementation: &implementation, ChangeNote: "确认网络实施规划"}}

	return candidate, nil
}
func (s *Service) validateImplementationPlan(r *http.Request, w f.FabricWorkspace, previous f.FabricPlan, impl *f.FabricImplementationPlan) error {
	if impl == nil {
		return nil
	}
	if impl.CmdbRevisionId != w.CmdbRevisionId || len(impl.TargetAssetIds) == 0 || len(impl.Domains) == 0 || len(impl.Domains) > 4 || len(impl.TargetAssetIds) > 20000 {
		return iam.Invalid
	}
	assets, e := s.preparationAssets(r.Context(), *iam.Current(r), w, impl.TargetAssetIds)
	if e != nil {
		return e
	}
	if len(assets) != len(impl.TargetAssetIds) {
		return iam.Denied
	}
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
	used := map[string]bool{}
	profiles := map[string]f.FabricConfigProfile{}
	for index, assignment := range impl.Assignments {
		if !domains[string(assignment.Domain)] || len(assignment.AssetIds) == 0 {
			return iam.Invalid
		}
		key := assignment.ProfileId.String() + ":" + strconv.Itoa(assignment.ProfileRevision)
		profile, ok := profiles[key]
		if !ok {
			profile, e = s.configProfile(r.Context(), *iam.Current(r), assignment.ProfileId, assignment.ProfileRevision)
			if e != nil {
				return e
			}
			profiles[key] = profile
		}
		impl.Assignments[index].ProfileName = profile.Name
		if string(profile.Domain) != string(assignment.Domain) {
			return iam.Invalid
		}
		for _, id := range assignment.AssetIds {
			a, ok := byID[id]
			pair := id.String() + ":" + string(assignment.Domain)
			if !ok || used[pair] || !profileApplies(profile, a, previous) {
				return taskError("PLAN_PROFILE_NOT_APPLICABLE", "方案与设备范围、角色或精确型号不相符")
			}
			used[pair] = true
		}
	}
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
		"路由实施前需要正式 IP 规划/接口绑定及明确 ASN、Peer；不从物理连接推导": "Before routing, provide a committed IP plan/interface bindings and explicit ASN/peers; physical cables do not determine these values.",
		"配置准备时选择已发现的稳定端口，不把型号预期端口冒充实际端口":            "Choose discovered stable ports during preparation. Expected model templates are not actual ports.",
		"配置准备时核对实际 NOS、设备能力和当前/目标差异；生成方案不下发命令":      "Check actual NOS, capabilities and current/target differences during preparation. Generation executes no device commands.",
	}
	if text, ok := words[v]; ok {
		return text
	}
	return v
}
