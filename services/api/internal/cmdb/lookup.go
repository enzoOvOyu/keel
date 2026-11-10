package cmdb

import (
	"errors"
	"github.com/google/uuid"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"net/http"
)

func (s *Service) lookup(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	kind := q.Get("identifier_type")
	key := contract.CmdbIdentityKey{IdentifierType: contract.CmdbIdentifierType(kind), IdentifierValue: q.Get("value"), Provider: q.Get("provider"), EntityFamily: q.Get("entity_family")}
	for name, out := range map[string]**string{"provider_instance": &key.ProviderInstance, "generation": &key.Generation} {
		if values, ok := q[name]; ok {
			v := values[0]
			*out = &v
		}
	}
	for name, out := range map[string]**uuid.UUID{"manufacturer_id": &key.ManufacturerId, "scope_ci_id": &key.ScopeCiId, "parent_external_ref_id": &key.ParentExternalRefId} {
		if raw := q.Get(name); raw != "" {
			id, e := uuid.Parse(raw)
			if e != nil {
				return iam.Invalid
			}
			*out = &id
		}
	}
	// 查询可不限定供应商；仅格式规范化使用临时非空值，查询不会写入虚构来源。
	runtime := kind == "dcgm_entity_id" || kind == "mig_uuid" || kind == "mig_gi_id" || kind == "mig_ci_id" || kind == "ib_guid" || kind == "ib_port_guid"
	if runtime && key.EntityFamily == "" {
		return failure(422, "IDENTITY_SCOPE_REQUIRED", "Supply the identifier family and required parent/epoch scope")
	}
	originalProvider, originalFamily := key.Provider, key.EntityFamily
	if key.Provider == "" {
		key.Provider = "query"
	}
	if key.EntityFamily == "" {
		key.EntityFamily = "query"
	}
	normalized, e := NormalizeIdentity(key)
	if errors.Is(e, ErrIdentityScope) {
		return failure(422, "IDENTITY_SCOPE_REQUIRED", "Supply the required host/parent/epoch scope")
	}
	if e != nil {
		return iam.Invalid
	}
	valid, e := timeArg(r, "valid_at")
	if e != nil {
		return e
	}
	known, e := timeArg(r, "known_at")
	if e != nil {
		return e
	}
	scope, e := s.scope(r, "cmdb.assets.read")
	if e != nil {
		return e
	}
	rows, e := s.IAM.Pool.Query(r.Context(), `SELECT DISTINCT c.ci_id,c.tenant_id,c.ci_type,c.display_name,c.lifecycle_state,c.revision
 FROM cmdb.ci c JOIN cmdb.external_ref e USING(tenant_id,ci_id)
 WHERE c.tenant_id=$1 AND `+visibleCI+` AND e.identifier_type=$6 AND e.normalized_value=$7
 AND ($8='' OR e.provider=$8) AND ($9='' OR e.entity_family=$9)
 AND ($10::text IS NULL OR e.provider_instance=$10)
 AND e.scope_ci_id IS NOT DISTINCT FROM $11::uuid
 AND e.generation IS NOT DISTINCT FROM $12::text
 AND e.parent_external_ref_id IS NOT DISTINCT FROM $13::uuid
 AND tstzrange(e.valid_from,e.valid_to,'[)') @> $14::timestamptz
 AND tstzrange(e.recorded_from,e.recorded_to,'[)') @> $15::timestamptz
 AND ($16::uuid IS NULL OR e.manufacturer_id=$16)
 AND e.verification_state NOT IN('candidate','rejected') ORDER BY c.ci_id LIMIT 201`, scope.Tenant, scope.Actor, scope.TenantGrant, scope.Grants, scope.Pending, kind, normalized.IdentifierValue, originalProvider, originalFamily, key.ProviderInstance, key.ScopeCiId, key.Generation, key.ParentExternalRefId, valid, known, key.ManufacturerId)
	if e != nil {
		return e
	}
	defer rows.Close()
	out := contract.CmdbIdentityLookupResponse{Outcome: "UNRESOLVED", Candidates: []contract.CmdbCI{}, ValidAt: valid, KnownAt: known}
	for rows.Next() {
		var ci contract.CmdbCI
		if e = rows.Scan(&ci.CiId, &ci.TenantId, &ci.CiType, &ci.DisplayName, &ci.LifecycleState, &ci.Revision); e != nil {
			return e
		}
		out.Candidates = append(out.Candidates, ci)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if len(out.Candidates) == 1 {
		out.Outcome = "MATCHED"
		out.MatchedCi = &out.Candidates[0]
		out.Candidates = []contract.CmdbCI{}
		rows.Close()
		gpuID := out.MatchedCi.CiId
		if out.MatchedCi.CiType == "mig_resource" {
			if e = s.IAM.Pool.QueryRow(r.Context(), `SELECT parent_gpu_ci_id FROM cmdb.mig_resource WHERE tenant_id=$1 AND ci_id=$2`, scope.Tenant, gpuID).Scan(&gpuID); e != nil {
				return e
			}
		}
		out.Gpu, e = s.gpuIdentity(r, gpuID, valid, known)
		if e == iam.Missing {
			out.Outcome = "UNRESOLVED"
			out.MatchedCi = nil
			out.Gpu = nil
		} else if e != nil {
			return e
		}
	}
	if len(out.Candidates) > 1 {
		out.Outcome = "CANDIDATE"
	}
	iam.JSON(w, 200, out)
	return nil
}
