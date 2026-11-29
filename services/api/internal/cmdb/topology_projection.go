package cmdb

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	api "keel/services/api/internal/platform/httpapi"
)

func topologyLiteral(v string) string { return "'" + strings.ReplaceAll(v, "'", "''") + "'" }
func topologyQueryCTE(t topologyRead) string {
	if t.NetworkScope == "" {
		return topologyCTE
	}
	return topologySourcesCTE + ", links AS (SELECT * FROM raw_links WHERE " + topologyNetworkScopeFilter(topologyLiteral(t.NetworkScope)) + ")"
}
func topologyCoverage(total, included, visible int, unit string, partial bool) api.TopologyCoverage {
	u := api.TopologyCoverageUnit(unit)
	return api.TopologyCoverage{Total: total, Included: included, Excluded: total - included, Visible: &visible, Unit: &u, Partial: partial}
}
func topologyLimit(r *http.Request, key string, def, max int) (int, error) {
	if r.URL.Query().Get(key) == "" {
		return def, nil
	}
	n, e := strconv.Atoi(r.URL.Query().Get(key))
	if e != nil || n < 1 || n > max {
		return 0, iam.Invalid
	}
	return n, nil
}

// Independent keysets deliberately omit other window positions from their binding.
func topologyWindow(r *http.Request, t topologyRead, key string, limit int) (listCursor, string, error) {
	q := r.URL.Query()
	for _, v := range []string{"cursor", "row_cursor", "column_cursor", "bundle_cursor", "row_limit", "column_limit", "bundle_limit", "detail"} {
		q.Del(v)
	}
	binding := revisionHash([]any{topologyMemberBinding(r, t), r.URL.Path, q.Encode(), key, limit})
	cur, err := topologyScopedCursor(r.URL.Query().Get(key), binding)
	return cur, binding, err
}

func topologyScopedCursor(token, binding string) (listCursor, error) {
	cur := listCursor{}
	if token != "" {
		b, e := base64.RawURLEncoding.DecodeString(token)
		if e != nil || json.Unmarshal(b, &cur) != nil {
			return cur, iam.Invalid
		}
		if cur.Scope != binding {
			return cur, failure(409, "CURSOR_SCOPE_MISMATCH", "Window belongs to different filters or revision")
		}
	}
	return cur, nil
}
func (s *Service) topologyContext(r *http.Request, t *topologyRead) error {
	stage := api.TopologyContextStage("planning")
	t.Context.Stage = &stage
	unavailable := "No accepted observations or qualified producer delivery"
	sources := []api.TopologyStageSource{}
	if t.Context.ReleaseId != nil {
		sources = append(sources, api.TopologyStageSource{Producer: "kickoff", CmdbRevisionId: t.Manifest.CmdbRevision.RevisionId, ReleaseId: t.Context.ReleaseId, SourceRevisionIds: t.Manifest.SourceRevisionIds, EvidenceRefs: []string{}})
	}
	stages := []api.TopologyStageAvailability{{Stage: "planning", State: "available", Sources: sources}, {Stage: "network_implementation", State: "unavailable", Reason: &unavailable, Sources: []api.TopologyStageSource{}}, {Stage: "installed", State: "unavailable", Reason: &unavailable, Sources: []api.TopologyStageSource{}}}
	t.Context.StageAvailability = &stages
	gaps := []api.TopologyRequirementGap{{RequirementIds: []string{"D07"}, Kind: "producer_pending", AffectedViews: []api.TopologyRequirementGapAffectedViews{"fabric", "racks"}, AffectedCapability: "actual_lifecycle", Message: unavailable, Action: "await_producer", Count: 1}, {RequirementIds: []string{"G01"}, Kind: "projection_unavailable", AffectedViews: []api.TopologyRequirementGapAffectedViews{"global"}, AffectedCapability: "upper_location_hierarchy", Message: "This captured revision has no canonical upper-location hierarchy section; known rack placements remain available", Action: "implementation", Count: 1}}
	gaps = append(gaps, api.TopologyRequirementGap{RequirementIds: []string{"N02"}, Kind: "projection_unavailable", AffectedViews: []api.TopologyRequirementGapAffectedViews{"fabric", "cabling"}, AffectedCapability: "unrecorded_fabric_rail_mapping", Message: "Explicit planned wiring is available when captured. Interface purposes alone do not establish Fabric membership or Rail identity.", Action: "implementation", Count: 1})
	t.Context.Gaps = &gaps
	return nil
}

const topologyNetworkScopesSQL = topologyCTE + `, catalog AS (
 SELECT key,parent_key,'connections' section,n FROM (` + topologyNetworkConnectionScopeCounts + `) counts
 UNION ALL SELECT DISTINCT 'purpose:'||network_purpose,NULL,'interfaces',NULL::integer FROM interfaces WHERE network_purpose<>''
 UNION ALL SELECT DISTINCT 'role:oob',NULL,'assets',NULL::integer FROM assets WHERE lower(source_role) IN('oob-leaf','oob-spine','oob switch','oob-switch')
 UNION ALL SELECT DISTINCT 'hardware:nvlink',NULL,'hardware_relations',NULL::integer FROM members m
 JOIN cmdb.hardware_relation_period h ON h.tenant_id=m.tenant_id AND h.period_id=m.hardware_relations_ref
 WHERE m.section='hardware_relations' AND h.technology='nvlink' AND h.fact_state=$3
), scopes AS (
 SELECT key,parent_key,sum(n) connections,array_agg('cmdb_revision:'||$2::text||':'||section ORDER BY section) refs
 FROM catalog GROUP BY key,parent_key
 UNION ALL SELECT 'unclassified',NULL,0,ARRAY[]::text[] WHERE NOT EXISTS(SELECT 1 FROM catalog WHERE key='unclassified')
) SELECT coalesce(jsonb_agg(to_jsonb(s) ORDER BY (key='unclassified'),key),'[]') FROM scopes s`

// Context is fetched once by the shell; detail reads never rebuild the scope catalog.
func (s *Service) topologyGetContext(w http.ResponseWriter, r *http.Request) error {
	t, e := s.topologyAccess(r)
	if e != nil {
		return e
	}
	if e = s.topologyWorkingAvailability(r, &t); e != nil {
		return e
	}
	if r.URL.Query().Get("include_networks") == "false" {
		iam.JSON(w, 200, t.Context)
		return nil
	}
	var raw []byte
	if e = s.readTopologyProjection(r.Context(), topologyNetworkScopesSQL, t.Args, &raw); e != nil {
		return e
	}
	var rows []struct {
		Key         string   `json:"key"`
		ParentKey   *string  `json:"parent_key"`
		References  []string `json:"refs"`
		Connections *int     `json:"connections"`
	}
	if e = json.Unmarshal(raw, &rows); e != nil {
		return e
	}
	scopes := make([]api.TopologyNetworkScope, 0, len(rows))
	for _, row := range rows {
		scope := topologyNetworkDescriptor(row.Key, row.References)
		scope.ParentScopeKey = row.ParentKey
		scope.ConnectionCount = row.Connections
		scopes = append(scopes, scope)
	}
	t.Context.NetworkScopes = &scopes

	iam.JSON(w, 200, t.Context)
	return nil
}

// Scope filtering is separate from display pagination; no page becomes the engineering denominator.
const topologyScopedAssets = `, scoped_assets AS MATERIALIZED (
 SELECT a.*,p.rack_id FROM assets a LEFT JOIN asset_locations p ON p.asset_id=a.ci_id
 WHERE a.asset_type<>'cable' AND ($4='00000000-0000-0000-0000-000000000000'::uuid OR a.ci_id=$4 OR p.rack_id=$4)
 AND ($5='' OR a.display_name ILIKE '%'||$5||'%' OR a.ci_id::text=$5 OR EXISTS(SELECT 1 FROM aliases x WHERE x.ci_id=a.ci_id AND (x.raw_value ILIKE '%'||$5||'%' OR x.normalized_value ILIKE '%'||$5||'%')))
)`

