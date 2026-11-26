package cmdb

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"keel/services/api/internal/iam"
	api "keel/services/api/internal/platform/httpapi"
)

// All labels are read from the captured cable, explicitly declared roles, or
// canonical interface purpose. A rack number in a sheet grouping is not a plane.
const nvl72ScopeCTE = `nvl_root AS (
 SELECT a.ci_id FROM assets a JOIN asset_locations loc ON loc.asset_id=a.ci_id
 JOIN cmdb.infrastructure_profile ip ON ip.model_revision_id=a.model_revision_id
 WHERE a.ci_id=$8 AND a.asset_type='rack_scale_system' AND loc.rack_id=$4
   AND ip.compute_platform IN ('gb200','gb300')
), nvl_assembly(id) AS (
 SELECT ci_id FROM nvl_root
 UNION
 SELECT a.ci_id FROM assets a JOIN nvl_assembly parent ON parent.id=a.parent_asset_id
), nvl_link_periods AS MATERIALIZED (
 SELECT p.period_id FROM nvl_assembly a
 JOIN cmdb.connection_period p ON p.tenant_id=$1 AND p.owner_asset_a_id=a.id AND p.fact_state=$3
 WHERE ($9='00000000-0000-0000-0000-000000000000'::uuid OR a.id=$9)
 UNION
 SELECT p.period_id FROM nvl_assembly a
 JOIN cmdb.connection_period p ON p.tenant_id=$1 AND p.owner_asset_b_id=a.id AND p.fact_state=$3
 WHERE ($9='00000000-0000-0000-0000-000000000000'::uuid OR a.id=$9)
), `

const nvl72MemberCTE = `, nvl_local AS MATERIALIZED (
 SELECT l.*, la.id IS NOT NULL AS a_local, lb.id IS NOT NULL AS b_local
 FROM links l LEFT JOIN nvl_assembly la ON la.id=l.owner_asset_a_id
 LEFT JOIN nvl_assembly lb ON lb.id=l.owner_asset_b_id
), nvl_labels AS (
 SELECT l.*, lower(coalesce(cv.attributes#>>'{reviewed_import,engineering,source.group}','')) source_group,
 lower(concat_ws(' ',av.attributes#>>'{reviewed_import,engineering,device.role}',bv.attributes#>>'{reviewed_import,engineering,device.role}')) declared_roles,
 CASE WHEN a_local THEN a_type ELSE b_type END local_type,
 coalesce(a_rack, ar.ci_id) a_context_rack, coalesce(b_rack, br.ci_id) b_context_rack
 FROM nvl_local l
 LEFT JOIN members ca ON ca.section='assets' AND ca.object_id=l.cable_id AND $3='planned'
 LEFT JOIN cmdb.asset_version cv ON cv.tenant_id=$1 AND cv.ci_id=ca.assets_ref AND cv.revision=ca.version_number
 LEFT JOIN cmdb.asset_version av ON $3='planned' AND av.tenant_id=$1 AND av.ci_id=l.owner_asset_a_id AND av.revision=l.a_revision
 LEFT JOIN cmdb.asset_version bv ON $3='planned' AND bv.tenant_id=$1 AND bv.ci_id=l.owner_asset_b_id AND bv.revision=l.b_revision
 LEFT JOIN assets ar ON a_rack IS NULL AND ar.asset_type='rack' AND ar.ci_id=nullif(av.attributes#>>'{reviewed_import,rack_id}','')::uuid
 LEFT JOIN assets br ON b_rack IS NULL AND br.asset_type='rack' AND br.ci_id=nullif(bv.attributes#>>'{reviewed_import,rack_id}','')::uuid
), nvl_classified AS MATERIALIZED (
 SELECT l.*,
 CASE
  WHEN local_type='power_shelf' OR source_group ~ '(^|[^a-z])oob-power([^a-z]|$)' THEN 'power_management'
  WHEN network_scope IN ('reviewed:nvl72:compute_pa','reviewed:nvl72:compute_pb','reviewed:nvl72:north_south','reviewed:nvl72:oob','reviewed:nvl72:power_management') THEN split_part(network_scope,':',3)
  WHEN $3='planned' AND planning_plane='A' THEN 'compute_pa'
  WHEN $3='planned' AND planning_plane='B' THEN 'compute_pb'
  WHEN planning_plane='oob' OR source_group ~ '(^|[^a-z])oob([^a-z]|$)' OR network_scope IN ('purpose:oob','role:oob') OR
       (local_type IN ('switch','switch_tray') AND declared_roles ~ '\moob\M') THEN 'oob'
  WHEN declared_roles ~ '\mpa\M' AND declared_roles !~ '\mpb\M' AND (declared_roles ~ '\mew\M' OR source_group ~ '^pa-') THEN 'compute_pa'
  WHEN declared_roles ~ '\mpb\M' AND declared_roles !~ '\mpa\M' AND (declared_roles ~ '\mew\M' OR source_group ~ '^pb-') THEN 'compute_pb'
  WHEN planning_plane='compute' OR network_scope IN ('purpose:compute','purpose:roce','purpose:infiniband') THEN 'compute'
  WHEN source_group ~ '^(ns-|hdd|ssd|ctrl-cpu|cpu)' OR declared_roles ~ '\mns\M' OR
       planning_plane IN ('storage','storage_inband','inband','in_band','management') OR
       network_scope IN ('purpose:storage','purpose:storage_inband','purpose:inband','purpose:in_band','purpose:management') THEN 'north_south'
  ELSE 'unclassified' END AS nvl_group,
 CASE WHEN integrity<>'complete' THEN 'incomplete'
      WHEN remote.rack_id=$4 THEN 'internal'
      WHEN remote.rack_id IS NOT NULL THEN 'external' ELSE 'unknown' END AS nvl_boundary
 FROM nvl_labels l
 CROSS JOIN LATERAL (SELECT CASE WHEN a_local THEN b_context_rack ELSE a_context_rack END rack_id) remote
)`

