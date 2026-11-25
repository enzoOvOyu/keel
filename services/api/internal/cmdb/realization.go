package cmdb

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
)

const realizationJSON = `jsonb_build_object('realization_id',p.realization_id,'expectation_id',p.expectation_id,'component_id',p.component_id,'component_display_name',(SELECT display_name FROM cmdb.ci c WHERE c.tenant_id=p.tenant_id AND c.ci_id=p.component_id),'valid_from',p.valid_from,'valid_to',p.valid_to,'recorded_from',p.recorded_from,'recorded_to',p.recorded_to,'fact_state',p.fact_state,'provenance',p.provenance)`

func (s *Service) componentExpectations(w http.ResponseWriter, r *http.Request) error {
	out, err := s.expectationPage(r, s.IAM.Pool)
	if err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) expectationPage(r *http.Request, db database.DBTX) (out contract.CmdbComponentExpectationListResponse, err error) {
	id, e := nonzeroID(r, "assetId")
	if e != nil {
		return out, e
	}
	scope, e := s.authorize(r, db, id, "cmdb.assets.read")
	if e != nil {
		return out, e
	}
	cursor, binding, limit, e := catalogCursor(r, "expectations:"+id.String()+":"+r.URL.Query().Get("valid_at")+":"+r.URL.Query().Get("known_at"))
	if e != nil {
		return out, e
	}
	valid, known, e := hardwareTimes(r, cursor.Key)
	if e != nil {
		return out, e
	}
	rows, e := db.Query(r.Context(), `SELECT jsonb_build_object('expectation_id',e.expectation_id,'asset_id',e.asset_id,'binding_id',e.binding_id,'source_model_revision_id',e.model_revision_id,'template_path',e.template_path,'component_type',t.component_type,'component_model_revision_id',t.component_model_revision_id,'quantity',e.quantity,'realized_count',n.count,'unlinked_count',e.quantity-n.count)
 FROM cmdb.expected_component e JOIN cmdb.component_template t USING(model_revision_id,template_path)
 JOIN cmdb.model_binding_period b ON b.binding_id=e.binding_id AND b.tenant_id=e.tenant_id AND b.asset_id=e.asset_id AND b.model_revision_id=e.model_revision_id
 CROSS JOIN LATERAL(SELECT count(*) FROM cmdb.component_realization_period p WHERE p.tenant_id=e.tenant_id AND p.expectation_id=e.expectation_id AND tstzrange(p.valid_from,p.valid_to,'[)') @> $3::timestamptz AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $4::timestamptz)n
 WHERE e.tenant_id=$1 AND e.asset_id=$2 AND e.expectation_id>$5 AND tstzrange(b.valid_from,b.valid_to,'[)') @> $3::timestamptz AND tstzrange(b.recorded_from,b.recorded_to,'[)') @> $4::timestamptz ORDER BY e.expectation_id LIMIT $6`, scope.Tenant, id, valid, known, cursor.ID, limit+1)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	out = contract.CmdbComponentExpectationListResponse{Items: []contract.CmdbComponentExpectationStatus{}}
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return out, e
		}
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		var item contract.CmdbComponentExpectationStatus
		if e = json.Unmarshal(raw, &item); e != nil {
			return out, e
		}
		out.Items = append(out.Items, item)
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	if out.HasMore {
		out.NextCursor = nextCatalogCursor(binding, hardwareTimeKey(valid, known), out.Items[len(out.Items)-1].ExpectationId)
	}
	return out, nil
}
func (s *Service) componentRealizations(w http.ResponseWriter, r *http.Request) error {
	id, e := nonzeroID(r, "assetId")
	if e != nil {
		return e
	}
	scope, e := s.authorize(r, s.IAM.Pool, id, "cmdb.assets.read")
	if e != nil {
		return e
	}
	cursor, binding, limit, e := catalogCursor(r, "realizations:"+id.String()+":"+r.URL.Query().Get("valid_at")+":"+r.URL.Query().Get("known_at"))
	if e != nil {
		return e
	}
	valid, known, e := hardwareTimes(r, cursor.Key)
	if e != nil {
		return e
	}
	rows, e := s.IAM.Pool.Query(r.Context(), `SELECT `+realizationJSON+` FROM cmdb.component_realization l JOIN cmdb.component_realization_period p USING(tenant_id,realization_id) WHERE l.tenant_id=$1 AND l.asset_id=$2 AND l.realization_id>$5 AND tstzrange(p.valid_from,p.valid_to,'[)') @> $3::timestamptz AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $4::timestamptz ORDER BY l.realization_id LIMIT $6`, scope.Tenant, id, valid, known, cursor.ID, limit+1)
	if e != nil {
		return e
	}
	defer rows.Close()
	out := contract.CmdbComponentRealizationListResponse{Items: []contract.CmdbComponentRealization{}}
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return e
		}
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		var item contract.CmdbComponentRealization
		if e = json.Unmarshal(raw, &item); e != nil {
			return e
		}
		out.Items = append(out.Items, item)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if out.HasMore {
		out.NextCursor = nextCatalogCursor(binding, hardwareTimeKey(valid, known), out.Items[len(out.Items)-1].RealizationId)
	}
	iam.JSON(w, 200, out)
	return nil
}

