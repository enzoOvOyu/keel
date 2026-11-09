package cmdb

import (
	"encoding/json"
	"github.com/google/uuid"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"net/http"
	"strconv"
	"strings"
)

var authorityRevision = uuid.MustParse("14ec8826-7a61-5f34-8d75-d6847ed5d260")

func (s *Service) authorityPolicy(w http.ResponseWriter, r *http.Request) error {
	scope, e := s.scope(r, "cmdb.assets.read")
	if e != nil {
		return e
	}
	if !scope.TenantGrant && string(scope.Grants) == "[]" {
		return iam.Denied
	}
	id := authorityRevision
	if raw := r.URL.Query().Get("revision_id"); raw != "" {
		id, e = uuid.Parse(raw)
		if e != nil {
			return iam.Invalid
		}
	}
	var data []byte
	e = s.IAM.Pool.QueryRow(r.Context(), `SELECT policy FROM cmdb.field_authority_policy WHERE revision_id=$1`, id).Scan(&data)
	if e != nil {
		return e
	}
	var policy contract.CmdbAuthorityPolicy
	if e = json.Unmarshal(data, &policy); e != nil {
		return e
	}
	offset, limit := 0, 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		limit, e = strconv.Atoi(raw)
		if e != nil || limit < 1 || limit > 200 {
			return iam.Invalid
		}
	}
	if raw := r.URL.Query().Get("cursor"); raw != "" {
		parts := strings.Split(raw, ":")
		if len(parts) != 2 || parts[0] != id.String() {
			return failure(409, "CURSOR_SCOPE_MISMATCH", "Policy revision changed")
		}
		offset, e = strconv.Atoi(parts[1])
		if e != nil || offset < 0 || offset > len(policy.Fields) {
			return iam.Invalid
		}
	}
	end := offset + limit
	if end > len(policy.Fields) {
		end = len(policy.Fields)
	}
	policy.HasMore = end < len(policy.Fields)
	policy.Fields = policy.Fields[offset:end]
	policy.NextCursor = nil
	if policy.HasMore {
		v := id.String() + ":" + strconv.Itoa(end)
		policy.NextCursor = &v
	}
	iam.JSON(w, 200, policy)
	return nil
}
