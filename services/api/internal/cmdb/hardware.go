package cmdb

import (
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
	"net/http"
	"strings"
	"time"
)

const hardwareJSON = `jsonb_build_object('ci_id',h.ci_id,'component_id',h.ci_id,'parent_ci_id',p.parent_ci_id,
 'component_type',h.component_type,'display_name',c.display_name,'model_revision_id',p.model_revision_id,
 'slot_id',p.slot_id,'slot_name',(SELECT slot_name FROM cmdb.hardware_slot s WHERE s.tenant_id=p.tenant_id AND s.ci_id=p.slot_id),'parent_display_name',(SELECT display_name FROM cmdb.ci parent WHERE parent.tenant_id=p.tenant_id AND parent.ci_id=p.parent_ci_id),'fact_state',p.fact_state,'provenance',p.provenance)`
const containmentJSON = `jsonb_build_object('relationship_id',p.period_id,'from_ci_id',p.ci_id,'to_ci_id',p.parent_ci_id,
 'relationship_type','component_of','direction','directed','attributes','{}'::jsonb,'fact_state',p.fact_state,
 'valid_from',p.valid_from,'valid_to',p.valid_to,'recorded_from',p.recorded_from,'recorded_to',p.recorded_to,'provenance',p.provenance)`

// 游标固定双时态时间对，避免翻页过程中“现在”滑动造成关系遗漏。
func hardwareTimes(r *http.Request, key string) (time.Time, time.Time, error) {
	valid, e := timeArg(r, "valid_at")
	if e != nil {
		return valid, time.Time{}, e
	}
	known, e := timeArg(r, "known_at")
	if e != nil {
		return valid, known, e
	}
	if key != "" {
		parts := strings.Split(key, "|")
		if len(parts) != 2 {
			return valid, known, iam.Invalid
		}
		valid, e = time.Parse(time.RFC3339Nano, parts[0])
		if e != nil {
			return valid, known, iam.Invalid
		}
		known, e = time.Parse(time.RFC3339Nano, parts[1])
		if e != nil {
			return valid, known, iam.Invalid
		}
	}
	return valid, known, nil
}
func hardwareTimeKey(valid, known time.Time) string {
	return valid.Format(time.RFC3339Nano) + "|" + known.Format(time.RFC3339Nano)
}

func (s *Service) listHardware(w http.ResponseWriter, r *http.Request) error {
	out, err := s.hardwarePage(r, s.IAM.Pool)
	if err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) hardwarePage(r *http.Request, db database.DBTX) (out contract.CmdbHardwareItemListResponse, err error) {
	id, e := nonzeroID(r, "assetId")
	if e != nil {
		return out, e
	}
	scope, e := s.authorize(r, db, id, "cmdb.assets.read")
	if e != nil {
		return out, e
	}
	state := r.URL.Query().Get("fact_state")
	if state != "" && state != "planned" && state != "expected" && state != "observed" && state != "verified" {
		return out, iam.Invalid
	}
	cursor, binding, limit, e := catalogCursor(r, "hardware:"+id.String()+":"+state)
	if e != nil {
		return out, e
	}
	valid, known, e := hardwareTimes(r, cursor.Key)
	if e != nil {
		return out, e
	}
	rows, e := db.Query(r.Context(), `SELECT `+hardwareJSON+` FROM cmdb.hardware_component h JOIN cmdb.ci c USING(tenant_id,ci_id) JOIN cmdb.hardware_component_period p USING(tenant_id,ci_id)
 WHERE h.tenant_id=$1 AND p.root_asset_id=$6 AND h.ci_id>$7 AND ($8='' OR p.fact_state=$8)
 AND tstzrange(p.valid_from,p.valid_to,'[)') @> $9::timestamptz AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $10::timestamptz AND `+visibleCI+` ORDER BY h.ci_id LIMIT $11`, scope.Tenant, scope.Actor, scope.TenantGrant, scope.Grants, scope.Pending, id, cursor.ID, state, valid, known, limit+1)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	out = contract.CmdbHardwareItemListResponse{Items: []contract.CmdbHardwareComponent{}}
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return out, e
		}
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		var v contract.CmdbHardwareComponent
		if e = json.Unmarshal(raw, &v); e != nil {
			return out, e
		}
		out.Items = append(out.Items, v)
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	if out.HasMore {
		out.NextCursor = nextCatalogCursor(binding, hardwareTimeKey(valid, known), out.Items[len(out.Items)-1].CiId)
	}
	return out, nil
}

