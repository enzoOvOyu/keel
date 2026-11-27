package cmdb

import (
	"encoding/json"
	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	api "keel/services/api/internal/platform/httpapi"
	"net/http"
)

const overviewLocationSummarySQL = overviewAssetsCTE + overviewScopeAssets + `, model_gpu AS MATERIALIZED(
 SELECT c.model_revision_id,sum(c.quantity)::integer n FROM cmdb.component_template c WHERE c.component_type='gpu' AND c.model_revision_id IN(SELECT model_revision_id FROM scoped_assets WHERE asset_type IN('server','rack_scale_system')) GROUP BY c.model_revision_id
 ), inventory AS MATERIALIZED(SELECT a.*,CASE WHEN a.asset_type='rack' THEN a.ci_id ELSE a.rack_id END location_rack FROM scoped_assets a),
 stats AS(SELECT location_rack,count(*) FILTER(WHERE asset_type<>'rack')::integer asset_count,count(*) FILTER(WHERE asset_type='server')::integer server_count,count(*) FILTER(WHERE asset_type='management_server')::integer management_server_count,count(*) FILTER(WHERE asset_type='storage')::integer storage_count,count(*) FILTER(WHERE asset_type='rack_scale_system')::integer rack_scale_system_count,count(*) FILTER(WHERE asset_type='compute_tray')::integer compute_tray_count,count(*) FILTER(WHERE asset_type='switch')::integer switch_count,
 CASE WHEN count(*) FILTER(WHERE asset_type IN('server','rack_scale_system') AND mg.n IS NULL AND lower(source_role) NOT IN ('cpu_compute','cpu_server','management_server','storage_server'))>0 THEN NULL ELSE coalesce(sum(mg.n) FILTER(WHERE asset_type IN('server','rack_scale_system')),0)::integer END expected_gpu_count
 FROM inventory i LEFT JOIN model_gpu mg USING(model_revision_id) GROUP BY location_rack),
 groups AS MATERIALIZED(SELECT s.*,CASE WHEN location_rack IS NULL THEN 'unplaced' ELSE 'rack:'||location_rack::text END group_id,coalesce(r.display_name,'未落位 / Unplaced') label FROM stats s LEFT JOIN assets r ON r.ci_id=s.location_rack),
 page AS MATERIALIZED(SELECT * FROM groups WHERE (label COLLATE "C"||chr(1)||group_id)>$6 COLLATE "C" ORDER BY label COLLATE "C",group_id LIMIT $7)
 SELECT (SELECT count(*) FROM scoped_assets),(SELECT count(*) FROM groups),coalesce((SELECT asset_count FROM groups WHERE location_rack IS NULL),0),coalesce((SELECT jsonb_agg(jsonb_build_object('group_id',group_id,'kind',CASE WHEN location_rack IS NULL THEN 'unplaced' ELSE 'rack' END,'label',label,'ci_id',location_rack,'parent_group_id',NULL,'role',NULL,'asset_type',NULL,'asset_count',asset_count,'server_count',server_count,'management_server_count',management_server_count,'storage_count',storage_count,'rack_scale_system_count',rack_scale_system_count,'compute_tray_count',compute_tray_count,'switch_count',switch_count,'expected_gpu_count',expected_gpu_count,'rack_count',CASE WHEN location_rack IS NULL THEN 0 ELSE 1 END,'location_state',CASE WHEN location_rack IS NULL THEN 'unknown' ELSE 'rack_only' END,'location_level',CASE WHEN location_rack IS NULL THEN 'unknown' ELSE 'rack' END,'expandable',true) - CASE WHEN EXISTS(SELECT 1 FROM assets WHERE asset_type='rack_scale_system') THEN ARRAY[]::text[] ELSE ARRAY['management_server_count','storage_count'] END ORDER BY label COLLATE "C",group_id) FROM page),'[]')`

// Global默认只读位置/资产窄摘要。位置未知不影响已知Rack，不构造Pod/DC，也不查询端口和连接。
func (s *Service) topologyLocationSummary(w http.ResponseWriter, r *http.Request, t topologyRead) error {
	args := append(append([]any{}, t.Args...), t.Cursor.Key, t.Limit+1)
	query := overviewLocationSummarySQL
	var total, groupTotal, unplacedTotal int
	var raw []byte
	if err := s.readTopologyProjection(r.Context(), query, args, &total, &groupTotal, &unplacedTotal, &raw); err != nil {
		return err
	}
	groups := []api.TopologyGroup{}
	if err := json.Unmarshal(raw, &groups); err != nil {
		return err
	}
	more := len(groups) > t.Limit
	if more {
		groups = groups[:t.Limit]
	}
	var next *string
	if more {
		last := groups[len(groups)-1]
		next = nextCatalogCursor(t.Binding, last.Label+"\x01"+last.GroupId, uuid.Nil)
	}
	visible := 0
	for _, g := range groups {
		visible += g.AssetCount
		if g.Kind == "rack" {
			visible++
		}
	}
	emptyGroups := []api.TopologyGroup{}
	emptyBundles := []api.TopologyBundle{}
	no := false
	view := api.TopologySubgraphView("hierarchy")
	support := api.TopologySubgraphSupportState("available")
	iam.JSON(w, 200, struct {
		api.TopologySubgraph
		BundleNextCursor *string `json:"bundle_next_cursor"`
	}{api.TopologySubgraph{Context: t.Context, View: &view, Nodes: []api.TopologyNode{}, Groups: &groups, GroupTotal: &groupTotal, UnplacedAssetCount: &unplacedTotal, BoundaryGroups: &emptyGroups, Bundles: &emptyBundles, Coverage: topologyCoverage(total, total, visible, "asset", more), ConnectionCoverage: ptrCoverage(topologyCoverage(0, 0, 0, "connection", false)), HasMore: more, NextCursor: next, BundleHasMore: &no, SupportState: &support}, nil})
	return nil
}
func ptrCoverage(c api.TopologyCoverage) *api.TopologyCoverage { return &c }
func (s *Service) topologyUnavailableLayer(w http.ResponseWriter, r *http.Request, t topologyRead) error {
	layer := r.URL.Query().Get("layer")
	if layer != "logical" && layer != "operational" {
		return iam.Invalid
	}
	view := api.TopologySubgraphView("fabric")
	l := api.TopologySubgraphLayer(layer)
	support := api.TopologySubgraphSupportState("unsupported")
	missing := []string{layer + "_network_projection"}
	groups := []api.TopologyGroup{}
	bundles := []api.TopologyBundle{}
	no := false
	iam.JSON(w, 200, struct {
		api.TopologySubgraph
		BundleNextCursor *string `json:"bundle_next_cursor"`
	}{api.TopologySubgraph{Context: t.Context, View: &view, Layer: &l, SupportState: &support, MissingFields: &missing, Nodes: []api.TopologyNode{}, Groups: &groups, BoundaryGroups: &groups, Bundles: &bundles, Coverage: topologyCoverage(0, 0, 0, "asset", false), ConnectionCoverage: ptrCoverage(topologyCoverage(0, 0, 0, "connection", false)), HasMore: false, BundleHasMore: &no}, nil})
	return nil
}
