package cmdb

import (
	"encoding/json"
	"github.com/google/uuid"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"net"
	"net/http"
	"strings"
)

func searchTerm(value string) string {
	value = strings.TrimSpace(value)
	if mac, e := net.ParseMAC(value); e == nil {
		return mac.String()
	}
	return value
}
func (s *Service) search(w http.ResponseWriter, r *http.Request) error {
	term := searchTerm(r.URL.Query().Get("q"))
	if term == "" {
		return iam.Invalid
	}
	scope, e := s.scope(r, "cmdb.assets.read")
	if e != nil {
		return e
	}
	cursor, binding, limit, e := catalogCursor(r, "search:"+term+":"+string(scope.Grants)+":"+string(scope.Pending))
	if e != nil {
		return e
	}
	rows, e := s.IAM.Pool.Query(r.Context(), `SELECT c.ci_id,jsonb_strip_nulls(jsonb_build_object('ci_id',c.ci_id,'ci_type',c.ci_type,'display_name',c.display_name,'matched_identifier_type',er.identifier_type,'matched_identifier_value',er.normalized_value)) FROM cmdb.ci c
 LEFT JOIN LATERAL(SELECT identifier_type,normalized_value FROM cmdb.external_ref x WHERE x.tenant_id=c.tenant_id AND x.ci_id=c.ci_id AND lower(x.normalized_value)=lower($6) AND x.recorded_to IS NULL AND tstzrange(x.valid_from,x.valid_to,'[)') @> now() ORDER BY x.external_ref_id LIMIT 1) er ON true
 WHERE c.tenant_id=$1 AND `+visibleCI+` AND c.ci_id>$7 AND (c.display_name ILIKE '%'||$6||'%' OR c.ci_id::text=$6 OR er.identifier_type IS NOT NULL OR EXISTS(SELECT 1 FROM cmdb.model_binding_period b JOIN cmdb.model_revision mr USING(model_revision_id) JOIN cmdb.product_model pm USING(model_id) WHERE b.tenant_id=c.tenant_id AND b.asset_id=c.ci_id AND b.recorded_to IS NULL AND tstzrange(b.valid_from,b.valid_to,'[)') @> now() AND pm.model_name ILIKE '%'||$6||'%')) ORDER BY c.ci_id LIMIT $8`, scope.Tenant, scope.Actor, scope.TenantGrant, scope.Grants, scope.Pending, term, cursor.ID, limit+1)
	if e != nil {
		return e
	}
	defer rows.Close()
	// The schema's anonymous item type is decoded from the bounded SQL projection.
	rawItems := []json.RawMessage{}
	last := uuid.Nil
	more := false
	for rows.Next() {
		var id uuid.UUID
		var raw json.RawMessage
		if e = rows.Scan(&id, &raw); e != nil {
			return e
		}
		if len(rawItems) == limit {
			more = true
			break
		}
		last = id
		rawItems = append(rawItems, raw)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	var next *string
	if more {
		next = nextCatalogCursor(binding, "", last)
	}
	raw, e := json.Marshal(map[string]any{"items": rawItems, "has_more": more, "next_cursor": next})
	if e != nil {
		return e
	}
	var out contract.CmdbSearchResponse
	if e = json.Unmarshal(raw, &out); e != nil {
		return e
	}
	iam.JSON(w, 200, out)
	return nil
}
