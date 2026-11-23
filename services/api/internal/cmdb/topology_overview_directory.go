package cmdb

import (
	"encoding/json"
	"keel/services/api/internal/iam"
	api "keel/services/api/internal/platform/httpapi"
	"net/http"
	"strings"
)

func (s *Service) topologyOverviewDirectory(w http.ResponseWriter, r *http.Request, t topologyRead, network bool) error {
	base := overviewAssetsCTE + overviewScopeAssets
	from := "scoped_assets a"
	filter := "true"
	if network {
		base = overviewNetworkSQL(t, "network", "role_summary")
		from = "grouped_assets a"
		filter = "a.is_primary"
	}
	q := r.URL.Query()
	if q.Has("device_role") {
		filter += " AND a.source_role=" + topologyLiteral(q.Get("device_role"))
	}
	if kind := q.Get("asset_type"); kind == "!rack" {
		filter += " AND a.asset_type<>'rack'"
	} else if kind != "" {
		filter += " AND a.asset_type=" + topologyLiteral(kind)
	}
	if q.Get("unplaced") == "true" {
		filter += " AND a.rack_id IS NULL AND a.asset_type<>'rack'"
	}
	placementBody := strings.ReplaceAll(topologyPlacementBody, "to_jsonb(pp)", "(to_jsonb(pp)||jsonb_build_object('provenance',"+topologyFirstEvidence("pp.provenance")+"))")
	placementBody = strings.ReplaceAll(placementBody, "jsonb_build_object('recorded_to',NULL,", "jsonb_build_object('recorded_to',NULL,'rack_name',rack.display_name,'asset_name',a.display_name,")
	assetBody := strings.Replace(topologyAssetBody("av", "a.model_revision_id", "a.source_role", true), "'source_details',NULL", "'source_details',"+topologyReviewedRackDetails, 1)
	args := append(append([]any{}, t.Args...), t.Cursor.ID, t.Limit+1)
	query := base + `, eligible AS MATERIALIZED(SELECT a.* FROM ` + from + ` WHERE ` + filter + `),page AS MATERIALIZED(SELECT * FROM eligible WHERE ci_id>$6 ORDER BY ci_id LIMIT $7)
 SELECT (SELECT count(*) FROM eligible),coalesce((SELECT jsonb_agg(jsonb_build_object('asset',` + assetBody + `,'placement',` + placementBody + `,'model',NULL,'expected_gpu_count',NULL,'details_deferred',true) ORDER BY a.ci_id)
 FROM page a JOIN cmdb.asset_version av ON av.tenant_id=a.tenant_id AND av.ci_id=a.ci_id AND av.revision=a.asset_revision
 LEFT JOIN asset_locations p ON p.asset_id=a.ci_id LEFT JOIN assets rack ON rack.ci_id=p.rack_id
 LEFT JOIN cmdb.rack_placement_period pp ON pp.tenant_id=a.tenant_id AND pp.period_id=p.period_id),'[]')`
	var total int
	var raw []byte
	var err error
	if network {
		err = s.readTopologyProjection(r.Context(), query, args, &total, &raw)
	} else {
		err = s.IAM.Pool.QueryRow(r.Context(), query, args...).Scan(&total, &raw)
	}
	if err != nil {
		return err
	}
	nodes := []api.TopologyNode{}
	if err := json.Unmarshal(raw, &nodes); err != nil {
		return err
	}
	more := len(nodes) > t.Limit
	if more {
		nodes = nodes[:t.Limit]
	}
	var next *string
	if more {
		next = nextCatalogCursor(t.Binding, "", nodes[len(nodes)-1].Asset.AssetId)
	}
	view := api.TopologySubgraphView("assets")
	iam.JSON(w, 200, api.TopologySubgraph{Context: t.Context, View: &view, Nodes: nodes, Coverage: topologyCoverage(total, total, len(nodes), "asset", more), HasMore: more, NextCursor: next})
	return nil
}