func topologyFabricOptions(view, groupBy, relationship string) (string, string, error) {
	if groupBy == "" {
		groupBy = "device"
	}
	if relationship == "" {
		relationship = "all"
	}
	if (groupBy != "device" && groupBy != "role") || (relationship != "all" && relationship != "leaf_spine" && relationship != "server_leaf") || (view != "fabric" && groupBy != "device") {
		return "", "", iam.Invalid
	}
	return groupBy, relationship, nil
}

func topologyRelationshipPredicate(relationship string) string {
	switch relationship {
	case "server_leaf":
		return `((a_type IN('server','compute_tray') AND b_type='switch' AND b_role='leaf') OR (b_type IN('server','compute_tray') AND a_type='switch' AND a_role='leaf'))`
	case "leaf_spine":
		return `(a_type='switch' AND b_type='switch' AND ((a_role='leaf' AND b_role='spine') OR (a_role='spine' AND b_role='leaf')))`
	default:
		return "true"
	}
}

// Scope membership comes from captured endpoints/purpose/roles, never display names.
func topologyNetworkAssetPredicate(networkScope, alias string, racks bool) string {
	if networkScope == "" {
		return "true"
	}
	p := alias + `.ci_id IN(SELECT owner_asset_a_id FROM links UNION SELECT owner_asset_b_id FROM links)`
	if networkScope == "role:oob" {
		p += ` OR lower(` + alias + `.source_role) IN('oob-leaf','oob-spine','oob switch','oob-switch')`
	}
	if networkScope == "hardware:nvlink" {
		p += ` OR ` + alias + `.ci_id IN(SELECT component.root_asset_id FROM members rm JOIN cmdb.hardware_relation_period relation ON relation.tenant_id=rm.tenant_id AND relation.period_id=rm.hardware_relations_ref JOIN members cm ON cm.section='components' AND cm.object_id IN(relation.from_ci_id,relation.to_ci_id) JOIN cmdb.hardware_component_period component ON component.tenant_id=cm.tenant_id AND component.period_id=cm.components_ref WHERE rm.section='hardware_relations' AND relation.technology='nvlink' AND relation.fact_state=$3)`
	}
	if strings.HasPrefix(networkScope, "purpose:") {
		p += ` OR ` + alias + `.ci_id IN(SELECT owner_asset_id FROM interfaces WHERE network_purpose=` + topologyLiteral(strings.TrimPrefix(networkScope, "purpose:")) + `)`
	}
	if racks {
		p = `(` + p + `) OR (` + alias + `.asset_type='rack' AND ` + alias + `.ci_id IN(SELECT pl.rack_id FROM asset_locations pl JOIN assets member ON member.ci_id=pl.asset_id WHERE (` + topologyNetworkAssetPredicate(networkScope, "member", false) + `)))`
	}
	return p
}

func topologyGrouping(view, expand, groupBy, relationship, networkScope string) string {
	base := `CASE WHEN a.asset_type='rack' THEN 'rack:'||a.ci_id::text WHEN a.rack_id IS NOT NULL THEN 'rack:'||a.rack_id::text ELSE 'unplaced' END`
	if view == "fabric" {
		base = `'device:'||a.ci_id::text`
		if groupBy == "role" {
			base = `CASE WHEN a.asset_type IN('server','compute_tray') THEN 'hosts:'||coalesce(a.rack_id::text,'unplaced') WHEN a.source_role<>'' THEN 'role:'||a.source_role ELSE 'role:unclassified' END`
		}
	}
	where := ""
	if view == "fabric" {
		where = " AND a.asset_type<>'rack'"
	}
	parent := "NULL::text"
	if expand != "" {
		condition := "(" + base + ")=" + topologyLiteral(expand) + " AND a.asset_type<>'rack'"
		parent = "CASE WHEN " + condition + " THEN " + topologyLiteral(expand) + " ELSE NULL::text END"
		base = "CASE WHEN " + condition + " THEN 'device:'||a.ci_id::text ELSE (" + base + ") END"
	}
	scopePredicate := topologyNetworkAssetPredicate(networkScope, "a", view == "hierarchy")
	return topologyScopedAssets + `, filtered_links AS MATERIALIZED(SELECT * FROM links WHERE ` + topologyRelationshipPredicate(relationship) + `),
 display_assets AS MATERIALIZED (
 SELECT a.*,p.rack_id,EXISTS(SELECT 1 FROM scoped_assets s WHERE s.ci_id=a.ci_id) is_primary
 FROM assets a LEFT JOIN asset_locations p ON p.asset_id=a.ci_id
 WHERE EXISTS(SELECT 1 FROM scoped_assets s WHERE s.ci_id=a.ci_id)
 OR a.ci_id IN(SELECT owner_asset_a_id FROM filtered_links UNION SELECT owner_asset_b_id FROM filtered_links)
 ), grouped_assets AS MATERIALIZED(SELECT a.*,` + base + ` group_id,` + parent + ` group_parent_id FROM display_assets a WHERE (` + scopePredicate + `)` + where + `),
 groups AS MATERIALIZED (
 SELECT group_id,
 CASE WHEN group_id LIKE 'rack:%' THEN 'rack' WHEN group_id LIKE 'device:%' THEN 'device' WHEN group_id LIKE 'role:%' THEN 'role_group' WHEN group_id='unplaced' THEN 'unplaced' WHEN group_id='unclassified' THEN 'unclassified' ELSE 'host_group' END kind,
 CASE WHEN group_id LIKE 'rack:%' THEN coalesce((SELECT display_name FROM assets WHERE ci_id=substring(group_id from 6)::uuid),'Rack') WHEN group_id LIKE 'device:%' THEN min(display_name) WHEN group_id='unplaced' THEN '未落位 / Unplaced' WHEN group_id='unclassified' THEN '未分类 / Unclassified' WHEN group_id='hosts:unplaced' THEN '未落位主机 / Unplaced hosts' WHEN group_id LIKE 'hosts:%' THEN coalesce((SELECT display_name FROM assets WHERE ci_id=substring(group_id from 7)::uuid),'Hosts') ELSE substring(group_id from 6) END label,
 CASE WHEN group_id LIKE 'rack:%' THEN substring(group_id from 6)::uuid WHEN group_id LIKE 'device:%' THEN substring(group_id from 8)::uuid END ci_id,
 CASE WHEN group_id LIKE 'role:%' THEN substring(group_id from 6) WHEN group_id LIKE 'device:%' THEN nullif(min(source_role),'') WHEN group_id LIKE 'hosts:%' THEN 'host' END role,
 bool_or(is_primary) is_primary,count(*) FILTER(WHERE asset_type<>'rack')::integer asset_count,
 count(DISTINCT CASE WHEN asset_type='rack' THEN ci_id ELSE rack_id END)::integer rack_count,
 CASE WHEN group_id LIKE 'rack:%' THEN 'rack_only' WHEN group_id IN('unplaced','hosts:unplaced') THEN 'unknown' WHEN group_id LIKE 'hosts:%' THEN 'rack_only' WHEN group_id LIKE 'device:%' AND count(rack_id)>0 THEN 'rack_only' ELSE 'not_applicable' END location_state,
 group_id NOT LIKE 'device:%' expandable,min(group_parent_id) parent_group_id
 FROM grouped_assets GROUP BY group_id
), grouped_links AS MATERIALIZED(
 SELECT l.*,least(a.group_id,b.group_id) source_group_id,greatest(a.group_id,b.group_id) target_group_id
 FROM filtered_links l JOIN grouped_assets a ON a.ci_id=l.owner_asset_a_id JOIN grouped_assets b ON b.ci_id=l.owner_asset_b_id WHERE l.integrity='complete'
), bundles AS MATERIALIZED(
 SELECT source_group_id,target_group_id,source_group_id=target_group_id internal,coalesce(network_scope,'unclassified') network_scope,media,technology,count(*)::integer connection_count,count(DISTINCT cable_id)::integer cable_count,
 source_group_id||'|'||target_group_id||'|'||coalesce(network_scope,'unclassified')||'|'||media||'|'||technology key
 FROM grouped_links GROUP BY source_group_id,target_group_id,network_scope,media,technology
)`
}