func topologyNvl72SQL(t topologyRead, members bool) string {
	base := strings.Replace(topologyQueryCTE(t), ", base_links AS (", ", "+nvl72ScopeCTE+"base_links AS (", 1)
	base = strings.Replace(base, "FROM members r JOIN cmdb.connection_period p ON", "FROM nvl_link_periods scope JOIN members r ON r.connections_ref=scope.period_id JOIN cmdb.connection_period p ON", 1) + nvl72MemberCTE
	query := base + `, group_counts AS (
 SELECT nvl_group AS group, count(*) FILTER(WHERE nvl_boundary='internal') AS internal,
 count(*) FILTER(WHERE nvl_boundary='external') AS external, count(*) FILTER(WHERE nvl_boundary='unknown') AS unknown,
 count(*) FILTER(WHERE nvl_boundary='incomplete') AS incomplete FROM nvl_classified GROUP BY nvl_group
)
 SELECT EXISTS(SELECT 1 FROM nvl_root),count(*),
 coalesce((SELECT jsonb_agg(to_jsonb(g) ORDER BY g.group) FROM group_counts g),'[]'), '[]'::jsonb
 FROM nvl_classified WHERE ($10::text='' OR nvl_group=$10) AND $6::uuid IS NOT NULL AND $7::int>0`
	if members {
		body := strings.NewReplacer("page.a_rack", "page.a_context_rack", "page.b_rack", "page.b_context_rack").Replace(topologyMemberBody(t.Summary))
		query = base + `, eligible AS MATERIALIZED (SELECT * FROM nvl_classified WHERE nvl_group=$10),
 page AS MATERIALIZED(SELECT * FROM eligible WHERE connection_id>$6 ORDER BY connection_id LIMIT $7)
 SELECT EXISTS(SELECT 1 FROM nvl_root),(SELECT count(*) FROM eligible),'[]'::jsonb,
 coalesce((SELECT jsonb_agg(` + body + ` ORDER BY page.connection_id)` + topologyMemberJoins + `),'[]')`
	}
	return query
}

func (s *Service) topologyNvl72Connections(w http.ResponseWriter, r *http.Request, t topologyRead, asset uuid.UUID) error {
	system, err := queryUUID(r, "nvl72_system_id")
	if err != nil {
		return err
	}
	if system == uuid.Nil || t.Args[3] == uuid.Nil {
		return iam.Invalid
	}
	group := r.URL.Query().Get("nvl72_group")
	args := append(append([]any{}, t.Args...), t.Cursor.ID, t.Limit+1, system, asset, group)
	query := topologyNvl72SQL(t, group != "")
	var found bool
	var total int
	var countsRaw, rowsRaw []byte
	ctx := r.Context()
	tx, err := s.IAM.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// The bounded interactive query is cheaper than compiling its shared CTEs.
	// Scope the setting to this read so other workloads keep their defaults.
	if _, err = tx.Exec(ctx, "SET LOCAL jit = off"); err != nil {
		return err
	}
	if err = tx.QueryRow(ctx, query, args...).Scan(&found, &total, &countsRaw, &rowsRaw); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	if !found {
		return iam.Missing
	}
	var groups []api.TopologyNvl72GroupCount
	var items []api.TopologyConnectionMember
	if err = json.Unmarshal(countsRaw, &groups); err != nil {
		return err
	}
	if err = json.Unmarshal(rowsRaw, &items); err != nil {
		return err
	}
	more := len(items) > t.Limit
	var next *string
	if more {
		items = items[:t.Limit]
		next = nextCatalogCursor(t.Binding, "", items[len(items)-1].Connection.ConnectionId)
	}
	out := api.TopologyConnections{Context: t.Context, Items: items, Coverage: api.TopologyCoverage{Total: total, Included: total, Partial: more}, HasMore: more, NextCursor: next}
	if group == "" {
		out.Nvl72Groups = &groups
	}
	iam.JSON(w, http.StatusOK, out)
	return nil
}
