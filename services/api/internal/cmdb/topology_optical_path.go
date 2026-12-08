package cmdb

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	api "keel/services/api/internal/platform/httpapi"
)

func (s *Service) topologyTraceOpticalPath(r *http.Request, t topologyRead, first api.TopologyConnectionMember, from uuid.UUID) ([]api.TopologyConnectionMember, error) {
	annotation := first.Connection.PlanningOpticalAssembly.PassivePath
	if annotation.SegmentCount < 2 || annotation.SegmentCount > 5 {
		return nil, nil
	}
	t.Cursor, t.Limit = listCursor{}, annotation.SegmentCount
	items, total, _, _, err := s.topologyMembers(r, t, uuid.Nil, uuid.Nil, uuid.Nil, annotation.PathKey)
	if err != nil || total != annotation.SegmentCount || len(items) != total {
		return nil, err
	}

	models, err := s.pinnedOpticalModels(r.Context(), t.Args[0], items)
	if err != nil {
		return nil, err
	}
	return orderedOpticalTrace(items, first.Connection.ConnectionId, from, annotation.PathKey, models), nil
}

// Resolve only the immutable revisions pinned by authorized captured assets.
func (s *Service) pinnedOpticalModels(ctx context.Context, tenant any, items []api.TopologyConnectionMember) (map[uuid.UUID]api.CmdbOpticalShuffleProfile, error) {
	var modelIDs []uuid.UUID
	for _, item := range items {
		for _, asset := range []*api.CmdbAsset{item.AssetA, item.AssetB} {
			if asset != nil && asset.AssetType == "patch_panel" && asset.ModelRevisionId != nil &&
				!slices.Contains(modelIDs, *asset.ModelRevisionId) {
				modelIDs = append(modelIDs, *asset.ModelRevisionId)
			}
		}
	}

	rows, err := s.IAM.Pool.Query(ctx, `SELECT model_revision_id,extensions->'keel.optical_shuffle.v1'
 FROM cmdb.model_revision WHERE model_revision_id=ANY($1::uuid[]) AND (tenant_id IS NULL OR tenant_id=$2)
 AND extensions ? 'keel.optical_shuffle.v1'`, modelIDs, tenant)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	models := map[uuid.UUID]api.CmdbOpticalShuffleProfile{}
	for rows.Next() {
		var id uuid.UUID
		var body []byte
		if err := rows.Scan(&id, &body); err != nil {
			return nil, err
		}
		var layout api.CmdbOpticalShuffleProfile
		if err := json.Unmarshal(body, &layout); err != nil {
			return nil, err
		}
		models[id] = layout
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return models, nil
}

func orderedOpticalTrace(items []api.TopologyConnectionMember, connection, from uuid.UUID, key string, models map[uuid.UUID]api.CmdbOpticalShuffleProfile) []api.TopologyConnectionMember {
	ordered := make([]api.TopologyConnectionMember, len(items))
	start := -1
	for _, item := range items {
		assembly := item.Connection.PlanningOpticalAssembly
		if item.Connection.FactState != "planned" || item.Integrity == "incomplete" ||
			assembly == nil || assembly.PassivePath == nil || item.EndpointA == nil || item.EndpointB == nil {
			return nil
		}
		path := assembly.PassivePath
		if path.PathKey != key || path.SegmentCount != len(items) || path.Ordinal < 1 || path.Ordinal > len(items) {
			return nil
		}
		ordinal := path.Ordinal - 1
		if ordered[ordinal].Connection.ConnectionId != uuid.Nil {
			return nil
		}
		ordered[ordinal] = item
		if item.Connection.ConnectionId == connection {
			start = ordinal
		}
	}
	if start < 0 {
		return nil
	}
	for n := 1; n < len(ordered); n++ {
		a, b := ordered[n-1], ordered[n]
		if a.AssetB == nil || b.AssetA == nil || a.AssetB.CiId != b.AssetA.CiId || a.AssetB.AssetType != "patch_panel" ||
			a.AssetB.ModelRevisionId == nil || a.EndpointB.OwnerAssetId != a.AssetB.CiId ||
			b.EndpointA.OwnerAssetId != a.AssetB.CiId || a.EndpointB.PortId == b.EndpointA.PortId ||
			!sameOpticalPlane(a.Connection, b.Connection) ||
			!mappedOpticalChannels(models[*a.AssetB.ModelRevisionId], a.EndpointB, b.EndpointA, a.Connection.PlanningLineRateBps) {
			return nil
		}
	}
	if ordered[start].EndpointA.PortId == from {
		return ordered[start:]
	}
	if ordered[start].EndpointB.PortId != from {
		return nil
	}
	path := ordered[:start+1]
	slices.Reverse(path)
	return path
}

func sameOpticalPlane(a, b api.CmdbConnection) bool {
	return comparableText(a.PlanningNetworkGroup) == comparableText(b.PlanningNetworkGroup) &&
		comparableText(a.PlanningPlane) == comparableText(b.PlanningPlane) &&
		comparableText(a.PlanningRail) == comparableText(b.PlanningRail) &&
		a.PlanningLineRateBps != nil && b.PlanningLineRateBps != nil && *a.PlanningLineRateBps == *b.PlanningLineRateBps
}

func comparableText(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func mappedOpticalChannels(profile api.CmdbOpticalShuffleProfile, a, b *api.CmdbPort, rate *int64) bool {
	from, okA := passivePortChannel(a.PlanningTopology)
	to, okB := passivePortChannel(b.PlanningTopology)
	return okA && okB && rate != nil && *rate == profile.LineRateBps &&
		slices.ContainsFunc(profile.Mappings, func(mapping api.CmdbOpticalShuffleMapping) bool {
			return mapping.Ingress == from && mapping.Egress == to || mapping.Ingress == to && mapping.Egress == from
		})
}

func passivePortChannel(port *api.CmdbPlannedPortTopology) (api.CmdbOpticalShuffleChannel, bool) {
	if port == nil || port.ChannelPath == nil || port.TemplatePath == "" {
		return api.CmdbOpticalShuffleChannel{}, false
	}
	lane, found := strings.CutPrefix(*port.ChannelPath, port.TemplatePath+"/planning-mode/optical-passive/")
	n, err := strconv.Atoi(lane)
	return api.CmdbOpticalShuffleChannel{PortTemplatePath: port.TemplatePath, Channel: n}, found && err == nil && n >= 1 && n <= 64
}
