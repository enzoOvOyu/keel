package cmdb

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/google/uuid"
	api "keel/services/api/internal/platform/httpapi"
)

// Physical path members remain Connection CIs. The implementation projection
// uses the first segment's real identity and the verified far-end interface.
type fabricOpticalPeer struct {
	ConnectionID uuid.UUID `json:"connection_id"`
	AssetB       uuid.UUID `json:"asset_b"`
	PortB        uuid.UUID `json:"port_b"`
	EndpointB    uuid.UUID `json:"endpoint_b"`
}

func (s *Service) fabricOpticalPeers(ctx context.Context, tenant *uuid.UUID, revision uuid.UUID, allowed, selected []uuid.UUID) ([]fabricOpticalPeer, error) {
	if len(allowed) == 0 || len(selected) == 0 {
		return nil, nil
	}
	var keys []string
	err := s.IAM.Pool.QueryRow(ctx, `SELECT coalesce(array_agg(DISTINCT p.planning_optical_assembly#>>'{passive_path,path_key}'),'{}')
 FROM cmdb.revision_member m JOIN cmdb.connection_period p ON p.tenant_id=m.tenant_id AND p.period_id=m.connections_ref
 WHERE m.tenant_id=$1 AND m.revision_id=$2 AND m.section='connections' AND p.fact_state='planned'
 AND p.planning_optical_assembly->'passive_path' IS NOT NULL
 AND (p.owner_asset_a_id=ANY($3) OR p.owner_asset_b_id=ANY($3))`, tenant, revision, selected).Scan(&keys)
	if err != nil || len(keys) == 0 {
		return nil, err
	}
	t := topologyRead{Args: []any{tenant, revision, "planned", uuid.Nil, ""}, Summary: true}
	base := strings.Replace(topologyQueryCTE(t), "WHERE r.section='connections' AND p.fact_state=$3",
		"WHERE r.section='connections' AND p.fact_state=$3 AND p.planning_optical_assembly#>>'{passive_path,path_key}'=ANY($6::text[])", 1)
	query := base + `, page AS MATERIALIZED (SELECT * FROM links)
 SELECT coalesce((SELECT jsonb_agg(` + topologyMemberBody(true) + `)` + topologyMemberJoins + `),'[]'::jsonb)`
	var body []byte
	if err := s.readTopologyProjection(ctx, query, append(t.Args, keys), &body); err != nil {
		return nil, err
	}
	var items []api.TopologyConnectionMember
	if err := json.Unmarshal(body, &items); err != nil {
		return nil, err
	}
	models, err := s.pinnedOpticalModels(ctx, tenant, items)
	if err != nil {
		return nil, err
	}
	groups := make(map[string][]api.TopologyConnectionMember, len(keys))
	for _, item := range items {
		if a := item.Connection.PlanningOpticalAssembly; a != nil && a.PassivePath != nil {
			key := a.PassivePath.PathKey
			groups[key] = append(groups[key], item)
		}
	}
	authorized := make(map[uuid.UUID]bool, len(allowed))
	for _, id := range allowed {
		authorized[id] = true
	}
	var peers []fabricOpticalPeer
	for key, members := range groups {
		i := slices.IndexFunc(members, func(member api.TopologyConnectionMember) bool {
			return member.Connection.PlanningOpticalAssembly.PassivePath.Ordinal == 1
		})
		if i < 0 || len(members) < 2 || members[i].EndpointA == nil {
			continue
		}
		head := members[i]
		path := orderedOpticalTrace(members, head.Connection.ConnectionId, head.EndpointA.PortId, key, models)
		if len(path) == 0 || path[0].AssetA == nil || !authorized[path[0].AssetA.CiId] {
			continue
		}
		tail := path[len(path)-1]
		if tail.AssetB == nil || !authorized[tail.AssetB.CiId] {
			continue
		}
		peers = append(peers, fabricOpticalPeer{ConnectionID: head.Connection.ConnectionId,
			AssetB: tail.AssetB.CiId, PortB: tail.EndpointB.PortId, EndpointB: tail.Connection.EndpointBId})
	}
	return peers, nil
}