const topologyGroupBody = `jsonb_build_object('group_id',g.group_id,'kind',g.kind,'label',g.label,'ci_id',g.ci_id,'parent_group_id',g.parent_group_id,'role',g.role,'asset_count',g.asset_count,'rack_count',g.rack_count,'location_state',g.location_state,'location_level',CASE WHEN g.kind='rack' THEN 'rack' ELSE 'unknown' END,'expandable',g.expandable)`

func (s *Service) topologyProjection(w http.ResponseWriter, r *http.Request, t topologyRead, view string) error {
	if view == "racks" {
		return s.topologyRackGallery(w, r, t)
	}
	if view != "hierarchy" && view != "fabric" {
		return iam.Invalid
	}
	expand := r.URL.Query().Get("group_id")
	groupBy, relationship, e := topologyFabricOptions(view, r.URL.Query().Get("group_by"), r.URL.Query().Get("relationship"))
	if e != nil {
		return e
	}
	limit, e := topologyLimit(r, "bundle_limit", 200, 500)
	if e != nil {
		return e
	}
	cur, binding, e := topologyWindow(r, t, "bundle_cursor", limit)
	if e != nil {
		return e
	}
	args := append([]any{}, t.Args...)
	groupLimit := min(t.Limit, 100)
	args = append(args, t.Cursor.Key, groupLimit+1, cur.Key, limit+1)
	previewCTE := ""
	groupBody := topologyGroupBody
	if view == "fabric" && groupBy == "role" {
		previewCTE = `, preview_candidates AS (SELECT ga.*,row_number() OVER(PARTITION BY group_id ORDER BY ci_id) preview_rank FROM grouped_assets ga WHERE asset_type<>'rack' AND group_id IN(SELECT group_id FROM gp UNION SELECT source_group_id FROM bp UNION SELECT target_group_id FROM bp)), preview_budget AS MATERIALIZED(SELECT * FROM preview_candidates WHERE preview_rank<=16 ORDER BY preview_rank,group_id,ci_id LIMIT greatest(0,200-(SELECT count(DISTINCT group_id) FROM (SELECT group_id FROM gp UNION SELECT source_group_id FROM bp UNION SELECT target_group_id FROM bp) ids)))`
		groupBody += `||jsonb_build_object('parent_ci_id',CASE WHEN g.group_id LIKE 'hosts:%' AND g.group_id<>'hosts:unplaced' THEN substring(g.group_id from 7)::uuid END,'member_preview',coalesce((SELECT jsonb_agg(` + topologyAssetBody("mv", "ma.model_revision_id", "ma.source_role", true) + ` ORDER BY ma.ci_id) FROM preview_budget ma JOIN cmdb.asset_version mv ON mv.tenant_id=ma.tenant_id AND mv.ci_id=ma.ci_id AND mv.revision=ma.asset_revision WHERE ma.group_id=g.group_id),'[]'),'members_has_more',g.asset_count>(SELECT count(*) FROM preview_budget ma WHERE ma.group_id=g.group_id))`
	}
	assetDenominator := "true"
	if view == "fabric" {
		assetDenominator = "asset_type<>'rack'"
	}
	sql := topologyQueryCTE(t) + topologyGrouping(view, expand, groupBy, relationship, t.NetworkScope) + `, gp AS MATERIALIZED(SELECT * FROM groups WHERE is_primary AND group_id>$6 ORDER BY group_id LIMIT $7),bp AS MATERIALIZED(SELECT * FROM bundles WHERE key>$8 ORDER BY key LIMIT $9)` + previewCTE + `
 SELECT (SELECT count(*) FROM scoped_assets WHERE ` + assetDenominator + `),(SELECT count(*) FROM grouped_assets WHERE is_primary),(SELECT count(*) FROM filtered_links),(SELECT count(*) FROM grouped_links),
 coalesce((SELECT jsonb_agg(` + groupBody + ` ORDER BY g.group_id) FROM gp g),'[]'),
 coalesce((SELECT jsonb_agg(` + groupBody + ` ORDER BY g.group_id) FROM groups g WHERE g.group_id IN(SELECT source_group_id FROM bp UNION SELECT target_group_id FROM bp) AND g.group_id NOT IN(SELECT group_id FROM gp)),'[]'),
 coalesce((SELECT jsonb_agg(jsonb_build_object('bundle_id',key,'source_group_id',source_group_id,'target_group_id',target_group_id,'internal',internal,'fact_state',$3,'network_scope',network_scope,'media_type',media,'technology',technology,'connection_count',connection_count,'cable_count',cable_count,'member_query_ref',key) ORDER BY key) FROM bp),'[]')`
	var assetTotal, assetIncluded, total, included int
	var gr, br, lr []byte
	if e = s.IAM.Pool.QueryRow(r.Context(), sql, args...).Scan(&assetTotal, &assetIncluded, &total, &included, &gr, &br, &lr); e != nil {
		return e
	}
	groups, boundary, bundles := []api.TopologyGroup{}, []api.TopologyGroup{}, []api.TopologyBundle{}
	for _, v := range []struct {
		raw []byte
		out any
	}{{gr, &groups}, {br, &boundary}, {lr, &bundles}} {
		if e = json.Unmarshal(v.raw, v.out); e != nil {
			return e
		}
	}
	more := len(groups) > groupLimit
	if more {
		groups = groups[:groupLimit]
	}
	var next *string
	if more {
		next = nextCatalogCursor(t.Binding, groups[len(groups)-1].GroupId, uuid.Nil)
	}
	bmore := len(bundles) > limit
	if bmore {
		bundles = bundles[:limit]
	}
	// Keep the union of displayed and boundary groups within the node budget.
	endpointIDs := map[string]bool{}
	for _, g := range groups {
		endpointIDs[g.GroupId] = true
	}
	for i, b := range bundles {
		extra := 0
		if !endpointIDs[b.SourceGroupId] {
			extra++
		}
		if b.TargetGroupId != b.SourceGroupId && !endpointIDs[b.TargetGroupId] {
			extra++
		}
		if len(endpointIDs)+extra > 200 {
			bundles = bundles[:i]
			bmore = true
			break
		}
		endpointIDs[b.SourceGroupId], endpointIDs[b.TargetGroupId] = true, true
	}
	var bnext *string
	if bmore {
		bnext = nextCatalogCursor(binding, bundles[len(bundles)-1].BundleId, uuid.Nil)
	}
	visible := 0
	for i := range bundles {
		b := &bundles[i]
		visible += b.ConnectionCount
		ref := topologyMemberRef{Binding: topologyMemberBinding(r, t), View: view, Group: expand, GroupBy: groupBy, Relationship: relationship, Row: b.SourceGroupId, Column: b.TargetGroupId, Media: b.MediaType}
		if b.NetworkScope != nil {
			ref.Network = *b.NetworkScope
		}
		if b.Technology != nil {
			ref.Technology = *b.Technology
		}
		b.MemberQueryRef = topologyEncodeMember(ref)
		b.BundleId = revisionHash([]any{t.Context.CmdbRevision.SnapshotHash, b.BundleId})
	}
	// The lookahead group may be a real bundle endpoint; keep it as a boundary after trimming.
	all := map[string]api.TopologyGroup{}
	for _, g := range boundary {
		all[g.GroupId] = g
	}
	var allGroups []api.TopologyGroup
	_ = json.Unmarshal(gr, &allGroups)
	for _, g := range allGroups {
		all[g.GroupId] = g
	}
	shown := map[string]bool{}
	represented := 0
	for _, g := range groups {
		shown[g.GroupId] = true
		represented += g.AssetCount
		if g.Kind == "rack" {
			represented++
		}
	}
	boundary = []api.TopologyGroup{}
	needed := map[string]bool{}
	for _, b := range bundles {
		needed[b.SourceGroupId] = true
		needed[b.TargetGroupId] = true
	}
	for _, g := range allGroups {
		if needed[g.GroupId] && !shown[g.GroupId] {
			boundary = append(boundary, g)
			shown[g.GroupId] = true
		}
	}
	for _, g := range all {
		if needed[g.GroupId] && !shown[g.GroupId] {
			boundary = append(boundary, g)
			shown[g.GroupId] = true
		}
	}
	sort.Slice(boundary, func(i, j int) bool { return boundary[i].GroupId < boundary[j].GroupId })
	v := api.TopologySubgraphView(view)
	coverage := topologyCoverage(assetTotal, assetIncluded, represented, "asset", more)
	connectionCoverage := topologyCoverage(total, included, visible, "connection", bmore)
	out := api.TopologySubgraph{Context: t.Context, Nodes: []api.TopologyNode{}, View: &v, Groups: &groups, BoundaryGroups: &boundary, Bundles: &bundles, Coverage: coverage, ConnectionCoverage: &connectionCoverage, HasMore: more, NextCursor: next, BundleHasMore: &bmore, BundleNextCursor: bnext}
	iam.JSON(w, 200, struct {
		api.TopologySubgraph
		BundleNextCursor *string `json:"bundle_next_cursor"`
	}{out, bnext})
	return nil
}
func topologyEncodeMember(ref topologyMemberRef) string {
	b, _ := json.Marshal(ref)
	return base64.RawURLEncoding.EncodeToString(b)
}

