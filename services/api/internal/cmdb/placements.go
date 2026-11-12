package cmdb

import (
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
	"math"
	"net/http"
	"strings"
	"time"
)

const placementJSON = `jsonb_build_object('placement_id',p.placement_id,'asset_id',p.asset_id,'rack_id',p.rack_id,'asset_name',(SELECT display_name FROM cmdb.ci WHERE ci_id=p.asset_id),'rack_name',(SELECT display_name FROM cmdb.ci WHERE ci_id=p.rack_id),'u_start',p.u_start,'u_height',p.u_height,'mounting_face',p.mounting_face,'fact_state',p.fact_state,'revision',p.revision,'valid_from',p.valid_from,'valid_to',p.valid_to,'recorded_from',p.recorded_from,'recorded_to',p.recorded_to,'provenance',p.provenance,'rack_model_revision_id',p.rack_model_revision_id,'asset_model_revision_id',p.asset_model_revision_id,'rack_height_u',p.rack_height_u,'height_exception_reason',p.height_exception_reason,'dimension_evaluation','not_evaluable','u_validation',CASE WHEN p.rack_height_u IS NULL THEN 'not_evaluable' ELSE 'passed' END)`

func (s *Service) listPlacements(w http.ResponseWriter, r *http.Request) error {
	out, err := s.placementPage(r, s.IAM.Pool)
	if err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) placementPage(r *http.Request, db database.DBTX) (out contract.CmdbPlacementListResponse, err error) {
	key, column := "rackId", "rack_id"
	if r.PathValue("assetId") != "" {
		key, column = "assetId", "asset_id"
	}
	id, e := nonzeroID(r, key)
	if e != nil {
		return out, e
	}
	scope, e := s.authorize(r, db, id, "cmdb.assets.read")
	if e != nil {
		return out, e
	}
	state := r.URL.Query().Get("fact_state")
	if state != "" && state != "planned" && state != "observed" && state != "expected" && state != "verified" {
		return out, iam.Invalid
	}
	cursor, binding, limit, e := catalogCursor(r, "placement:"+key+":"+id.String()+":"+state+":"+r.URL.Query().Get("valid_at")+":"+r.URL.Query().Get("known_at"))
	if e != nil {
		return out, e
	}
	valid, known, e := hardwareTimes(r, cursor.Key)
	if e != nil {
		return out, e
	}
	rows, e := db.Query(r.Context(), `SELECT `+placementJSON+` FROM cmdb.rack_placement_period p WHERE p.tenant_id=$1 AND p.`+column+`=$6 AND p.placement_id>$7 AND ($8='' OR p.fact_state=$8) AND tstzrange(p.valid_from,p.valid_to,'[)') @> $9::timestamptz AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $10::timestamptz AND EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=p.asset_id AND `+directVisibleCI+`) AND EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=p.rack_id AND `+directVisibleCI+`) ORDER BY p.placement_id LIMIT $11`, scope.Tenant, scope.Actor, scope.TenantGrant, scope.Grants, scope.Pending, id, cursor.ID, state, valid, known, limit+1)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	out = contract.CmdbPlacementListResponse{Items: []contract.CmdbPlacement{}}
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return out, e
		}
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		var item contract.CmdbPlacement
		if e = json.Unmarshal(raw, &item); e != nil {
			return out, e
		}
		out.Items = append(out.Items, item)
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	if out.HasMore {
		out.NextCursor = nextCatalogCursor(binding, hardwareTimeKey(valid, known), out.Items[len(out.Items)-1].PlacementId)
	}
	return out, nil
}
func (s *Service) rackGeometry(w http.ResponseWriter, r *http.Request) error {
	id, e := nonzeroID(r, "rackId")
	if e != nil {
		return e
	}
	scope, e := s.authorize(r, s.IAM.Pool, id, "cmdb.assets.read")
	if e != nil {
		return e
	}
	valid, known, e := hardwareTimes(r, "")
	if e != nil {
		return e
	}
	var raw []byte
	e = s.IAM.Pool.QueryRow(r.Context(), `SELECT jsonb_build_object('data',jsonb_build_object('rack_id',a.ci_id,'model_revision_id',b.model_revision_id,'rack_height_u',i.rack_height_u,'usable_depth_mm',i.usable_depth_mm,'mounting_width_inches',i.mounting_width_inches)) FROM cmdb.asset a LEFT JOIN cmdb.model_binding_period b ON b.tenant_id=a.tenant_id AND b.asset_id=a.ci_id AND tstzrange(b.valid_from,b.valid_to,'[)') @> $3::timestamptz AND tstzrange(b.recorded_from,b.recorded_to,'[)') @> $4::timestamptz LEFT JOIN cmdb.infrastructure_profile i USING(model_revision_id) WHERE a.tenant_id=$1 AND a.ci_id=$2 AND a.asset_type='rack'`, scope.Tenant, id, valid, known).Scan(&raw)
	if e == pgx.ErrNoRows {
		return failure(422, "PLACEMENT_RACK_REQUIRED", "Choose a rack asset")
	}
	if e != nil {
		return e
	}
	iam.JSON(w, 200, json.RawMessage(raw))
	return nil
}
func placementError(e error) error {
	var db *pgconn.PgError
	if errors.As(e, &db) {
		if db.Code == "23P01" {
			return failure(409, "PLACEMENT_OCCUPIED", "Rack face/U interval or this asset is already occupied in the requested fact layer and time")
		}
		if db.Code == "23514" {
			return failure(422, "PLACEMENT_INVALID", db.Message)
		}
	}
	return e
}
func (s *Service) mutatePlacement(w http.ResponseWriter, r *http.Request) error {
	var create contract.CmdbPlacementCreate
	var patch contract.CmdbPlacementPatch
	var close contract.CmdbPlacementClose
	id := uuid.Nil
	var e error
	revision := int64(0)
	ending := strings.HasSuffix(r.URL.Path, "/close")
	var input any
	if r.PathValue("id") == "" {
		if iam.Decode(r, &create) != nil {
			return iam.Invalid
		}
		input = create
	} else {
		id, e = nonzeroID(r, "id")
		if e != nil {
			return e
		}
		revision, e = iam.Revision(r)
		if e != nil {
			return e
		}
		if ending {
			if iam.Decode(r, &close) != nil {
				return iam.Invalid
			}
			input = close
		} else {
			if iam.Decode(r, &patch) != nil {
				return iam.Invalid
			}
			input = patch
		}
	}
	var rack, asset uuid.UUID
	tenant := *iam.Current(r).TenantID
	auth := func(tx pgx.Tx, _ uuid.UUID) error {
		rack, asset = create.RackCiId, create.AssetCiId
		if id != uuid.Nil {
			if err := tx.QueryRow(r.Context(), `SELECT rack_id,asset_id FROM cmdb.rack_placement WHERE tenant_id=$1 AND placement_id=$2`, tenant, id).Scan(&rack, &asset); err != nil {
				return err
			}
		}
		for _, root := range []uuid.UUID{rack, asset} {
			if _, err := s.authorize(r, tx, root, "cmdb.assets.update"); err != nil {
				return err
			}
		}
		return nil
	}
	op := "RackPlacementRecorded"
	if id != uuid.Nil {
		op = "RackPlacementCorrected"
	}
	if ending {
		op = "RackPlacementEnded"
	}
	result, e := s.command(r, op, struct {
		ID       uuid.UUID
		Revision int64
		Input    any
	}{id, revision, input}, auth, func(tx pgx.Tx) (commandResult, error) {
		return s.applyPlacement(r, tx, id, revision, create, patch, close, ending)
	})
	if e != nil {
		return e
	}
	var out contract.CmdbPlacementResponse
	if e = json.Unmarshal(result.Body, &out); e != nil {
		return e
	}
	etag(w, int64(out.Data.Revision))
	iam.JSON(w, result.Status, result.Body)
	return nil
}