func (s *Service) hardwareRelationships(w http.ResponseWriter, r *http.Request) error {
	id, e := nonzeroID(r, "ciId")
	if e != nil {
		return e
	}
	scope, e := s.authorize(r, s.IAM.Pool, id, "cmdb.assets.read")
	if e != nil {
		return e
	}
	state := r.URL.Query().Get("fact_state")
	if state != "" && state != "planned" && state != "expected" && state != "observed" && state != "verified" {
		return iam.Invalid
	}
	cursor, binding, limit, e := catalogCursor(r, "hardware-rel:"+id.String()+":"+state+":"+r.URL.Query().Get("valid_at")+":"+r.URL.Query().Get("known_at"))
	if e != nil {
		return e
	}
	valid, known, e := hardwareTimes(r, cursor.Key)
	if e != nil {
		return e
	}
	rows, e := s.IAM.Pool.Query(r.Context(), `SELECT body FROM (
 SELECT p.period_id id,`+containmentJSON+` body FROM cmdb.hardware_component_period p
 WHERE p.tenant_id=$1 AND (p.ci_id=$6 OR p.parent_ci_id=$6) AND p.period_id>$7
 AND tstzrange(p.valid_from,p.valid_to,'[)') @> $8::timestamptz AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $9::timestamptz
 AND EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=p.ci_id AND `+visibleCI+`)
 AND EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=p.parent_ci_id AND `+visibleCI+`)
 AND EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=p.root_asset_id AND `+directVisibleCI+`)
 AND ($11='' OR p.fact_state=$11)
 UNION ALL
 SELECT p.relationship_id id,`+hardwareRelationJSON+` body FROM cmdb.hardware_relation_period p
 WHERE p.tenant_id=$1 AND (p.from_ci_id=$6 OR p.to_ci_id=$6 OR EXISTS(SELECT 1 FROM cmdb.hardware_component_period h WHERE h.tenant_id=p.tenant_id AND h.ci_id IN(p.from_ci_id,p.to_ci_id) AND h.root_asset_id=$6 AND tstzrange(h.valid_from,h.valid_to,'[)') @> $8::timestamptz AND tstzrange(h.recorded_from,h.recorded_to,'[)') @> $9::timestamptz)) AND p.relationship_id>$7
 AND tstzrange(p.valid_from,p.valid_to,'[)') @> $8::timestamptz AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $9::timestamptz
 AND EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=p.from_ci_id AND `+visibleCI+`)
 AND EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=p.to_ci_id AND `+visibleCI+`)
 AND ($11='' OR p.fact_state=$11)
 UNION ALL
 SELECT ep.parent_relation_id id,`+hcaPortJSON+` body FROM cmdb.network_port_period p JOIN cmdb.termination_point ep USING(tenant_id,ci_id) JOIN cmdb.hardware_component hc ON hc.tenant_id=p.tenant_id AND hc.ci_id=p.component_id
 WHERE p.tenant_id=$1 AND hc.component_type='hca' AND (p.component_id=$6 OR p.ci_id=$6 OR p.owner_asset_id=$6) AND ep.parent_relation_id>$7
 AND tstzrange(p.valid_from,p.valid_to,'[)') @> $8::timestamptz AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $9::timestamptz AND ($11='' OR p.fact_state=$11)
 AND EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=p.component_id AND `+visibleCI+`)
 AND EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=p.ci_id AND `+visibleCI+`)
 UNION ALL
 SELECT link.ci_id id,`+connectionRelationJSON+` body FROM cmdb.physical_connection link JOIN cmdb.connection_period p ON p.tenant_id=link.tenant_id AND p.connection_id=link.ci_id
 WHERE p.tenant_id=$1 AND $6 IN(link.endpoint_a_id,link.endpoint_b_id,link.physical_port_a_id,link.physical_port_b_id,p.owner_asset_a_id,p.owner_asset_b_id) AND link.ci_id>$7
 AND tstzrange(p.valid_from,p.valid_to,'[)') @> $8::timestamptz AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $9::timestamptz AND ($11='' OR p.fact_state=$11)
 AND EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=link.ci_id AND `+visibleCI+`)
 UNION ALL
 SELECT p.placement_id id,`+placementRelationJSON+` body FROM cmdb.rack_placement_period p WHERE p.tenant_id=$1 AND $6 IN(p.asset_id,p.rack_id) AND p.placement_id>$7
 AND tstzrange(p.valid_from,p.valid_to,'[)') @> $8::timestamptz AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $9::timestamptz AND ($11='' OR p.fact_state=$11)
 AND EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=p.asset_id AND `+directVisibleCI+`)
 AND EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=p.rack_id AND `+directVisibleCI+`)
 ) facts ORDER BY id LIMIT $10`, scope.Tenant, scope.Actor, scope.TenantGrant, scope.Grants, scope.Pending, id, cursor.ID, valid, known, limit+1, state)
	if e != nil {
		return e
	}
	defer rows.Close()
	out := contract.CmdbRelationshipListResponse{Items: []contract.CmdbRelationship{}}
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return e
		}
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		var v contract.CmdbRelationship
		if e = json.Unmarshal(raw, &v); e != nil {
			return e
		}
		out.Items = append(out.Items, v)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if out.HasMore {
		out.NextCursor = nextCatalogCursor(binding, hardwareTimeKey(valid, known), out.Items[len(out.Items)-1].RelationshipId)
	}
	iam.JSON(w, 200, out)
	return nil
}

