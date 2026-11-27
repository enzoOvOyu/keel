package cmdb

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	api "keel/services/api/internal/platform/httpapi"
	"net/http"
)

// 角色骨架与原始CI分开；所有组与束均是同一Snapshot上的确定性只读投影。
func overviewNetworkSQL(t topologyRead, mode, grouping string) string {
	requested := topologyLiteral(t.NetworkScope)
	if t.NetworkScope == "" {
		if mode == "global" {
			requested = "'*'"
		} else {
			requested = "coalesce((SELECT key FROM scope_counts WHERE parent_key IS NULL ORDER BY (key NOT LIKE 'planned-plane:%'),n DESC,key LIMIT 1),'unclassified')"
		}
	}
	groupID := `jsonb_build_array('role',a.asset_type,a.source_role)::text`
	kind := `'role_group'::text`
	if grouping == "architecture" {
		groupID = `CASE WHEN a.asset_type IN('server','compute_tray') THEN jsonb_build_array('rack-role',a.asset_type,a.source_role,a.rack_id)::text ELSE jsonb_build_array('role',a.asset_type,a.source_role)::text END`
		kind = `CASE WHEN a.asset_type IN('server','compute_tray') THEN 'host_group' ELSE 'role_group' END`
	}
	if mode == "global" {
		groupID = `CASE WHEN a.asset_type='rack' THEN 'rack:'||a.ci_id::text WHEN a.rack_id IS NOT NULL THEN 'rack:'||a.rack_id::text ELSE 'unplaced' END`
		kind = `CASE WHEN a.asset_type='rack' OR a.rack_id IS NOT NULL THEN 'rack' ELSE 'unplaced' END`
	}
	predicate := `(a.ci_id IN(SELECT id FROM network_members))`
	if mode == "global" {
		predicate = "true"
	}
	label := `coalesce(nullif(min(source_role),''),min(asset_type))`
	if grouping == "architecture" || mode == "global" {
		label = `CASE WHEN kind IN('rack','host_group') THEN coalesce(min(location_label),'未落位 / Unplaced') WHEN kind='unplaced' THEN '未落位 / Unplaced' ELSE coalesce(nullif(min(source_role),''),min(asset_type)) END`
	}
	return overviewAssetsCTE + overviewLinksCTE + overviewScopeAssets + `, scope_counts AS MATERIALIZED(` + topologyNetworkConnectionScopeCounts + `
 UNION ALL SELECT 'unclassified',NULL,0 WHERE NOT EXISTS(SELECT 1 FROM raw_links WHERE network_scope IS NULL)
 ), chosen_scope AS(SELECT ` + requested + ` key), links AS MATERIALIZED(
 SELECT raw_links.*,CASE WHEN planned_plane_scope=k.key THEN k.key ELSE coalesce(network_scope,'unclassified') END bundle_scope
 FROM raw_links CROSS JOIN chosen_scope k WHERE k.key='*' OR ` + topologyNetworkScopeFilter("k.key") + `
 ), network_members AS MATERIALIZED(
 SELECT owner_asset_a_id id FROM links UNION SELECT owner_asset_b_id FROM links
 UNION SELECT owner_asset_id FROM interfaces WHERE 'purpose:'||network_purpose=(SELECT key FROM chosen_scope)
 UNION SELECT ci_id FROM assets WHERE (SELECT key FROM chosen_scope)='role:oob' AND lower(source_role) IN('oob-leaf','oob-spine','oob switch','oob-switch')
 UNION SELECT ci_id FROM assets WHERE (SELECT key FROM chosen_scope)='unclassified' AND ci_id NOT IN(SELECT owner_asset_a_id FROM raw_links WHERE network_scope IS NOT NULL UNION SELECT owner_asset_b_id FROM raw_links WHERE network_scope IS NOT NULL)
 ), display_assets AS MATERIALIZED(
 SELECT a.*,p.rack_id,rl.display_name location_label,EXISTS(SELECT 1 FROM scoped_assets sa WHERE sa.ci_id=a.ci_id) is_primary FROM assets a LEFT JOIN asset_locations p ON p.asset_id=a.ci_id LEFT JOIN assets rl ON rl.ci_id=CASE WHEN a.asset_type='rack' THEN a.ci_id ELSE p.rack_id END
 WHERE a.ci_id IN(SELECT ci_id FROM scoped_assets UNION SELECT owner_asset_a_id FROM links UNION SELECT owner_asset_b_id FROM links)
 ), grouped_assets AS MATERIALIZED(
 SELECT a.*,` + groupID + ` group_id,` + kind + ` kind FROM display_assets a WHERE ` + predicate + map[bool]string{true: "", false: " AND a.asset_type<>'rack'"}[mode == "global"] + `
 ), groups AS MATERIALIZED(
 SELECT group_id,kind,` + label + ` label,CASE WHEN kind='rack' THEN (array_agg(CASE WHEN asset_type='rack' THEN ci_id ELSE rack_id END) FILTER(WHERE asset_type='rack' OR rack_id IS NOT NULL))[1] END ci_id,
 CASE WHEN kind='host_group' THEN (array_agg(rack_id) FILTER(WHERE rack_id IS NOT NULL))[1] END parent_ci_id,
 nullif(min(source_role),'') role,CASE WHEN count(DISTINCT asset_type)=1 THEN min(asset_type) END asset_type,
 count(*) FILTER(WHERE asset_type<>'rack')::integer asset_count,count(*) FILTER(WHERE asset_type='server')::integer server_count,count(*) FILTER(WHERE asset_type='management_server')::integer management_server_count,count(*) FILTER(WHERE asset_type='storage')::integer storage_count,count(*) FILTER(WHERE asset_type='rack_scale_system')::integer rack_scale_system_count,count(*) FILTER(WHERE asset_type='compute_tray')::integer compute_tray_count,count(*) FILTER(WHERE asset_type='switch')::integer switch_count,
 count(DISTINCT CASE WHEN asset_type='rack' THEN ci_id ELSE rack_id END)::integer rack_count,bool_or(is_primary) is_primary
 FROM grouped_assets GROUP BY group_id,kind
 ), grouped_links AS MATERIALIZED(
 SELECT l.*,least(a.group_id,b.group_id) source_group_id,greatest(a.group_id,b.group_id) target_group_id FROM links l JOIN grouped_assets a ON a.ci_id=l.owner_asset_a_id JOIN grouped_assets b ON b.ci_id=l.owner_asset_b_id WHERE l.integrity='complete'
 ), bundles AS MATERIALIZED(
 SELECT source_group_id,target_group_id,bundle_scope network_scope,media,technology,count(*)::integer connection_count,count(DISTINCT cable_id)::integer cable_count,
 jsonb_build_array(source_group_id,target_group_id,bundle_scope,media,technology)::text key FROM grouped_links GROUP BY source_group_id,target_group_id,bundle_scope,media,technology
 )`
}