// 关联是独立事实；型号重绑只关闭旧 Expected 的关联，不删除物理组件。
func closeRealizationPeriods(r *http.Request, tx pgx.Tx, tenant, asset uuid.UUID, link *uuid.UUID, effective, recorded time.Time) error {
	_, e := tx.Exec(r.Context(), `WITH closed AS(UPDATE cmdb.component_realization_period p SET recorded_to=$5 FROM cmdb.component_realization l WHERE p.tenant_id=l.tenant_id AND p.realization_id=l.realization_id AND l.tenant_id=$1 AND l.asset_id=$2 AND ($3::uuid IS NULL OR l.realization_id=$3) AND p.recorded_to IS NULL AND (p.valid_to IS NULL OR p.valid_to>$4) RETURNING p.*)
 INSERT INTO cmdb.component_realization_period(period_id,tenant_id,realization_id,component_id,expectation_id,valid_from,valid_to,recorded_from,fact_state,provenance) SELECT gen_random_uuid(),tenant_id,realization_id,component_id,expectation_id,valid_from,$4,$5,fact_state,provenance FROM closed WHERE valid_from<$4`, tenant, asset, link, effective, recorded)
	return e
}
func (s *Service) mutateRealization(w http.ResponseWriter, r *http.Request) error {
	asset, e := nonzeroID(r, "assetId")
	if e != nil {
		return e
	}
	revision, e := iam.Revision(r)
	if e != nil {
		return e
	}
	var input contract.CmdbComponentRealizationCreate
	var link uuid.UUID
	closing := r.PathValue("realizationId") != ""
	if closing {
		link, e = nonzeroID(r, "realizationId")
		if e != nil {
			return e
		}
		var in contract.CmdbComponentRealizationClose
		if iam.Decode(r, &in) != nil {
			return iam.Invalid
		}
		input.Reason = in.Reason
		input.EvidenceRef = in.EvidenceRef
	} else {
		if iam.Decode(r, &input) != nil || input.ComponentId == uuid.Nil || input.ExpectationId == uuid.Nil {
			return iam.Invalid
		}
	}
	if strings.TrimSpace(input.Reason) == "" || strings.TrimSpace(input.EvidenceRef) == "" {
		return iam.Invalid
	}
	if _, e = s.authorize(r, s.IAM.Pool, asset, "cmdb.assets.update"); e != nil {
		return e
	}
	operation := "cmdb.realization.create"
	if closing {
		operation = "cmdb.realization.close"
	}
	payload := struct {
		Asset, Link uuid.UUID
		Revision    int64
		Input       contract.CmdbComponentRealizationCreate
	}{asset, link, revision, input}
	result, e := s.command(r, operation, payload, func(tx pgx.Tx, _ uuid.UUID) error { _, e := s.authorize(r, tx, asset, "cmdb.assets.update"); return e }, func(tx pgx.Tx) (commandResult, error) {
		tenant := *iam.Current(r).TenantID
		ci, e := database.New(tx).CMDBLockCI(r.Context(), database.CMDBLockCIParams{TenantID: tenant, CiID: asset})
		if e != nil {
			return commandResult{}, e
		}
		if _, e = s.authorize(r, tx, asset, "cmdb.assets.update"); e != nil {
			return commandResult{}, e
		}
		if e = s.writeScope(r, tx, asset); e != nil {
			return commandResult{}, e
		}
		if ci.Revision != revision {
			return commandResult{}, failure(412, "REVISION_MISMATCH", "Asset changed; refresh the hardware comparison")
		}
		var now time.Time
		if e = tx.QueryRow(r.Context(), `SELECT clock_timestamp()`).Scan(&now); e != nil {
			return commandResult{}, e
		}
		var raw []byte
		if closing {
			e = tx.QueryRow(r.Context(), `SELECT `+realizationJSON+` FROM cmdb.component_realization l JOIN cmdb.component_realization_period p USING(tenant_id,realization_id) WHERE l.tenant_id=$1 AND l.asset_id=$2 AND l.realization_id=$3 AND p.recorded_to IS NULL AND tstzrange(p.valid_from,p.valid_to,'[)') @> $4::timestamptz`, tenant, asset, link, now).Scan(&raw)
			if e != nil {
				return commandResult{}, e
			}
			if e = closeRealizationPeriods(r, tx, tenant, asset, &link, now, now); e != nil {
				return commandResult{}, e
			}
		} else {
			raw, e = createComponentRealization(r, tx, tenant, asset, input, now, contract.CmdbProvenanceRef{})
			if e != nil {
				return commandResult{}, e
			}
		}
		_, e = tx.Exec(r.Context(), `UPDATE cmdb.ci SET revision=revision+1,updated_at=$3 WHERE tenant_id=$1 AND ci_id=$2`, tenant, asset, now)
		if e != nil {
			return commandResult{}, e
		}
		kind := "ComponentRealized"
		if closing {
			kind = "ComponentRealizationClosed"
		}
		if e = s.change(r, tx, asset, revision+1, kind, []string{"component_realizations"}); e != nil {
			return commandResult{}, e
		}
		var item contract.CmdbComponentRealization
		if e = json.Unmarshal(raw, &item); e != nil {
			return commandResult{}, e
		}
		status := 201
		if closing {
			item.ValidTo = &now
			item.RecordedFrom = now
			item.RecordedTo = nil
			status = 200
		}
		response, e := json.Marshal(contract.CmdbComponentRealizationResponse{Data: item, AssetRevision: int(revision + 1)})
		return commandResult{ID: asset, Status: status, Body: response}, e
	})
	if e != nil {
		return e
	}
	var response contract.CmdbComponentRealizationResponse
	if e = json.Unmarshal(result.Body, &response); e != nil {
		return e
	}
	etag(w, int64(response.AssetRevision))
	iam.JSON(w, result.Status, result.Body)
	return nil
}