func topologyAxisSQL(axes string, row bool) string {
	kind, filter := "asset", "a.asset_type='switch'"
	endpoint := "column_id"
	if row {
		endpoint = "row_id"
	}
	// Keep registered zero-connection scope objects and only the actual boundary endpoints.
	membership := "(a.ci_id IN(SELECT ci_id FROM scoped_assets) OR a.ci_id IN(SELECT " + endpoint + " FROM matrix_members))"
	switch axes {
	case "server_switch", "server_leaf":
		if !row && axes == "server_leaf" {
			filter = "a.asset_type='switch' AND a.role='leaf'"
		}
		if row {
			filter = "a.asset_type IN('server','compute_tray')"
		}
	case "rack_leaf":
		if row {
			kind = "rack"
			filter = "a.asset_type='rack'"
		} else {
			filter = "a.asset_type='switch' AND a.role='leaf'"
		}
	case "leaf_spine":
		if row {
			filter = "a.role='leaf'"
		} else {
			filter = "a.role='spine'"
		}
	case "port_pair":
		return `SELECT p.ci_id id,p.name label,'port'::text kind,NULL::text role,p.owner_asset_id,a.display_name owner_name,pl.rack_id,pl.u_start,r.display_name rack_name FROM ports p JOIN assets a ON a.ci_id=p.owner_asset_id LEFT JOIN asset_locations pl ON pl.asset_id=a.ci_id LEFT JOIN assets r ON r.ci_id=pl.rack_id WHERE p.owner_asset_id IN(SELECT ci_id FROM scoped_assets) OR p.ci_id IN(SELECT ` + endpoint + ` FROM matrix_members)`
	}
	return `SELECT a.ci_id id,a.display_name label,` + topologyLiteral(kind) + `::text kind,nullif(a.role,'') role,a.ci_id owner_asset_id,a.display_name owner_name,pl.rack_id,pl.u_start,r.display_name rack_name FROM assets a LEFT JOIN asset_locations pl ON pl.asset_id=a.ci_id LEFT JOIN assets r ON r.ci_id=pl.rack_id WHERE ` + membership + ` AND (` + filter + `)`
}
func (s *Service) topologyMatrixWindow(w http.ResponseWriter, r *http.Request, t topologyRead, axes, base, source, extra string) error {
	rl, e := topologyLimit(r, "row_limit", 24, 100)
	if e != nil {
		return e
	}
	cl, e := topologyLimit(r, "column_limit", 16, 100)
	if e != nil {
		return e
	}
	rc, rb, e := topologyWindow(r, t, "row_cursor", rl)
	if e != nil {
		return e
	}
	cc, cb, e := topologyWindow(r, t, "column_cursor", cl)
	if e != nil {
		return e
	}
	order := r.URL.Query().Get("order_by")
	if order == "" {
		order = "position"
	}
	if order != "position" && order != "name" && order != "connections" {
		return iam.Invalid
	}
	key := `lower(label) COLLATE "C"`
	if order == "position" {
		key = `(coalesce(lower(rack_name),chr(65533))||chr(1)||lpad((coalesce(u_start,999999)*1000)::bigint::text,16,'0')||chr(1)||lower(label)) COLLATE "C"`
	}
	if order == "connections" {
		key = `lpad((2147483647-connection_count)::text,12,'0') COLLATE "C"`
	}
	matrixEngineering := topologyEngineeringAxes(axes)
	dimensions := matrixEngineering || t.MatrixScope.active()
	rowSQL, colSQL := topologyAxisSQL(axes, true), topologyAxisSQL(axes, false)
	scopeAssets := topologyScopedAssets
	if t.MatrixScope.active() {
		scopeAssets = strings.Replace(scopeAssets, "WHERE a.asset_type", "WHERE (a.ci_id IN(SELECT id FROM matrix_scope_objects)"+topologyMatrixScopeUnitAsset(t)+") AND a.asset_type", 1)
		if axes == "port_pair" {
			rowSQL = strings.Replace(rowSQL, "p.owner_asset_id IN(SELECT ci_id FROM scoped_assets) OR ", "", 1)
			colSQL = strings.Replace(colSQL, "p.owner_asset_id IN(SELECT ci_id FROM scoped_assets) OR ", "", 1)
		}
		extra += `, matrix_scope_objects AS (
		 SELECT owner_asset_a_id id FROM matrix_scope UNION SELECT owner_asset_b_id FROM matrix_scope
		 UNION SELECT a_rack FROM matrix_scope UNION SELECT b_rack FROM matrix_scope )`
	}
	if matrixEngineering {
		rowSQL, colSQL = topologyEngineeringAxisSQL(t, axes, true), topologyEngineeringAxisSQL(t, axes, false)
	}
	axisBody := `jsonb_build_object('id',id,'label',label,'kind',kind,'role',role,'owner_asset_id',owner_asset_id,'owner_name',owner_name,'sort_key',sort_key,'connection_count',connection_count,'counterpart_count',counterpart_count)`
	axisBody += `||CASE WHEN owner_asset_id IS NOT NULL THEN jsonb_build_object('location',jsonb_build_object('asset_id',owner_asset_id,'rack_id',rack_id,'rack_name',rack_name,'u_start',u_start)) ELSE '{}'::jsonb END`
	if axes == "server_leaf" || axes == "leaf_spine" || axes == "rail_leaf" || axes == "spine_core" {
		extra += strings.ReplaceAll(topologyMatrixPortCounts, "MATRIX_SOURCE", source)
		axisBody += `||CASE WHEN role IN('leaf','spine','compute_super_spine','super_spine','core') THEN jsonb_build_object('registered_ports',coalesce((SELECT n FROM matrix_registered_ports c WHERE c.owner_asset_id=owner_asset_id LIMIT 1),0),'connected_ports',coalesce((SELECT n FROM matrix_active_ports c WHERE c.asset_id=id),0)) ELSE '{}'::jsonb END`
		axisBody = strings.ReplaceAll(axisBody, "c.owner_asset_id=owner_asset_id", "c.owner_asset_id=axis_item.owner_asset_id")
	}
	if axes == "gpu_path" {
		checkPeer := "false"
		if t.MatrixScope.Plane == "" && t.MatrixScope.Rail == "" {
			checkPeer = `count(DISTINCT matrix_plane) FILTER(WHERE integrity='complete' AND matrix_plane IN('A','B'))=1
			 AND EXISTS(SELECT 1 FROM matrix_facts f WHERE f.matrix_group=min_group AND f.matrix_plane='A')
			 AND EXISTS(SELECT 1 FROM matrix_facts f WHERE f.matrix_group=min_group AND f.matrix_plane='B')`
		}
		extra += `, matrix_gpu_groups AS (
			SELECT gpu_id,min(matrix_group) min_group FROM matrix_gpu_identified GROUP BY gpu_id
		), matrix_gpu_status AS (
			SELECT g.gpu_id,CASE WHEN bool_or(g.integrity='incomplete') THEN 'incomplete_endpoint'
			  WHEN ` + checkPeer + ` THEN 'missing_peer_plane'
			  WHEN bool_or(EXISTS(SELECT 1 FROM matrix_leaf_spine any_link WHERE any_link.matrix_group=g.matrix_group AND any_link.matrix_plane=g.matrix_plane)
			     AND NOT EXISTS(SELECT 1 FROM matrix_leaf_spine peer WHERE peer.leaf_id=g.switch_id AND peer.matrix_group=g.matrix_group AND peer.matrix_plane=g.matrix_plane AND peer.integrity='complete'))
			  THEN 'missing_uplink' ELSE 'recorded' END availability
			FROM matrix_gpu_identified g JOIN matrix_gpu_groups u USING(gpu_id) GROUP BY g.gpu_id,u.min_group
		)`
		axisBody += `||coalesce((SELECT jsonb_build_object('availability',availability) FROM matrix_gpu_status g WHERE g.gpu_id=id AND kind='gpu'),'{}'::jsonb)`
	}
	planeBody, railsBody := "'[]'::jsonb", "'[]'::jsonb"
	if dimensions {
		extra += topologyMatrixPlaneStatsSQL
		planeBody = topologyMatrixPlaneStatsBody
		railsBody = `coalesce((SELECT jsonb_agg(DISTINCT matrix_rail ORDER BY matrix_rail) FROM matrix_evidence WHERE matrix_rail IS NOT NULL),'[]')`
	}
	cellParts, cellGroups, rate := "media,technology,network_scope", ",media,technology,network_scope", "NULL::bigint"
	if matrixEngineering {
		cellParts, cellGroups = "'mixed'::text media,NULL::text technology,NULL::text network_scope", ""
	}
	if dimensions && axes != "fault_gpu" {
		rate = "CASE WHEN count(matrix_rate)=count(*) THEN sum(matrix_rate) END"
	}
	planeLabels := "NULL::jsonb"
	if topologyPathAxes(axes) {
		planeLabels = "jsonb_agg(DISTINCT matrix_plane ORDER BY matrix_plane) FILTER (WHERE matrix_plane IS NOT NULL)"
	}
	args := append([]any{}, t.Args...)
	args = append(args, rc.ID, rl+1, cc.ID, cl+1, rl, cl, rc.Key, cc.Key)
	sql := base + extra + scopeAssets + `,
 row_counts AS(SELECT row_id id,count(DISTINCT connection_id)::integer connection_count,count(DISTINCT column_id)::integer counterpart_count FROM matrix_members WHERE column_id IS NOT NULL GROUP BY row_id),
 column_counts AS(SELECT column_id id,count(DISTINCT connection_id)::integer connection_count,count(DISTINCT row_id)::integer counterpart_count FROM matrix_members WHERE row_id IS NOT NULL GROUP BY column_id),
 row_base AS(SELECT a.*,coalesce(n.connection_count,0) connection_count,coalesce(n.counterpart_count,0) counterpart_count FROM (` + rowSQL + `) a LEFT JOIN row_counts n USING(id)),
 column_base AS(SELECT a.*,coalesce(n.connection_count,0) connection_count,coalesce(n.counterpart_count,0) counterpart_count FROM (` + colSQL + `) a LEFT JOIN column_counts n USING(id)),
 row_axis AS MATERIALIZED(SELECT *,` + key + ` sort_key FROM row_base),column_axis AS MATERIALIZED(SELECT *,` + key + ` sort_key FROM column_base),
 rp AS MATERIALIZED(SELECT * FROM row_axis WHERE (sort_key,id)>($12 COLLATE "C",$6::uuid) ORDER BY sort_key,id LIMIT $7),
 cp AS MATERIALIZED(SELECT * FROM column_axis WHERE (sort_key,id)>($13 COLLATE "C",$8::uuid) ORDER BY sort_key,id LIMIT $9),
 rw AS(SELECT * FROM rp ORDER BY sort_key,id LIMIT $10),cw AS(SELECT * FROM cp ORDER BY sort_key,id LIMIT $11),
 shown AS MATERIALIZED(SELECT * FROM matrix_members WHERE row_id IN(SELECT id FROM rw) AND column_id IN(SELECT id FROM cw)),
 cells AS(SELECT row_id,column_id,` + cellParts + `,count(*)::integer n,count(DISTINCT cable_id)::integer cable_count,` + rate + ` line_rate,` + planeLabels + ` dependency_planes FROM shown GROUP BY row_id,column_id` + cellGroups + `),
 integrity_counts AS (SELECT count(*) total,count(*) FILTER (WHERE integrity='incomplete') incomplete FROM ` + source + `)
 SELECT total,incomplete,(SELECT count(DISTINCT connection_id) FROM matrix_members WHERE row_id IS NOT NULL AND column_id IS NOT NULL),
 (SELECT count(DISTINCT connection_id) FROM shown),(SELECT count(*) FROM row_axis),(SELECT count(*) FROM column_axis),
 coalesce((SELECT jsonb_agg(` + axisBody + ` ORDER BY sort_key,id) FROM rp axis_item),'[]'),coalesce((SELECT jsonb_agg(` + axisBody + ` ORDER BY sort_key,id) FROM cp axis_item),'[]'),
 coalesce((SELECT jsonb_agg(jsonb_build_object('row_id',row_id,'column_id',column_id,'row_label',(SELECT label FROM rw WHERE id=row_id),'column_label',(SELECT label FROM cw WHERE id=column_id),'media_type',media,'technology',technology,'network_scope',network_scope,'fact_state',$3,'connection_count',n,'complete_count',n,'line_rate_bps',line_rate,'dependency_planes',dependency_planes,'cable_count',cable_count,'member_query_ref','') ORDER BY row_id,column_id,media,technology,network_scope) FROM cells),'[]'),
 ` + planeBody + `,` + railsBody + ` FROM integrity_counts`
	var total, incomplete, included, visible, rt, ct int
	var rr, cr, raw, planeRaw, railRaw []byte
	if e = s.readTopologyProjection(r.Context(), sql, args, &total, &incomplete, &included, &visible, &rt, &ct, &rr, &cr, &raw, &planeRaw, &railRaw); e != nil {
		return e
	}

	rows, cols := api.TopologyAxisWindow{Items: []api.TopologyAxisItem{}, Total: rt}, api.TopologyAxisWindow{Items: []api.TopologyAxisItem{}, Total: ct}
	cells := []api.TopologyMatrixCell{}
	for _, v := range []struct {
		raw []byte
		out any
	}{{rr, &rows.Items}, {cr, &cols.Items}, {raw, &cells}} {
		if e = json.Unmarshal(v.raw, v.out); e != nil {
			return e
		}
	}
	if len(rows.Items) > rl {
		rows.HasMore = true
		rows.Items = rows.Items[:rl]
		rows.NextCursor = nextCatalogCursor(rb, *rows.Items[len(rows.Items)-1].SortKey, rows.Items[len(rows.Items)-1].Id)
	}
	if len(cols.Items) > cl {
		cols.HasMore = true
		cols.Items = cols.Items[:cl]
		cols.NextCursor = nextCatalogCursor(cb, *cols.Items[len(cols.Items)-1].SortKey, cols.Items[len(cols.Items)-1].Id)
	}
	binding := topologyMemberBinding(r, t)
	for i := range cells {
		v := &cells[i]
		ref := topologyMemberRef{Binding: binding, Axes: axes, Row: v.RowId.String(), Column: v.ColumnId.String(), Media: v.MediaType}
		if !matrixEngineering {
			ref.Network = "unclassified"
		}
		if v.NetworkScope != nil {
			ref.Network = *v.NetworkScope
		}
		if v.Technology != nil {
			ref.Technology = *v.Technology
		}
		v.MemberQueryRef = topologyEncodeMember(ref)
	}
	complete := true
	more := rows.HasMore || cols.HasMore
	excludedRef := topologyEncodeMember(topologyMemberRef{Binding: binding, Axes: axes, Excluded: true})
	out := api.TopologyMatrix{IncompleteCount: &incomplete, ExcludedMemberQueryRef: &excludedRef, Context: t.Context, Rows: &rows, Columns: &cols, Cells: cells, WindowComplete: &complete, Coverage: topologyCoverage(total, included, visible, "connection", more), HasMore: more}
	if dimensions {
		var planes []api.TopologyMatrixPlaneStats
		var rails []string
		if e = json.Unmarshal(planeRaw, &planes); e != nil {
			return e
		}
		if e = json.Unmarshal(railRaw, &rails); e != nil {
			return e
		}
		ref := topologyEncodeMember(topologyMemberRef{Binding: binding, Scope: true, Axes: axes})
		out.ScopeMemberQueryRef, out.PlaneStats, out.Rails = &ref, &planes, &rails
		for i := range planes {
			p := &planes[i]
			r := topologyMemberRef{Binding: binding, Scope: true, Axes: axes, PlaneGroup: p.NetworkGroup, Plane: p.Plane}
			all := topologyEncodeMember(r)
			p.MemberQueryRef = &all
			if p.CrossUnitAccess > 0 {
				r.CrossUnit = true
				cross := topologyEncodeMember(r)
				p.CrossUnitMemberQueryRef = &cross
			}
		}
	}
	iam.JSON(w, 200, out)
	return nil
}

