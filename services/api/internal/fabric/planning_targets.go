package fabric

import (
	"context"
	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
	"net/http"
	"slices"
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
				if endpoint.asset != nil && endpoint.port != nil && members[*endpoint.asset] && !slices.Contains(out[*endpoint.asset], *endpoint.port) {
					out[*endpoint.asset] = append(out[*endpoint.asset], *endpoint.port)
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
