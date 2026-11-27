package cmdb

import (
	"encoding/json"
	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	api "keel/services/api/internal/platform/httpapi"
	"net/http"
	"strconv"
)

// BioFabric按唯一Cable分页，不按Connection切页；异常多成员只预览，精确成员仍走同一Q3筛选。
func (s *Service) topologyCableWindow(w http.ResponseWriter, r *http.Request, t topologyRead, port, asset, connection uuid.UUID) error {
	t.Limit = min(t.Limit, 24)
	selection, args, err := topologyMemberSelection(r, t, port, asset, connection)
	if err != nil {
		return err
	}
	sortKey := "''::text"
	switch r.URL.Query().Get("cable_order") {
	case "", "id":
	case "endpoint":
		// Keep real parallel terminations together before choosing the page.
		sortKey = `min(concat_ws(chr(1),coalesce(planning_plane,''),coalesce(planned_plane_scope,network_scope,''),
		  least(lower(a_name),lower(b_name)),greatest(lower(a_name),lower(b_name)),
		  least(owner_asset_a_id,owner_asset_b_id)::text,greatest(owner_asset_a_id,owner_asset_b_id)::text,coalesce(network_scope,''),
		  least(lower(coalesce(a_port_name,'')),lower(coalesce(b_port_name,'')))
		))`
	default:
		return iam.Invalid
	}
	after := "$" + strconv.Itoa(len(args)+1)
	args = append(args, t.Cursor.Key)
	query := selection + `, cable_groups AS MATERIALIZED(
 SELECT coalesce(cable_id,connection_id) column_id,cable_id,CASE WHEN cable_id IS NULL THEN connection_id END connection_id,count(*)::integer connection_count,` + sortKey + ` sort_key FROM eligible GROUP BY 1,2,3
 ), gp AS MATERIALIZED(SELECT * FROM cable_groups WHERE (sort_key COLLATE "C",column_id)>(` + after + `::text COLLATE "C",$6) ORDER BY sort_key COLLATE "C",column_id LIMIT $7),
 visible_groups AS(SELECT * FROM gp ORDER BY sort_key COLLATE "C",column_id LIMIT ($7::integer-1)),
 ranked AS(SELECT e.*,row_number() OVER(PARTITION BY coalesce(e.cable_id,e.connection_id) ORDER BY e.connection_id) member_rank FROM eligible e JOIN visible_groups g ON g.column_id=coalesce(e.cable_id,e.connection_id)),
 page AS MATERIALIZED(SELECT * FROM ranked WHERE member_rank<=4)
 SELECT (SELECT count(*) FROM eligible),(SELECT count(*) FROM cable_groups),
 coalesce((SELECT sort_key FROM visible_groups ORDER BY sort_key COLLATE "C" DESC,column_id DESC LIMIT 1),''),
 coalesce((SELECT jsonb_agg(jsonb_build_object('column_id',column_id,'cable_id',cable_id,'connection_id',connection_id,'connection_count',connection_count,'member_count',least(connection_count,4),'members_partial',connection_count>4) ORDER BY sort_key COLLATE "C",column_id) FROM gp),'[]'),
 coalesce((SELECT jsonb_agg(` + topologyMemberBody(t.Summary) + ` ORDER BY coalesce(page.cable_id,page.connection_id),page.connection_id)` + topologyMemberJoins + `),'[]')`
	var total, columnsTotal int
	var lastKey string
	var columnsRaw, itemsRaw []byte
	if err = s.readTopologyProjection(r.Context(), query, args, &total, &columnsTotal, &lastKey, &columnsRaw, &itemsRaw); err != nil {
		return err
	}
	columns := []api.TopologyCableColumn{}
	items := []api.TopologyConnectionMember{}
	if err = json.Unmarshal(columnsRaw, &columns); err != nil {
		return err
	}
	if err = json.Unmarshal(itemsRaw, &items); err != nil {
		return err
	}
	more := len(columns) > t.Limit
	if more {
		columns = columns[:t.Limit]
	}
	partial := more
	for _, column := range columns {
		partial = partial || column.MembersPartial
	}
	var next *string
	if more {
		next = nextCatalogCursor(t.Binding, lastKey, columns[len(columns)-1].ColumnId)
	}
	iam.JSON(w, 200, api.TopologyConnections{Context: t.Context, Items: items, CableColumns: &columns, ColumnTotal: &columnsTotal, Coverage: topologyCoverage(total, total, len(items), "connection", partial), HasMore: more, NextCursor: next})
	return nil
}
