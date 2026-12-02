package fabric

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/cmdb"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
	k "keel/services/api/internal/kickoffclient"
)

// 仅从同项目同一规划的已保存方案展开，网络组由固定端接与本范围的物理端口确定。
func (s *Service) KickoffNetworkProfiles(ctx context.Context, p iam.Principal, project uuid.UUID, dep *uuid.UUID, revision uuid.UUID) ([]k.KickoffRoceSetting, error) {
	if err := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, project, dep, "fabric.read", false); err != nil {
		var denied *iam.Failure
		if errors.As(err, &denied) && denied.Status == 403 {
			return nil, nil
		}
		return nil, err
	}
	var raw []byte
	var workspace, release uuid.UUID
	var ip *uuid.UUID
	err := s.IAM.Pool.QueryRow(ctx, `SELECT r.payload,w.workspace_id,i.kickoff_release_id,i.ip_plan_revision_id FROM fabric.workspace w JOIN fabric.plan_revision r USING(workspace_id)
 JOIN fabric.input_snapshot i ON i.workspace_id=w.workspace_id AND i.revision=r.workspace_revision
 WHERE w.tenant_id=$1 AND w.project_id=$2 AND w.deployment_id IS NOT DISTINCT FROM $3::uuid AND i.cmdb_revision_id=$4 ORDER BY r.revision DESC LIMIT 1`, p.TenantID, project, dep, revision).Scan(&raw, &workspace, &release, &ip)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var plan f.FabricPlan
	if err = json.Unmarshal(raw, &plan); err != nil {
		return nil, err
	}
	var branches []f.FabricScopedImplementation
	if plan.ScopePlans != nil {
		branches = *plan.ScopePlans
	} else if plan.Implementation != nil {
		branches = []f.FabricScopedImplementation{{ScopeKey: legacyPlanScope, PlanRevision: plan.Revision, Implementation: *plan.Implementation}}
	}
	if len(branches) == 0 {
		return nil, nil
	}
	reader, ok := s.CMDB.(fabricPlanningReader)
	if !ok {
		return nil, iam.Unavailable
	}
	out := []k.KickoffRoceSetting{}
	type profileKey struct {
		id  uuid.UUID
		rev int
	}
	profiles := map[profileKey]f.FabricConfigProfile{}
	for _, sc := range branches {
		impl := sc.Implementation
		review := impl.ImplementationReview
		if impl.CmdbRevisionId != revision || review == nil || review.CmdbRevisionId != revision || review.KickoffReleaseId != release {
			continue
		}
		var scopes []f.FabricPlanScope
		switch {
		case sc.Scope != nil && (sc.Scope.Purpose == planningCompute || sc.Scope.Purpose == planningStorage):
			scopes = []f.FabricPlanScope{*sc.Scope}
		case sc.Scope == nil && sc.ScopeKey == legacyPlanScope:
			// 整体方案仍使用其原有范围键；两个用途分别核对相同固定端接。
			scopes = []f.FabricPlanScope{{Purpose: planningCompute}, {Purpose: planningStorage}}
		default:
			continue
		}
		for _, a := range impl.Assignments {
			if a.Domain != "roce" || len(a.AssetIds) == 0 {
				continue
			}
			key := profileKey{a.ProfileId, a.ProfileRevision}
			profile, ok := profiles[key]
			if !ok {
				profile, err = s.configProfile(ctx, p, key.id, key.rev)
				if err != nil {
					return nil, err
				}
				profiles[key] = profile
			}
			if profile.Status != "published" {
				continue
			}
			facts, err := reader.ReadFabricPlanningFacts(ctx, p, project, dep, revision, release, ip, a.AssetIds, false)
			if err != nil {
				return nil, err
			}
			for _, scope := range scopes {
				out = append(out, kickoffProfileOptions(sc, scope, a, profile, facts.Links, workspace, ip)...)
			}
		}
	}
	return out, nil
}

func scopedRoceLink(scope f.FabricPlanScope, link cmdb.FabricPlanningLink) bool {
	return link.Technology == "ethernet" && link.PlanningPlane != "storage_backend" &&
		(link.PlanningRoceVersion == nil || *link.PlanningRoceVersion == 2) &&
		implementationLinkPurpose(link) == string(scope.Purpose) &&
		(scope.FabricId == nil || link.PlanningFabricID == *scope.FabricId) &&
		(scope.PlaneId == nil || link.PlanningPlaneID == uuid.Nil || link.PlanningPlaneID == *scope.PlaneId)
}