func topologyBundleSelection(r *http.Request, t topologyRead, ref topologyMemberRef, port, asset, candidate uuid.UUID) (string, []any, error) {
	if ref.View != "hierarchy" && ref.View != "fabric" {
		return "", nil, iam.Invalid
	}
	groupBy, relationship, e := topologyFabricOptions(ref.View, ref.GroupBy, ref.Relationship)
	if e != nil {
		return "", nil, e
	}
	for key, value := range map[string]string{"group_by": groupBy, "relationship": relationship, "group_id": ref.Group} {
		if requested := r.URL.Query().Get(key); requested != "" && requested != value {
			return "", nil, failure(409, "MEMBER_SCOPE_MISMATCH", "Member selector conflicts with requested graph filters")
		}
	}
	args := append([]any{}, t.Args...)
	args = append(args, t.Cursor.ID, t.Limit+1, port, asset, candidate, ref.Row, ref.Column, ref.Media, ref.Network, ref.Technology)
	filter := ""
	if cable, err := queryUUID(r, "cable_id"); err != nil {
		return "", nil, err
	} else if cable != uuid.Nil {
		filter += " AND cable_id=" + topologyLiteral(cable.String()) + "::uuid"
	}
	integrity, err := topologyIntegrityFilter(r.URL.Query().Get("status"))
	if err != nil {
		return "", nil, err
	}
	filter += integrity
	return topologyQueryCTE(t) + topologyGrouping(ref.View, ref.Group, groupBy, relationship, t.NetworkScope) + `, eligible AS MATERIALIZED(SELECT * FROM grouped_links WHERE source_group_id=$11 AND target_group_id=$12 AND media=$13 AND coalesce(network_scope,'unclassified')=$14 AND technology=$15
 AND ($8='00000000-0000-0000-0000-000000000000'::uuid OR $8 IN(physical_port_a_id,physical_port_b_id,endpoint_a_id,endpoint_b_id))
 AND ($9='00000000-0000-0000-0000-000000000000'::uuid OR $9 IN(owner_asset_a_id,owner_asset_b_id))
 AND ($10='00000000-0000-0000-0000-000000000000'::uuid OR connection_id=$10)` + filter + ` )`, args, nil
}