const placementRelationJSON = `jsonb_build_object('relationship_id',p.placement_id,'from_ci_id',p.asset_id,'to_ci_id',p.rack_id,'from_display_name',(SELECT display_name FROM cmdb.ci WHERE ci_id=p.asset_id),'to_display_name',(SELECT display_name FROM cmdb.ci WHERE ci_id=p.rack_id),'relationship_type','mounted_at','direction','directed','attributes',jsonb_build_object('u_start',p.u_start,'u_height',p.u_height,'mounting_face',p.mounting_face,'rack_model_revision_id',p.rack_model_revision_id),'fact_state',p.fact_state,'valid_from',p.valid_from,'valid_to',p.valid_to,'recorded_from',p.recorded_from,'recorded_to',p.recorded_to,'provenance',p.provenance)`

func (s *Service) applyPlacement(r *http.Request, tx pgx.Tx, id uuid.UUID, revision int64, create contract.CmdbPlacementCreate, patch contract.CmdbPlacementPatch, close contract.CmdbPlacementClose, ending bool) (commandResult, error) {
	var rack, asset uuid.UUID
	tenant := *iam.Current(r).TenantID
	auth := func(tx pgx.Tx, _ uuid.UUID) error {
		rack, asset = create.RackCiId, create.AssetCiId
		if id != uuid.Nil {
			if err := tx.QueryRow(r.Context(), `SELECT rack_id,asset_id FROM cmdb.rack_placement WHERE tenant_id=$1 AND placement_id=$2`, tenant, id).Scan(&rack, &asset); err != nil {
				return err
			}
		}
		for _, root := range []uuid.UUID{rack, asset} {
			if _, err := s.authorize(r, tx, root, "cmdb.assets.update"); err != nil {
				return err
			}
		}
		return nil
	}
	op := "RackPlacementRecorded"
	if id != uuid.Nil {
		op = "RackPlacementCorrected"
	}
	if ending {
		op = "RackPlacementEnded"
	}

	if e := auth(tx, id); e != nil {
		return commandResult{}, e
	}
	if e := s.connectionScope(r, tx, []uuid.UUID{rack, asset}); e != nil {
		return commandResult{}, e
	}
	if !ending {
		var kind string
		if e := tx.QueryRow(r.Context(), `SELECT asset_type FROM cmdb.asset WHERE tenant_id=$1 AND ci_id=$2`, tenant, asset).Scan(&kind); e != nil {
			return commandResult{}, e
		}
		if kind == "rack" || kind == "cable" {
			return commandResult{}, failure(422, "PLACEMENT_ASSET_NOT_MOUNTABLE", "Racks and cables cannot occupy device rack units")
		}
	}
	var known time.Time
	if e := tx.QueryRow(r.Context(), `SELECT clock_timestamp()`).Scan(&known); e != nil {
		return commandResult{}, e
	}
	valid := create.ValidFrom
	start, height := create.UStart, create.UHeight
	face, state := string(create.MountingFace), string(create.FactState)
	exception := create.HeightExceptionReason
	evidence := create.EvidenceRef
	newRevision := int64(1)
	period := uuid.New()
	target := id
	var previous contract.CmdbPlacement
	var oldPeriod uuid.UUID
	var previousRaw []byte
	if id != uuid.Nil {
		var current int64
		if e := tx.QueryRow(r.Context(), `SELECT revision FROM cmdb.rack_placement WHERE tenant_id=$1 AND placement_id=$2 FOR UPDATE`, tenant, id).Scan(&current); e != nil {
			return commandResult{}, e
		}
		if current != revision {
			return commandResult{}, failure(412, "REVISION_MISMATCH", "Refresh the placement before changing it")
		}
		if e := tx.QueryRow(r.Context(), `SELECT p.period_id,`+placementJSON+` FROM cmdb.rack_placement_period p WHERE p.tenant_id=$1 AND p.placement_id=$2 AND p.recorded_to IS NULL AND p.valid_to IS NULL`, tenant, id).Scan(&oldPeriod, &previousRaw); e == pgx.ErrNoRows {
			return commandResult{}, failure(409, "PLACEMENT_ENDED", "Placement already ended")
		} else if e != nil {
			return commandResult{}, e
		}
		if e := json.Unmarshal(previousRaw, &previous); e != nil {
			return commandResult{}, e
		}
		start, height, face, state = previous.UStart, previous.UHeight, string(previous.MountingFace), string(previous.FactState)
		exception = previous.HeightExceptionReason
		valid = patch.ValidFrom
		evidence = patch.EvidenceRef
		newRevision = current + 1
		if patch.UStart != nil {
			start = *patch.UStart
		}
		if patch.UHeight != nil {
			height = *patch.UHeight
		}
		if patch.MountingFace != nil {
			face = string(*patch.MountingFace)
		}
		if patch.HeightExceptionReason != nil {
			exception = patch.HeightExceptionReason
		}
		if ending {
			valid = close.ValidTo
			evidence = close.EvidenceRef
		}
		if !valid.After(previous.ValidFrom) {
			return commandResult{}, failure(422, "PLACEMENT_TIME_INVALID", "Effective time must follow the current placement period")
		}
	}
	valid = valid.Truncate(time.Microsecond)
	if valid.IsZero() || state == "observed" && valid.After(known) || strings.TrimSpace(evidence) == "" || start < 1 || height <= 0 || math.Mod(float64(start)*2, 1) != 0 || math.Mod(float64(height)*2, 1) != 0 || !strings.Contains("|front|rear|both|", "|"+face+"|") || (state != "planned" && state != "observed") || rack == asset {
		return commandResult{}, iam.Invalid
	}
	if exception != nil && strings.TrimSpace(*exception) == "" {
		exception = nil
	}
	prov := domainProvenance(r, known, evidence)
	var refs []contract.CmdbProvenanceRef
	_ = json.Unmarshal(prov, &refs)
	refs[0].ObservedAt = valid
	prov, _ = json.Marshal(refs)
	if id == uuid.Nil {
		target = uuid.New()
		if _, e := tx.Exec(r.Context(), `INSERT INTO cmdb.rack_placement(placement_id,tenant_id,rack_id,asset_id,fact_state) VALUES($1,$2,$3,$4,$5)`, target, tenant, rack, asset, state); e != nil {
			return commandResult{}, e
		}
	} else {
		if _, e := tx.Exec(r.Context(), `UPDATE cmdb.rack_placement SET revision=revision+1 WHERE placement_id=$1;`, target); e != nil {
			return commandResult{}, e
		}
		if _, e := tx.Exec(r.Context(), `UPDATE cmdb.rack_placement_period SET recorded_to=$2 WHERE period_id=$1`, oldPeriod, known); e != nil {
			return commandResult{}, e
		}
		// 截断历史沿用原规格；关闭事件的证据追加到该关系历史，不重新解释当时的型号。
		historyID := uuid.New()
		if ending {
			historyID = period
		}
		if _, e := tx.Exec(r.Context(), `INSERT INTO cmdb.rack_placement_period SELECT $2,tenant_id,placement_id,rack_id,asset_id,fact_state,CASE WHEN $5 THEN $6 ELSE revision END,u_start,u_height,mounting_face,rack_model_revision_id,asset_model_revision_id,rack_height_u,height_exception_reason,valid_from,$3,$4,NULL,CASE WHEN $5 THEN provenance||$7::jsonb ELSE provenance END FROM cmdb.rack_placement_period WHERE period_id=$1`, oldPeriod, historyID, valid, known, ending, newRevision, prov); e != nil {
			return commandResult{}, placementError(e)
		}
	}
	if !ending {
		var rackModel *uuid.UUID
		var assetModel *uuid.UUID
		var capacity *int
		if e := tx.QueryRow(r.Context(), `SELECT b.model_revision_id,i.rack_height_u FROM cmdb.model_binding_period b JOIN cmdb.infrastructure_profile i USING(model_revision_id) WHERE b.tenant_id=$1 AND b.asset_id=$2 AND i.category='rack' AND tstzrange(b.valid_from,b.valid_to,'[)') @> $3::timestamptz AND tstzrange(b.recorded_from,b.recorded_to,'[)') @> $4::timestamptz`, tenant, rack, valid, known).Scan(&rackModel, &capacity); e == pgx.ErrNoRows {
			if state != "planned" {
				return commandResult{}, failure(422, "RACK_GEOMETRY_REQUIRED", "Observed placement requires known rack geometry")
			}
		} else if e != nil {
			return commandResult{}, e
		}
		if e := tx.QueryRow(r.Context(), `SELECT (SELECT model_revision_id FROM cmdb.model_binding_period WHERE tenant_id=$1 AND asset_id=$2 AND tstzrange(valid_from,valid_to,'[)') @> $3::timestamptz AND tstzrange(recorded_from,recorded_to,'[)') @> $4::timestamptz)`, tenant, asset, valid, known).Scan(&assetModel); e != nil {
			return commandResult{}, e
		}
		if _, e := tx.Exec(r.Context(), `INSERT INTO cmdb.rack_placement_period(period_id,tenant_id,placement_id,rack_id,asset_id,fact_state,revision,u_start,u_height,mounting_face,rack_model_revision_id,asset_model_revision_id,rack_height_u,height_exception_reason,valid_from,recorded_from,provenance) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`, period, tenant, target, rack, asset, state, newRevision, start, height, face, rackModel, assetModel, capacity, exception, valid, known, prov); e != nil {
			return commandResult{}, placementError(e)
		}
	}
	for _, root := range []uuid.UUID{rack, asset} {
		var rev int64
		if e := tx.QueryRow(r.Context(), `UPDATE cmdb.ci SET revision=revision+1,updated_at=$3 WHERE tenant_id=$1 AND ci_id=$2 RETURNING revision`, tenant, root, known).Scan(&rev); e != nil {
			return commandResult{}, e
		}
		if e := s.change(r, tx, root, rev, op, []string{"rack_placement"}); e != nil {
			return commandResult{}, e
		}
	}
	var raw []byte
	e := tx.QueryRow(r.Context(), `SELECT jsonb_build_object('data',`+placementJSON+`) FROM cmdb.rack_placement_period p WHERE p.period_id=$1`, period).Scan(&raw)
	status := 201
	if id != uuid.Nil {
		status = 200
	}
	return commandResult{ID: target, Body: raw, Status: status}, e
}