func kickoffProfileOptions(sc f.FabricScopedImplementation, scope f.FabricPlanScope, a f.FabricPlanAssignment, profile f.FabricConfigProfile, links []cmdb.FabricPlanningLink, workspace uuid.UUID, ip *uuid.UUID) []k.KickoffRoceSetting {
	review := sc.Implementation.ImplementationReview
	if review == nil {
		return nil
	}
	// 确认时保存的端口属于具体交换机和范围。历史方案若无 RoCE 端口清单，
	// 仅在该范围的物理端口上采用固定连接声明的 v2 或同一方案确认的组传输。
	confirmedGroups := map[string]bool{}
	if scope.Purpose == planningCompute && review.ComputeNetworks != nil {
		for _, network := range *review.ComputeNetworks {
			confirmedGroups[network.NetworkGroup] = network.Technology == "roce" && (network.RoceVersion == nil || *network.RoceVersion == 2)
		}
	}
	if scope.Purpose == planningStorage && review.StorageNetworks != nil {
		for _, network := range *review.StorageNetworks {
			confirmedGroups[network.NetworkGroup] = network.Intent != nil && network.Intent.Transport == "roce" && (network.Intent.RoceVersion == nil || *network.Intent.RoceVersion == 2)
		}
	}
	portIDs := sc.Implementation.ScopedPortIds
	if review.RocePortIds != nil {
		portIDs = review.RocePortIds
	}
	if portIDs == nil {
		return nil
	}
	portOwners := map[uuid.UUID]uuid.UUID{}
	for _, asset := range a.AssetIds {
		key := asset.String()
		for _, port := range (*portIDs)[key] {
			if review.RocePortIds != nil && sc.Implementation.ScopedPortIds != nil && !slices.Contains((*sc.Implementation.ScopedPortIds)[key], port) {
				continue
			}
			portOwners[port] = asset
		}
	}
	groups := map[uuid.UUID]map[string]bool{}
	for _, link := range links {
		if !scopedRoceLink(scope, link) {
			continue
		}
		confirmed, known := confirmedGroups[link.PlanningNetworkGroup]
		if known && !confirmed || !known && link.PlanningRoceVersion == nil && review.RocePortIds == nil {
			continue
		}
		for _, end := range []cmdb.FabricPlanningEndpoint{link.A, link.B} {
			if owner, ok := portOwners[end.PortID]; ok && owner == end.AssetID {
				if groups[owner] == nil {
					groups[owner] = map[string]bool{}
				}
				groups[owner][link.PlanningNetworkGroup] = true
			}
		}
	}
	var options []k.KickoffRoceSetting
	for _, asset := range a.AssetIds {
		if len(groups[asset]) == 0 {
			continue
		}
		config, _, issue := assignmentDeviceConfiguration(a, profile, asset, nil)
		q := config.Roce
		if issue != "" || q == nil || !q.Mode.Valid() {
			continue
		}
		version := 2
		n := k.KickoffRoceSetting{RoceVersion: &version, Purpose: k.KickoffRoceSettingPurpose(scope.Purpose),
			Mode: k.KickoffRoceSettingMode(q.Mode), EcnEnabled: q.EcnEnabled,
			SourceProfile: &k.KickoffFabricProfileSource{WorkspaceId: workspace, PlanRevision: int(sc.PlanRevision),
				ProfileId: a.ProfileId, ProfileRevision: a.ProfileRevision, ScopeKey: sc.ScopeKey, AssetId: asset, IpPlanRevisionId: ip}}
		if q.Mode == "lossless-single-ipool" {
			n.Mode = "lossless"
		}
		if m := q.TrafficMark; m != nil {
			n.TrafficMark = &k.KickoffTrafficMark{Field: k.KickoffTrafficMarkField(m.Field), Value: m.Value, Priority: m.Priority}
		}
		if q.PfcPriorities != nil && n.Mode == "lossless" {
			priorities := sortedPFCPriorities(*q.PfcPriorities)
			if len(priorities) == 1 {
				n.PfcPriority = &priorities[0]
			} else if len(priorities) > 1 {
				n.PfcPriorities = &priorities
			}
		}
		for _, group := range slices.Sorted(maps.Keys(groups[asset])) {
			n.NetworkGroup = group
			options = append(options, n)
		}
	}
	return options
}

func sortedPFCPriorities(priorities []int) []int {
	values := slices.Clone(priorities)
	slices.Sort(values)
	return slices.Compact(values)
}