// Both manual decisions and confirmed Provision readback use the same typed
// placement, capacity, model and temporal checks to open a realization.
func createComponentRealization(r *http.Request, tx pgx.Tx, tenant, asset uuid.UUID, input contract.CmdbComponentRealizationCreate, now time.Time, source contract.CmdbProvenanceRef) ([]byte, error) {
	var kind string
	var expectedModel *uuid.UUID
	var end *time.Time
	var quantity, count int
	e := tx.QueryRow(r.Context(), `SELECT t.component_type,t.component_model_revision_id,b.valid_to,e.quantity,(SELECT count(*) FROM cmdb.component_realization_period p WHERE p.tenant_id=e.tenant_id AND p.expectation_id=e.expectation_id AND p.recorded_to IS NULL AND (p.valid_to IS NULL OR p.valid_to>$4)) FROM cmdb.expected_component e JOIN cmdb.component_template t USING(model_revision_id,template_path) JOIN cmdb.model_binding_period b ON b.binding_id=e.binding_id AND b.tenant_id=e.tenant_id AND b.asset_id=e.asset_id AND b.model_revision_id=e.model_revision_id WHERE e.tenant_id=$1 AND e.asset_id=$2 AND e.expectation_id=$3 AND b.recorded_to IS NULL AND tstzrange(b.valid_from,b.valid_to,'[)') @> $4::timestamptz FOR UPDATE OF e`, tenant, asset, input.ExpectationId, now).Scan(&kind, &expectedModel, &end, &quantity, &count)
	if e != nil {
		return nil, e
	}
	if count >= quantity {
		return nil, failure(409, "EXPECTATION_FULL", "All expected positions are already associated")
	}
	var actualKind string
	var actualModel *uuid.UUID
	var actualEnd *time.Time
	e = tx.QueryRow(r.Context(), `SELECT h.component_type,p.model_revision_id,p.valid_to FROM cmdb.hardware_component h JOIN cmdb.hardware_component_period p USING(tenant_id,ci_id) JOIN cmdb.ci c USING(tenant_id,ci_id) WHERE h.tenant_id=$1 AND h.ci_id=$2 AND p.root_asset_id=$3 AND p.recorded_to IS NULL AND tstzrange(p.valid_from,p.valid_to,'[)') @> $4::timestamptz FOR UPDATE OF c,p`, tenant, input.ComponentId, asset, now).Scan(&actualKind, &actualModel, &actualEnd)
	if e != nil {
		return nil, e
	}
	if kind != actualKind || expectedModel != nil && (actualModel == nil || *expectedModel != *actualModel) {
		return nil, failure(422, "COMPONENT_EXPECTATION_MISMATCH", "Component type and exact model must match the expectation")
	}
	if actualEnd != nil && (end == nil || actualEnd.Before(*end)) {
		end = actualEnd
	}
	link := uuid.New()
	_, e = tx.Exec(r.Context(), `INSERT INTO cmdb.component_realization(realization_id,tenant_id,asset_id,expectation_id,component_id,created_by,reason) VALUES($1,$2,$3,$4,$5,$6,$7)`, link, tenant, asset, input.ExpectationId, input.ComponentId, iam.Current(r).UserID, input.Reason)
	if e != nil {
		return nil, e
	}
	if source.EvidenceRef == "" {
		source = contract.CmdbProvenanceRef{SourceSystem: "manual", SourceRevisionId: link.String(), EvidenceRef: input.EvidenceRef,
			ObservedAt: now, ReceivedAt: now, AuthorityPolicyRevision: authorityRevision}
	} else {
		source.ReceivedAt = now
	}
	provenance, _ := json.Marshal([]contract.CmdbProvenanceRef{source})
	var raw []byte
	e = tx.QueryRow(r.Context(), `INSERT INTO cmdb.component_realization_period AS p(period_id,tenant_id,realization_id,component_id,expectation_id,valid_from,valid_to,recorded_from,fact_state,provenance) VALUES($1,$2,$3,$4,$5,$6,$7,$6,'observed',$8) RETURNING `+realizationJSON, uuid.New(), tenant, link, input.ComponentId, input.ExpectationId, now, end, provenance).Scan(&raw)
	if e != nil {
		return nil, e
	}
	return raw, nil
}