const overviewGroupBody = `(jsonb_build_object('group_id',g.group_id,'kind',g.kind,'label',g.label,'ci_id',g.ci_id,'parent_ci_id',g.parent_ci_id,'parent_group_id',NULL,'role',g.role,'asset_type',g.asset_type,'asset_count',g.asset_count,'server_count',g.server_count,'management_server_count',g.management_server_count,'storage_count',g.storage_count,'rack_scale_system_count',g.rack_scale_system_count,'compute_tray_count',g.compute_tray_count,'switch_count',g.switch_count,'rack_count',g.rack_count,'location_level',CASE WHEN g.kind='rack' THEN 'rack' ELSE 'unknown' END,'location_state',CASE WHEN g.kind IN('rack','host_group') AND g.rack_count>0 THEN 'rack_only' WHEN g.kind IN('unplaced','host_group') THEN 'unknown' ELSE 'not_applicable' END,'expandable',true) - CASE WHEN EXISTS(SELECT 1 FROM assets WHERE asset_type='rack_scale_system') THEN ARRAY[]::text[] ELSE ARRAY['management_server_count','storage_count'] END)`

func (s *Service) topologyGlobalOverview(w http.ResponseWriter, r *http.Request) error {
	t, err := s.topologyAccess(r)
	if err != nil {
		return err
	}
	switch r.URL.Query().Get("view") {
	case "assets":
		return s.topologyOverviewDirectory(w, r, t, false)
	case "relationships":
		return s.overviewNetworkGraph(w, r, t, "global", "location")
	case "", "summary":
		t.Args[4] = ""
		return s.topologyLocationSummary(w, r, t)
	default:
		return iam.Invalid
	}
}
func (s *Service) topologyNetworkOverview(w http.ResponseWriter, r *http.Request) error {
	t, err := s.topologyAccess(r)
	if err != nil {
		return err
	}
	switch r.URL.Query().Get("view") {
	case "assets":
		return s.topologyOverviewDirectory(w, r, t, true)
	case "atlas", "atlas_assets":
		if r.URL.Query().Get("layer") == "" || r.URL.Query().Get("layer") == "physical" {
			return s.topologyNetworkAtlas(w, r, t, r.URL.Query().Get("view") == "atlas_assets")
		}
	}
	if r.URL.Query().Get("layer") != "" && r.URL.Query().Get("layer") != "physical" {
		return s.topologyUnavailableLayer(w, r, t)
	}
	grouping := r.URL.Query().Get("group_by")
	if grouping == "" {
		grouping = "role_summary"
	}
	if grouping != "role_summary" && grouping != "architecture" {
		return iam.Invalid
	}
	return s.overviewNetworkGraph(w, r, t, "network", grouping)
}
func overviewNetworkResponseSQL(t topologyRead, mode, grouping string) string {
	return overviewNetworkSQL(t, mode, grouping) + `, gp AS MATERIALIZED(SELECT * FROM groups WHERE is_primary AND group_id>$6 ORDER BY group_id LIMIT $7),bp AS MATERIALIZED(SELECT * FROM bundles WHERE key>$8 ORDER BY key LIMIT $9),
 shown_groups AS MATERIALIZED(SELECT * FROM groups WHERE group_id IN(SELECT group_id FROM gp UNION SELECT source_group_id FROM bp UNION SELECT target_group_id FROM bp)),
 previews AS(SELECT ga.*,row_number() OVER(PARTITION BY group_id ORDER BY display_name COLLATE "C",ci_id) n FROM grouped_assets ga WHERE ga.asset_type='switch' AND ga.group_id IN(SELECT group_id FROM shown_groups)),
 preview_page AS MATERIALIZED(SELECT * FROM previews WHERE n<=16 AND ` + map[bool]string{true: "false", false: "true"}[mode == "global"] + ` ORDER BY n,group_id LIMIT greatest(0,200-(SELECT count(*) FROM shown_groups)))
 SELECT (SELECT key FROM chosen_scope),(SELECT count(*) FROM scoped_assets WHERE asset_type<>'rack'),(SELECT count(*) FROM grouped_assets WHERE is_primary AND asset_type<>'rack'),(SELECT count(*) FROM links),(SELECT count(*) FROM grouped_links),(SELECT count(*) FROM groups WHERE is_primary),
 coalesce((SELECT jsonb_agg(` + overviewGroupBody + `||jsonb_build_object('member_preview',coalesce((SELECT jsonb_agg(` + topologyAssetBody("av", "p.model_revision_id", "p.source_role", true) + ` ORDER BY p.display_name COLLATE "C",p.ci_id) FROM preview_page p JOIN cmdb.asset_version av ON av.tenant_id=p.tenant_id AND av.ci_id=p.ci_id AND av.revision=p.asset_revision WHERE p.group_id=g.group_id),'[]'),'members_has_more',g.asset_count>(SELECT count(*) FROM preview_page p WHERE p.group_id=g.group_id)) ORDER BY g.group_id) FROM shown_groups g),'[]'),
 coalesce((SELECT jsonb_agg(jsonb_build_object('bundle_id',key,'source_group_id',source_group_id,'target_group_id',target_group_id,'internal',source_group_id=target_group_id,'network_scope',network_scope,'fact_state',$3,'media_type',media,'technology',technology,'connection_count',connection_count,'cable_count',cable_count,'member_query_ref',key) ORDER BY key) FROM bp),'[]'),
 coalesce((SELECT jsonb_agg(jsonb_build_object('key',key,'parent_key',parent_key,'count',n) ORDER BY n DESC,key) FROM scope_counts),'[]'),
 EXISTS(SELECT 1 FROM members m JOIN cmdb.hardware_relation_period h ON h.tenant_id=m.tenant_id AND h.period_id=m.hardware_relations_ref WHERE m.section='hardware_relations' AND h.technology='nvlink' AND h.fact_state=$3),
 coalesce((SELECT jsonb_agg(group_id ORDER BY group_id) FROM gp),'[]')`
}

