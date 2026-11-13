package cmdb

import (
	"encoding/json"
	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	api "keel/services/api/internal/platform/httpapi"
	"net/http"
)

// BioFabric按唯一Cable分页，不按Connection切页；异常多成员只预览，精确成员仍走同一Q3筛选。
func (s *Service) topologyCableWindow(w http.ResponseWriter, r *http.Request, t topologyRead, port, asset, connection uuid.UUID) error {
	t.Limit = min(t.Limit, 24)
	selection, args, err := topologyMemberSelection(r, t, port, asset, connection)
	if err != nil {
		return err
	}
	query := selection + `, cable_groups AS MATERIALIZED(
 SELECT coalesce(cable_id,connection_id) column_id,cable_id,CASE WHEN cable_id IS NULL THEN connection_id END connection_id,count(*)::integer connection_count FROM eligible GROUP BY 1,2,3
 ), gp AS MATERIALIZED(SELECT * FROM cable_groups WHERE column_id>$6 ORDER BY column_id LIMIT $7),
 visible_groups AS(SELECT * FROM gp ORDER BY column_id LIMIT ($7::integer-1)),
 ranked AS(SELECT e.*,row_number() OVER(PARTITION BY coalesce(e.cable_id,e.connection_id) ORDER BY e.connection_id) member_rank FROM eligible e JOIN visible_groups g ON g.column_id=coalesce(e.cable_id,e.connection_id)),
 page AS MATERIALIZED(SELECT * FROM ranked WHERE member_rank<=4)
 SELECT (SELECT count(*) FROM eligible),(SELECT count(*) FROM cable_groups),
 coalesce((SELECT jsonb_agg(jsonb_build_object('column_id',column_id,'cable_id',cable_id,'connection_id',connection_id,'connection_count',connection_count,'member_count',least(connection_count,4),'members_partial',connection_count>4) ORDER BY column_id) FROM gp),'[]'),
 coalesce((SELECT jsonb_agg(` + topologyMemberBody(t.Summary) + ` ORDER BY coalesce(page.cable_id,page.connection_id),page.connection_id)` + topologyMemberJoins + `),'[]')`
	var total, columnsTotal int
	var columnsRaw, itemsRaw []byte
	if err = s.IAM.Pool.QueryRow(r.Context(), query, args...).Scan(&total, &columnsTotal, &columnsRaw, &itemsRaw); err != nil {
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
		next = nextCatalogCursor(t.Binding, "", columns[len(columns)-1].ColumnId)
	}
	iam.JSON(w, 200, api.TopologyConnections{Context: t.Context, Items: items, CableColumns: &columns, ColumnTotal: &columnsTotal, Coverage: topologyCoverage(total, total, len(items), "connection", partial), HasMore: more, NextCursor: next})
	return nil
}
