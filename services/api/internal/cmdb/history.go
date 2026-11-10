package cmdb

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
)

func (s *Service) ciHistory(w http.ResponseWriter, r *http.Request) error {
	out, e := s.historyPage(r, s.IAM.Pool)
	if e != nil {
		return e
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) historyPage(r *http.Request, db database.DBTX) (out contract.CmdbCIHistoryResponse, err error) {
	id, e := nonzeroID(r, "ciId")
	if e != nil {
		return out, e
	}
	if _, e = s.authorize(r, db, id, "cmdb.assets.read"); e != nil {
		return out, e
	}
	if r.URL.Query().Get("valid_at") != "" {
		return out, failure(422, "EVENT_VALID_TIME_UNKNOWN", "Change events without recorded engineering valid time cannot be filtered by valid_at; use domain history queries for facts")
	}
	cursor, binding, limit, e := catalogCursor(r, "history:"+id.String()+":"+r.URL.Query().Get("known_at"))
	if e != nil {
		return out, e
	}
	before, known, e := hardwareTimes(r, cursor.Key)
	if e != nil {
		return out, e
	}
	rows, e := db.Query(r.Context(), `SELECT jsonb_build_object('event_id',event_id,'ci_id',ci_id,'event_type',event_type,'aggregate_revision',aggregate_revision,'valid_from',(SELECT effective_at FROM cmdb.asset_retirement ar WHERE ar.tenant_id=ce.tenant_id AND ar.asset_id=ce.ci_id AND ar.aggregate_revision=ce.aggregate_revision),'reason',(SELECT reason FROM cmdb.asset_retirement ar WHERE ar.tenant_id=ce.tenant_id AND ar.asset_id=ce.ci_id AND ar.aggregate_revision=ce.aggregate_revision),'recorded_from',recorded_at,'provenance',NULL,'changed_fields',changed_fields) FROM cmdb.ci_change_event ce WHERE tenant_id=$1 AND ci_id=$2 AND recorded_at<=$3 AND ($4='00000000-0000-0000-0000-000000000000'::uuid OR (recorded_at,event_id)<($5,$4)) ORDER BY recorded_at DESC,event_id DESC LIMIT $6`, iam.Current(r).TenantID, id, known, cursor.ID, before, limit+1)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	out.Items = []contract.CmdbHistoryEntry{}
	var last uuid.UUID
	var recorded time.Time
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return out, e
		}
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		var item contract.CmdbHistoryEntry
		if e = json.Unmarshal(raw, &item); e != nil {
			return out, e
		}
		out.Items = append(out.Items, item)
		last = item.EventId
		recorded = item.RecordedFrom
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	if out.HasMore {
		out.NextCursor = nextCatalogCursor(binding, hardwareTimeKey(recorded, known), last)
	}
	return out, nil
}
