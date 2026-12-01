package fabric

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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
	if plan.ScopePlans == nil {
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
	for _, sc := range *plan.ScopePlans {
		if sc.Scope == nil || sc.Implementation.CmdbRevisionId != revision || sc.Scope.Purpose != "gpu_compute" && sc.Scope.Purpose != "storage" {
			continue
		}
		impl := sc.Implementation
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
			groupsByAsset := map[uuid.UUID]map[string]bool{}
			for _, l := range facts.Links {
				if implementationLinkPurpose(l) != string(sc.Scope.Purpose) || sc.Scope.FabricId != nil && l.PlanningFabricID != *sc.Scope.FabricId || sc.Scope.PlaneId != nil && l.PlanningPlaneID != *sc.Scope.PlaneId {
					continue
				}
				for _, id := range []uuid.UUID{l.A.AssetID, l.B.AssetID} {
					if groupsByAsset[id] == nil {
						groupsByAsset[id] = map[string]bool{}
					}
					groupsByAsset[id][l.PlanningNetworkGroup] = true
				}
			}
			for _, asset := range a.AssetIds {
				config, _, issue := assignmentDeviceConfiguration(a, profile, asset, nil)
				q := config.Roce
				if issue != "" || q == nil || q.Mode != "lossless" && q.Mode != "lossy" || q.PfcPriorities != nil && len(*q.PfcPriorities) > 1 {
					continue
				}
				for group := range groupsByAsset[asset] {
					version := 2
					n := k.KickoffRoceSetting{RoceVersion: &version, NetworkGroup: group, Purpose: k.KickoffRoceSettingPurpose(sc.Scope.Purpose), Mode: k.KickoffRoceSettingMode(q.Mode), EcnEnabled: q.EcnEnabled, SourceProfile: &k.KickoffFabricProfileSource{WorkspaceId: workspace, PlanRevision: int(plan.Revision), ProfileId: key.id, ProfileRevision: key.rev, ScopeKey: sc.ScopeKey, AssetId: asset, IpPlanRevisionId: ip}}
					if m := q.TrafficMark; m != nil {
						n.TrafficMark = &k.KickoffTrafficMark{Field: k.KickoffTrafficMarkField(m.Field), Value: m.Value, Priority: m.Priority}
					}
					if q.PfcPriorities != nil && len(*q.PfcPriorities) == 1 {
						v := (*q.PfcPriorities)[0]
						n.PfcPriority = &v
					}
					out = append(out, n)
				}
			}
		}
	}
	return out, nil
}
