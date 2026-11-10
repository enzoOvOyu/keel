package cmdb

import (
	"encoding/base64"
	"encoding/json"
	"github.com/google/uuid"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"net/http"
	"strconv"
)

func (s *Service) externalRefs(w http.ResponseWriter, r *http.Request) error {
	id, e := nonzeroID(r, "ciId")
	if e != nil {
		return e
	}
	scope, e := s.authorize(r, s.IAM.Pool, id, "cmdb.assets.read")
	if e != nil {
		return e
	}
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		limit, e = strconv.Atoi(raw)
		if e != nil || limit < 1 || limit > 200 {
			return iam.Invalid
		}
	}
	filter, _ := json.Marshal([]string{scope.Tenant.String(), scope.Actor.String(), id.String(), r.URL.Query().Get("valid_at"), r.URL.Query().Get("known_at")})
	binding := base64.RawURLEncoding.EncodeToString(iam.Digest(string(filter)))
	cursor := listCursor{}
	if raw := r.URL.Query().Get("cursor"); raw != "" {
		b, e := base64.RawURLEncoding.DecodeString(raw)
		if e != nil || json.Unmarshal(b, &cursor) != nil {
			return iam.Invalid
		}
		if cursor.Scope != binding {
			return failure(409, "CURSOR_SCOPE_MISMATCH", "Cursor belongs to a different CI")
		}
	}
	valid, known, e := hardwareTimes(r, cursor.Key)
	if e != nil {
		return e
	}
	temporal := r.URL.Query().Get("valid_at") != "" || r.URL.Query().Get("known_at") != ""
	rows, e := s.IAM.Pool.Query(r.Context(), `SELECT (to_jsonb(e)-'tenant_id'-'normalized_value'-'raw_value')||jsonb_build_object('identifier_value',e.normalized_value) FROM cmdb.external_ref e WHERE tenant_id=$1 AND ci_id=$6 AND external_ref_id>$7
 AND (scope_ci_id IS NULL OR EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=e.scope_ci_id AND `+visibleCI+`))
 AND (parent_external_ref_id IS NULL OR EXISTS(SELECT 1 FROM cmdb.external_ref pr JOIN cmdb.ci c ON c.ci_id=pr.ci_id WHERE pr.external_ref_id=e.parent_external_ref_id AND `+visibleCI+`))
 AND (NOT $9::boolean OR (tstzrange(valid_from,valid_to,'[)') @> $10::timestamptz AND tstzrange(recorded_from,recorded_to,'[)') @> $11::timestamptz))
 ORDER BY external_ref_id LIMIT $8`, scope.Tenant, scope.Actor, scope.TenantGrant, scope.Grants, scope.Pending, id, cursor.ID, limit+1, temporal, valid, known)
	if e != nil {
		return e
	}
	defer rows.Close()
	out := contract.CmdbExternalRefListResponse{Items: []contract.CmdbExternalRef{}}
	var last uuid.UUID
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return e
		}
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		var item contract.CmdbExternalRef
		if e = json.Unmarshal(raw, &item); e != nil {
			return e
		}
		last = item.ExternalRefId
		out.Items = append(out.Items, item)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if out.HasMore {
		b, _ := json.Marshal(listCursor{Scope: binding, ID: last, Key: hardwareTimeKey(valid, known)})
		v := base64.RawURLEncoding.EncodeToString(b)
		out.NextCursor = &v
	}
	iam.JSON(w, 200, out)
	return nil
}