func (s *Service) gpuIdentity(r *http.Request, id uuid.UUID, valid, known time.Time) (*contract.CmdbGPUIdentityReference, error) {
	p, e := database.New(s.IAM.Pool).CMDBHardwarePeriodAsOf(r.Context(), database.CMDBHardwarePeriodAsOfParams{TenantID: *iam.Current(r).TenantID, CiID: id, ValidAt: pgtype.Timestamptz{Time: valid, Valid: true}, KnownAt: pgtype.Timestamptz{Time: known, Valid: true}})
	if e == pgx.ErrNoRows {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	if p.ComponentType != "gpu" {
		return nil, nil
	}
	scope, e := s.authorize(r, s.IAM.Pool, p.RootAssetID, "cmdb.assets.read")
	if e != nil {
		return nil, e
	}
	if _, e = s.authorize(r, s.IAM.Pool, p.ParentCiID, "cmdb.assets.read"); e != nil {
		return nil, e
	}
	out := &contract.CmdbGPUIdentityReference{GpuCiId: id, HostCiId: &p.RootAssetID, ExternalRefs: []contract.CmdbExternalRef{}, Relationships: []contract.CmdbRelationship{}}
	if p.ModelRevisionID.Valid {
		v := uuid.UUID(p.ModelRevisionID.Bytes)
		out.ModelRevisionId = &v
	}
	rows, e := s.IAM.Pool.Query(r.Context(), `SELECT (to_jsonb(e)-'tenant_id'-'normalized_value'-'raw_value')||jsonb_build_object('identifier_value',e.normalized_value) FROM cmdb.external_ref e WHERE tenant_id=$1 AND ci_id=$6
 AND tstzrange(e.valid_from,e.valid_to,'[)') @> $7::timestamptz AND tstzrange(e.recorded_from,e.recorded_to,'[)') @> $8::timestamptz
 AND verification_state NOT IN('candidate','rejected')
 AND (scope_ci_id IS NULL OR EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=e.scope_ci_id AND `+visibleCI+`)) ORDER BY external_ref_id`, scope.Tenant, scope.Actor, scope.TenantGrant, scope.Grants, scope.Pending, id, valid, known)
	if e != nil {
		return nil, e
	}
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			rows.Close()
			return nil, e
		}
		var v contract.CmdbExternalRef
		if e = json.Unmarshal(raw, &v); e != nil {
			rows.Close()
			return nil, e
		}
		out.ExternalRefs = append(out.ExternalRefs, v)
		if v.IdentifierType == "gpu_uuid" {
			v := v.IdentifierValue
			out.GpuUuid = &v
		}
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	var raw []byte
	e = s.IAM.Pool.QueryRow(r.Context(), `SELECT `+containmentJSON+` FROM cmdb.hardware_component_period p WHERE period_id=$1`, p.PeriodID).Scan(&raw)
	if e != nil {
		return nil, e
	}
	var relation contract.CmdbRelationship
	if e = json.Unmarshal(raw, &relation); e != nil {
		return nil, e
	}
	out.Relationships = append(out.Relationships, relation)
	rows, e = s.IAM.Pool.Query(r.Context(), `SELECT `+hardwareRelationJSON+` FROM cmdb.hardware_relation_period p WHERE p.tenant_id=$1 AND (p.from_ci_id=$6 OR p.to_ci_id=$6)
      AND tstzrange(p.valid_from,p.valid_to,'[)') @> $7::timestamptz AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $8::timestamptz
      AND EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=p.from_ci_id AND `+visibleCI+`)
      AND EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=p.to_ci_id AND `+visibleCI+`) ORDER BY p.relationship_id`, scope.Tenant, scope.Actor, scope.TenantGrant, scope.Grants, scope.Pending, id, valid, known)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var data []byte
		if e = rows.Scan(&data); e != nil {
			return nil, e
		}
		var edge contract.CmdbRelationship
		if e = json.Unmarshal(data, &edge); e != nil {
			return nil, e
		}
		out.Relationships = append(out.Relationships, edge)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	return out, nil
}