func (s *Service) overviewNetworkGraph(w http.ResponseWriter, r *http.Request, t topologyRead, mode, grouping string) error {
	t.Args[4] = "" // 搜索是独立目录/高亮，不能剪断图中的关系。
	bl, err := topologyLimit(r, "bundle_limit", 48, 48)
	if err != nil {
		return err
	}
	bc, binding, err := topologyWindow(r, t, "bundle_cursor", bl)
	if err != nil {
		return err
	}
	args := append(append([]any{}, t.Args...), t.Cursor.Key, min(t.Limit, 100)+1, bc.Key, bl+1)
	query := overviewNetworkResponseSQL(t, mode, grouping)
	var resolved string
	var total, included, links, complete, groupTotal int
	var gr, br, sr, idsRaw []byte
	var hardware bool
	if err = s.readTopologyProjection(r.Context(), query, args, &resolved, &total, &included, &links, &complete, &groupTotal, &gr, &br, &sr, &hardware, &idsRaw); err != nil {
		return err
	}
	all := []api.TopologyGroup{}
	bundles := []api.TopologyBundle{}
	ids := []string{}
	counts := []struct {
		Key       string  `json:"key"`
		ParentKey *string `json:"parent_key"`
		Count     int     `json:"count"`
	}{}
	for _, v := range []struct {
		raw []byte
		out any
	}{{gr, &all}, {br, &bundles}, {sr, &counts}, {idsRaw, &ids}} {
		if err = json.Unmarshal(v.raw, v.out); err != nil {
			return err
		}
	}
	more := len(ids) > min(t.Limit, 100)
	if more {
		ids = ids[:min(t.Limit, 100)]
	}
	shown := map[string]bool{}
	for _, id := range ids {
		shown[id] = true
	}
	groups, boundary := []api.TopologyGroup{}, []api.TopologyGroup{}
	for _, g := range all {
		if shown[g.GroupId] {
			groups = append(groups, g)
		} else {
			boundary = append(boundary, g)
		}
	}
	bmore := len(bundles) > bl
	if bmore {
		bundles = bundles[:bl]
	}
	var next, bnext *string
	if more && len(ids) > 0 {
		next = nextCatalogCursor(t.Binding, ids[len(ids)-1], uuid.Nil)
	}
	if bmore {
		bnext = nextCatalogCursor(binding, bundles[len(bundles)-1].BundleId, uuid.Nil)
	}
	actualScope := t.NetworkScope
	if mode == "network" {
		t.NetworkScope = resolved
	}
	visible := 0
	for i := range bundles {
		b := &bundles[i]
		visible += b.ConnectionCount
		b.MemberQueryRef = topologyEncodeMember(topologyMemberRef{Binding: topologyMemberBinding(r, t), View: mode, GroupBy: grouping, Row: b.SourceGroupId, Column: b.TargetGroupId, Media: b.MediaType, Technology: derefString(b.Technology), Network: derefString(b.NetworkScope)})
		b.BundleId = revisionHash([]any{t.Manifest.CmdbRevision.SnapshotHash, b.BundleId})
	}
	scopes := []api.TopologyNetworkScope{}
	for _, v := range counts {
		d := topologyNetworkDescriptor(v.Key, []string{"cmdb_revision:" + t.Manifest.CmdbRevision.RevisionId.String() + ":connections"})
		d.ParentScopeKey = v.ParentKey
		n := v.Count
		d.ConnectionCount = &n
		scopes = append(scopes, d)
	}
	if hardware {
		scopes = append(scopes, topologyNetworkDescriptor("hardware:nvlink", []string{"cmdb_revision:" + t.Manifest.CmdbRevision.RevisionId.String() + ":hardware_relations"}))
	}
	t.Context.NetworkScopes = &scopes
	assetVisible := 0
	for _, g := range groups {
		assetVisible += g.AssetCount
	}
	view := api.TopologySubgraphView("fabric")
	if mode == "global" {
		view = "hierarchy"
		t.NetworkScope = actualScope
	}
	support := api.TopologySubgraphSupportState("available")
	layer := api.TopologySubgraphLayer("physical")
	iam.JSON(w, 200, struct {
		api.TopologySubgraph
		BundleNextCursor *string `json:"bundle_next_cursor"`
	}{api.TopologySubgraph{Context: t.Context, View: &view, Groups: &groups, BoundaryGroups: &boundary, Bundles: &bundles, Nodes: []api.TopologyNode{}, GroupTotal: &groupTotal, Coverage: topologyCoverage(total, included, assetVisible, "asset", more), ConnectionCoverage: ptrCoverage(topologyCoverage(links, complete, visible, "connection", bmore)), HasMore: more, NextCursor: next, BundleHasMore: &bmore, Layer: &layer, SupportState: &support, ResolvedNetworkScope: &resolved}, bnext})
	return nil
}
func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func overviewBundleSelection(r *http.Request, t topologyRead, ref topologyMemberRef, port, asset, candidate uuid.UUID) (string, []any, error) {
	if ref.View != "global" && ref.View != "network" {
		return "", nil, iam.Invalid
	}
	if ref.View == "network" && ref.GroupBy != "role_summary" && ref.GroupBy != "architecture" {
		return "", nil, iam.Invalid
	}
	args := append(append([]any{}, t.Args...), t.Cursor.ID, t.Limit+1, port, asset, candidate, ref.Row, ref.Column, ref.Media, ref.Network, ref.Technology)
	filter := ""
	integrity, err := topologyIntegrityFilter(r.URL.Query().Get("status"))
	if err != nil {
		return "", nil, err
	}
	filter += integrity
	if cable, err := queryUUID(r, "cable_id"); err != nil {
		return "", nil, err
	} else if cable != uuid.Nil {
		filter += " AND cable_id=" + topologyLiteral(cable.String()) + "::uuid"
	}
	return overviewNetworkSQL(t, ref.View, ref.GroupBy) + `, eligible AS MATERIALIZED(SELECT * FROM grouped_links WHERE source_group_id=$11 AND target_group_id=$12 AND media=$13 AND bundle_scope=$14 AND technology=$15 AND ($8='00000000-0000-0000-0000-000000000000'::uuid OR $8 IN(physical_port_a_id,physical_port_b_id,endpoint_a_id,endpoint_b_id)) AND ($9='00000000-0000-0000-0000-000000000000'::uuid OR $9 IN(owner_asset_a_id,owner_asset_b_id)) AND ($10='00000000-0000-0000-0000-000000000000'::uuid OR connection_id=$10)` + filter + `)`, args, nil
}

// Interactive projections spend more time compiling their shared CTEs than reading
// the captured members. Keep this setting local to the existing read-only query.
func (s *Service) readTopologyProjection(ctx context.Context, query string, args []any, destinations ...any) error {
	tx, err := s.IAM.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SET LOCAL jit = off"); err != nil {
		return err
	}
	if err = tx.QueryRow(ctx, query, args...).Scan(destinations...); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