func (s *Service) topologyRackSummaries(r *http.Request, t topologyRead, ids []uuid.UUID) ([]api.TopologyRackSummary, error) {
	args := append([]any{}, t.Args...)
	args = append(args, ids)
	query := topologyQueryCTE(t) + `, rack_placements AS (
 SELECT p.*,coalesce(p.rack_height_u,h.rack_height_u) source_height
 FROM placements p LEFT JOIN cmdb.infrastructure_profile h ON h.model_revision_id=p.rack_model_revision_id AND h.category='rack'
 ), rack_inventory AS MATERIALIZED (
 SELECT p.rack_id,p.asset_id,a.asset_type,a.model_revision_id,a.source_role
 FROM asset_locations p JOIN assets a ON a.ci_id=p.asset_id WHERE a.asset_type<>'rack' AND p.rack_id=ANY($6::uuid[])
 ), rack_ports AS (
 SELECT ri.rack_id,count(*) n FROM ports p JOIN rack_inventory ri ON ri.asset_id=p.owner_asset_id GROUP BY ri.rack_id
 ), rack_gpus AS (
 SELECT ri.rack_id,count(DISTINCT c.ci_id) n
 FROM members rm JOIN cmdb.hardware_component_period c ON c.tenant_id=rm.tenant_id AND c.period_id=rm.components_ref
 JOIN cmdb.hardware_component h ON h.tenant_id=c.tenant_id AND h.ci_id=c.ci_id
 JOIN rack_inventory ri ON ri.asset_id=c.root_asset_id
 WHERE rm.section='components' AND h.component_type='gpu' GROUP BY ri.rack_id
 ), nvl72_planning_scale AS (
 SELECT ri.rack_id, CASE WHEN count(DISTINCT v.height_u)=1 THEN min(v.height_u) END height_u,
 CASE WHEN $3='planned' AND count(*)=1 THEN jsonb_agg(jsonb_build_object(
  'engineering',jsonb_build_object(
   'location.grid_row',av.attributes#>>'{reviewed_import,engineering,location.grid_row}',
   'location.grid_column',av.attributes#>>'{reviewed_import,engineering,location.grid_column}',
   'location.grid_metres_per_cell',av.attributes#>>'{reviewed_import,engineering,location.grid_metres_per_cell}'
  ),
  'source_revision',(
   SELECT min(p->>'source_revision_id') FROM jsonb_array_elements(av.provenance) p
   WHERE p->>'source_system'='kickoff'
   HAVING count(DISTINCT p->>'source_revision_id')=1
  )
 ))->0 END nvl72_grid
 FROM rack_inventory ri JOIN assets a ON a.ci_id=ri.asset_id
 JOIN cmdb.infrastructure_profile ip ON ip.model_revision_id=a.model_revision_id AND ip.compute_platform IN ('gb200','gb300')
 JOIN cmdb.asset_version av ON av.tenant_id=$1 AND av.ci_id=a.ci_id AND av.revision=a.asset_revision
 CROSS JOIN LATERAL (
  SELECT coalesce(ip.rack_height_u,CASE WHEN av.attributes#>>'{reviewed_import,units,location.planned_rack_height_u}'='U'
               AND av.attributes#>>'{reviewed_import,engineering,location.planned_rack_height_u}' ~ '^[1-9][0-9]{0,2}$'
    THEN (av.attributes#>>'{reviewed_import,engineering,location.planned_rack_height_u}')::integer END) height_u
 ) v
 WHERE a.fact_state='planned' AND a.asset_type='rack_scale_system'
 GROUP BY ri.rack_id
 ), nvl72_planning_positions AS (
 SELECT DISTINCT ri.rack_id
 FROM nvl72_planning_scale scale JOIN rack_inventory ri USING(rack_id)
 JOIN assets a ON a.ci_id=ri.asset_id
 JOIN cmdb.asset_version av ON av.tenant_id=a.tenant_id AND av.ci_id=a.ci_id AND av.revision=a.asset_revision
 WHERE a.fact_state='planned' AND a.asset_type<>'rack_scale_system'
 AND (a.reviewed_rack_ref=ri.rack_id::text OR (a.reviewed_rack_ref IS NULL AND a.parent_asset_id IS NOT NULL))
 AND av.attributes#>>'{reviewed_import,u_start}' ~ '^[1-9][0-9]{0,2}(\.[0-9]+)?$'
 ), rack_stats AS(
 SELECT a.ci_id,a.display_name,a.model_revision_id,
 count(p.placement_id)::integer placement_count,
 CASE WHEN count(p.placement_id)=0 OR (count(p.source_height)=0 AND count(p.rack_model_revision_id)=0) THEN ip.rack_height_u WHEN count(DISTINCT p.source_height)=1 THEN min(p.source_height) END height,
 CASE WHEN count(p.rack_model_revision_id)=0 THEN a.model_revision_id WHEN count(DISTINCT p.rack_model_revision_id)=1 THEN (array_agg(p.rack_model_revision_id) FILTER(WHERE p.rack_model_revision_id IS NOT NULL))[1] END geometry_model,
 range_agg(numrange(p.u_start,p.u_start+p.u_height,'[)')) FILTER(WHERE p.placement_id IS NOT NULL) occupied,
 count(p.asset_id)::integer device_count,count(p.asset_id) FILTER(WHERE d.asset_type='server')::integer server_count,count(p.asset_id) FILTER(WHERE d.asset_type='switch')::integer switch_count,
 CASE WHEN count(p.asset_id) FILTER(WHERE d.asset_type='server' AND lower(d.source_role) NOT IN ('cpu_compute','cpu_server','management_server','storage_server') AND NOT EXISTS(SELECT 1 FROM cmdb.component_template ct WHERE ct.model_revision_id=d.model_revision_id AND ct.component_type='gpu'))>0 THEN NULL ELSE coalesce(sum((SELECT sum(quantity) FROM cmdb.component_template ct WHERE ct.model_revision_id=d.model_revision_id AND ct.component_type='gpu')),0)::integer END expected_gpu_count
 FROM assets a LEFT JOIN cmdb.infrastructure_profile ip ON ip.model_revision_id=a.model_revision_id AND ip.category='rack'
 LEFT JOIN rack_placements p ON p.rack_id=a.ci_id LEFT JOIN assets d ON d.ci_id=p.asset_id WHERE a.ci_id=ANY($6::uuid[]) AND a.asset_type='rack'
 GROUP BY a.ci_id,a.display_name,a.model_revision_id,ip.rack_height_u
 ) SELECT coalesce(jsonb_agg(jsonb_build_object('spatial_input',jsonb_build_object('nvl72_grid',scale.nvl72_grid,'engineering',av.attributes#>'{reviewed_import,engineering}','fact_state',av.fact_state,'width_mm',gm.width_mm,'depth_mm',gm.depth_mm,'height_mm',gm.height_mm),'rack_id',s.ci_id,'name',s.display_name,'model_revision_id',geometry_model,'rack_height_u',height,'planned_rack_height_u',scale.height_u,'has_recorded_planned_u_positions',CASE WHEN scale.rack_id IS NOT NULL THEN pos.rack_id IS NOT NULL END,'occupied_u',coalesce((SELECT sum(upper(x)-lower(x)) FROM unnest(s.occupied) x),0),'device_count',(SELECT count(*) FROM rack_inventory WHERE rack_id=s.ci_id),'server_count',(SELECT count(*) FROM rack_inventory WHERE rack_id=s.ci_id AND asset_type='server'),'switch_count',(SELECT count(*) FROM rack_inventory WHERE rack_id=s.ci_id AND asset_type='switch'),'expected_gpu_count',CASE WHEN EXISTS(SELECT 1 FROM rack_inventory ri WHERE ri.rack_id=s.ci_id AND ri.asset_type IN('server','rack_scale_system') AND lower(ri.source_role) NOT IN ('cpu_compute','cpu_server','management_server','storage_server') AND NOT EXISTS(SELECT 1 FROM cmdb.component_template ct WHERE ct.model_revision_id=ri.model_revision_id AND ct.component_type='gpu')) THEN NULL ELSE (SELECT coalesce(sum(ct.quantity),0) FROM rack_inventory ri JOIN cmdb.component_template ct ON ct.model_revision_id=ri.model_revision_id AND ct.component_type='gpu' WHERE ri.rack_id=s.ci_id AND ri.asset_type IN('server','rack_scale_system')) END,
 'port_count',coalesce(rp.n,0),'registered_gpu_count',coalesce(rg.n,0),'placement_count',placement_count,'preview_partial',placement_count>64,'placement_preview',coalesce((SELECT jsonb_agg(to_jsonb(v) ORDER BY u_start,asset_id) FROM(SELECT p.asset_id,a.display_name,a.asset_type,p.u_start,p.u_height,p.mounting_face,a.source_role device_role,(SELECT sum(quantity) FROM cmdb.component_template WHERE model_revision_id=a.model_revision_id AND component_type='gpu')::integer expected_gpu_count FROM placements p JOIN assets a ON a.ci_id=p.asset_id WHERE p.rack_id=s.ci_id ORDER BY p.u_start,p.asset_id LIMIT 64)v),'[]')) ORDER BY s.ci_id),'[]') FROM rack_stats s JOIN assets captured ON captured.ci_id=s.ci_id JOIN cmdb.asset_version av ON av.tenant_id=$1 AND av.ci_id=s.ci_id AND av.revision=captured.asset_revision LEFT JOIN cmdb.model_revision gm ON gm.model_revision_id=s.geometry_model
 LEFT JOIN rack_ports rp ON rp.rack_id=s.ci_id LEFT JOIN rack_gpus rg ON rg.rack_id=s.ci_id
 LEFT JOIN nvl72_planning_scale scale ON scale.rack_id=s.ci_id LEFT JOIN nvl72_planning_positions pos ON pos.rack_id=s.ci_id`
	var raw []byte
	if e := s.readTopologyProjection(r.Context(), query, args, &raw); e != nil {
		return nil, e
	}
	rows := []struct {
		api.TopologyRackSummary
		SpatialInput rackSpatialInput `json:"spatial_input"`
	}{}
	if e := json.Unmarshal(raw, &rows); e != nil {
		return nil, e
	}
	out := make([]api.TopologyRackSummary, 0, len(rows))
	for _, row := range rows {
		row.TopologyRackSummary.Spatial = rackSpatial(row.SpatialInput)
		out = append(out, row.TopologyRackSummary)
	}
	return out, nil
}
func (s *Service) topologyRackGallery(w http.ResponseWriter, r *http.Request, t topologyRead) error {
	t.RackInventory = true
	nodes, total, more, next, e := s.topologyNodes(r, t, t.Args[3].(uuid.UUID), "rack")
	if e != nil {
		return e
	}
	ids := []uuid.UUID{}
	for _, n := range nodes {
		ids = append(ids, n.Asset.AssetId)
	}
	summaries, e := s.topologyRackSummaries(r, t, ids)
	if e != nil {
		return e
	}
	v := api.TopologySubgraphView("racks")
	iam.JSON(w, 200, api.TopologySubgraph{Context: t.Context, View: &v, Nodes: []api.TopologyNode{}, RackSummaries: &summaries, Coverage: topologyCoverage(total, total, len(summaries), "rack", more), HasMore: more, NextCursor: next})
	return nil
}
func (s *Service) topologyRackFree(r *http.Request, t topologyRead, id uuid.UUID, height *float32) ([]api.TopologyUInterval, error) {
	out := []api.TopologyUInterval{}
	if height == nil {
		return out, nil
	}
	args := append([]any{}, t.Args...)
	args[3] = id
	args = append(args, *height)
	query := topologyQueryCTE(t) + ` SELECT coalesce(jsonb_agg(jsonb_build_object('start_u',lower(x),'end_u',upper(x)) ORDER BY lower(x)),'[]'),
	 coalesce((SELECT av.attributes#>'{reviewed_import,engineering}' FROM assets a JOIN cmdb.asset_version av ON av.tenant_id=a.tenant_id AND av.ci_id=a.ci_id AND av.revision=a.asset_revision WHERE a.ci_id=$4 AND $3='planned'),'{}'::jsonb)
 FROM unnest(nummultirange(numrange(1,1+$6::numeric,'[)'))-coalesce((SELECT range_agg(numrange(u_start,u_start+u_height,'[)')) FROM placements WHERE rack_id=$4),'{}'::nummultirange)) x`
	var raw, reviewed []byte
	if e := s.IAM.Pool.QueryRow(r.Context(), query, args...).Scan(&raw, &reviewed); e != nil {
		return nil, e
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return plannedRackFree(out, reviewed)
}

// The public interval is free on the whole cabinet. Face-specific reserved
// space therefore cannot be shown as an unrestricted free interval.
func plannedRackFree(free []api.TopologyUInterval, raw []byte) ([]api.TopologyUInterval, error) {
	var fields map[string]string
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	intervals := func(key string) ([]api.TopologyUInterval, bool) {
		var spans []struct{ Start, Height float32 }
		if fields[key] == "" || json.Unmarshal([]byte(fields[key]), &spans) != nil || spans == nil {
			return nil, false
		}
		out := make([]api.TopologyUInterval, 0, len(spans))
		for _, span := range spans {
			if span.Start >= 1 && span.Height > 0 {
				out = append(out, api.TopologyUInterval{StartU: span.Start, EndU: span.Start + span.Height})
			}
		}
		return out, true
	}
	if allowed, ok := intervals("facility.available_u"); ok {
		selected := []api.TopologyUInterval{}
		for _, source := range free {
			for _, limit := range allowed {
				lo, hi := max(source.StartU, limit.StartU), min(source.EndU, limit.EndU)
				if lo < hi {
					selected = append(selected, api.TopologyUInterval{StartU: lo, EndU: hi})
				}
			}
		}
		slices.SortFunc(selected, func(a, b api.TopologyUInterval) int {
			if a.StartU < b.StartU {
				return -1
			}
			if a.StartU > b.StartU {
				return 1
			}
			return 0
		})
		free = []api.TopologyUInterval{}
		for _, span := range selected {
			if n := len(free); n > 0 && span.StartU <= free[n-1].EndU {
				free[n-1].EndU = max(free[n-1].EndU, span.EndU)
			} else {
				free = append(free, span)
			}
		}
	}
	for _, key := range []string{"facility.occupied_u", "facility.reserved_u"} {
		blocked, _ := intervals(key)
		for _, used := range blocked {
			next := []api.TopologyUInterval{}
			for _, span := range free {
				if used.EndU <= span.StartU || used.StartU >= span.EndU {
					next = append(next, span)
					continue
				}
				if used.StartU > span.StartU {
					next = append(next, api.TopologyUInterval{StartU: span.StartU, EndU: used.StartU})
				}
				if used.EndU < span.EndU {
					next = append(next, api.TopologyUInterval{StartU: used.EndU, EndU: span.EndU})
				}
			}
			free = next
		}
	}
	return free, nil
}
func (s *Service) topologyPorts(w http.ResponseWriter, r *http.Request, t topologyRead, asset uuid.UUID) error {
	if asset == uuid.Nil {
		return iam.Invalid
	}
	args := append([]any{}, t.Args...)
	port, e := queryUUID(r, "port_id")
	if e != nil {
		return e
	}
	args = append(args, asset, t.Cursor.ID, t.Limit+1, port)
	portBody := "to_jsonb(p)"
	if t.Summary {
		portBody += "||jsonb_build_object('provenance'," + topologyFirstEvidence("p.provenance") + ")"
	}
	t.Args = append([]any{}, t.Args...)
	t.Args[3] = asset
	args[3] = asset
	query := topologyQueryCTE(t) + `, eligible AS MATERIALIZED(SELECT * FROM ports WHERE owner_asset_id=$6 AND ($9='00000000-0000-0000-0000-000000000000'::uuid OR ci_id=$9)),page AS(SELECT * FROM eligible WHERE ci_id>$7 ORDER BY ci_id LIMIT $8),
 counts AS(SELECT port_id,count(DISTINCT connection_id)::integer n FROM(SELECT connection_id,physical_port_a_id port_id FROM links UNION ALL SELECT connection_id,physical_port_b_id FROM links) endpoints WHERE port_id IN(SELECT ci_id FROM page) GROUP BY port_id)
 SELECT EXISTS(SELECT 1 FROM assets WHERE ci_id=$6),(SELECT count(*) FROM eligible),coalesce((SELECT jsonb_agg(` + portBody + `||jsonb_build_object('port_id',p.ci_id,'recorded_to',NULL,'component_display_name',(SELECT display_name FROM members rm WHERE rm.section='components' AND rm.object_id=p.component_id)) ORDER BY p.ci_id) FROM page v JOIN cmdb.network_port_period p ON p.period_id=v.period_id),'[]'),
 coalesce((SELECT jsonb_agg(jsonb_build_object('port_id',v.ci_id,'connection_count',coalesce((SELECT n FROM counts WHERE port_id=v.ci_id),0),'interface_ids',coalesce((SELECT jsonb_agg(i.ci_id ORDER BY i.ci_id) FROM interfaces i WHERE i.port_id=v.ci_id),'[]')) ORDER BY v.ci_id) FROM page v),'[]'),
 coalesce((SELECT jsonb_agg(to_jsonb(ip)||jsonb_build_object('interface_id',ip.ci_id,'recorded_to',NULL) ORDER BY ip.ci_id) FROM interfaces i JOIN cmdb.network_interface_period ip ON ip.period_id=i.period_id WHERE i.port_id IN(SELECT ci_id FROM page)),'[]')`
	var found bool
	var total int
	var raw, summaryRaw, interfaceRaw []byte
	if e := s.IAM.Pool.QueryRow(r.Context(), query, args...).Scan(&found, &total, &raw, &summaryRaw, &interfaceRaw); e != nil {
		return e
	}
	if !found {
		return iam.Missing
	}
	ports := []api.CmdbPort{}
	summaries := []api.TopologyPortSummary{}
	interfaces := []api.CmdbInterface{}
	if e := json.Unmarshal(summaryRaw, &summaries); e != nil {
		return e
	}
	if e := json.Unmarshal(interfaceRaw, &interfaces); e != nil {
		return e
	}
	if e := json.Unmarshal(raw, &ports); e != nil {
		return e
	}
	more := len(ports) > t.Limit
	if more {
		ports = ports[:t.Limit]
		summaries = summaries[:t.Limit]
	}
	// The look-ahead port is pagination metadata, not part of the returned interface window.
	visiblePorts := map[uuid.UUID]bool{}
	for _, p := range ports {
		visiblePorts[p.CiId] = true
	}
	visibleInterfaces := interfaces[:0]
	for _, i := range interfaces {
		if i.PortId != nil && visiblePorts[*i.PortId] {
			visibleInterfaces = append(visibleInterfaces, i)
		}
	}
	interfaces = visibleInterfaces
	var next *string
	if more {
		next = nextCatalogCursor(t.Binding, "", ports[len(ports)-1].CiId)
	}
	iam.JSON(w, 200, api.TopologyConnections{Context: t.Context, Items: []api.TopologyConnectionMember{}, Ports: &ports, PortSummaries: &summaries, Interfaces: &interfaces, Coverage: topologyCoverage(total, total, len(ports), "port", more), HasMore: more, NextCursor: next})
	return nil
}
