package cmdb

import (
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"net/http"
	"strings"
	"time"
)

const cableJSON = `(to_jsonb(p)-'period_id'-'tenant_id')||jsonb_build_object('ci_id',p.cable_id)`

func (s *Service) getCable(w http.ResponseWriter, r *http.Request) error {
	id, e := nonzeroID(r, "id")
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
	state := r.URL.Query().Get("fact_state")
	if state != "" && state != "planned" && state != "observed" {
		return iam.Invalid
	}
	var raw []byte
	e = s.IAM.Pool.QueryRow(r.Context(), `SELECT `+cableJSON+` FROM cmdb.cable_period p WHERE p.tenant_id=$1 AND p.cable_id=$2 AND ($5='' OR p.fact_state=$5) AND tstzrange(p.valid_from,p.valid_to,'[)') @> $3::timestamptz AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $4::timestamptz ORDER BY (p.fact_state='observed') DESC LIMIT 1`, scope.Tenant, id, valid, known, state).Scan(&raw)
	if e == pgx.ErrNoRows {
		return failure(404, "CABLE_PROFILE_NOT_FOUND", "No cable specifications recorded for this fact layer and time")
	}
	if e != nil {
		return e
	}
	iam.JSON(w, 200, map[string]any{"data": json.RawMessage(raw)})
	return nil
}
func (s *Service) recordCable(w http.ResponseWriter, r *http.Request) error {
	var in contract.CmdbCableRecord
	if e := iam.Decode(r, &in); e != nil {
		return e
	}
	if !in.FactState.Valid() || in.ValidFrom.IsZero() || strings.TrimSpace(in.EvidenceRef) == "" {
		return iam.Invalid
	}
	for _, v := range []string{in.CableType, in.MediaType, in.ConnectorAType, in.ConnectorBType} {
		if strings.TrimSpace(v) == "" {
			return iam.Invalid
		}
	}
	if in.LengthMm != nil && *in.LengthMm < 0 || in.RatedSpeedBps != nil && *in.RatedSpeedBps < 0 {
		return iam.Invalid
	}
	r.SetPathValue("assetId", r.PathValue("id"))
	return s.hardwareCommand(w, r, "CableProfileRecorded", in, func(tx pgx.Tx, tenant, id uuid.UUID, known time.Time, revision int64) (any, error) {
		return s.applyCableProfile(r, tx, tenant, id, known, revision, in)
	})
}

func (s *Service) applyCableProfile(r *http.Request, tx pgx.Tx, tenant, id uuid.UUID, known time.Time, revision int64, in contract.CmdbCableRecord) (any, error) {
	var kind string
	if e := tx.QueryRow(r.Context(), `SELECT asset_type FROM cmdb.asset WHERE tenant_id=$1 AND ci_id=$2`, tenant, id).Scan(&kind); e != nil {
		return nil, e
	}
	if kind != "cable" {
		return nil, failure(422, "CABLE_ASSET_REQUIRED", "Choose a cable asset")
	}
	valid := in.ValidFrom.UTC().Truncate(time.Microsecond)
	if in.FactState == "observed" && valid.After(known) {
		return nil, failure(422, "OBSERVATION_IN_FUTURE", "Observed cable facts cannot be in the future")
	}
	var old uuid.UUID
	var start time.Time
	e := tx.QueryRow(r.Context(), `SELECT period_id,valid_from FROM cmdb.cable_period WHERE tenant_id=$1 AND cable_id=$2 AND fact_state=$3 AND recorded_to IS NULL AND valid_to IS NULL`, tenant, id, in.FactState).Scan(&old, &start)
	if e != nil && e != pgx.ErrNoRows {
		return nil, e
	}
	if e == nil {
		if !valid.After(start) {
			return nil, failure(409, "CABLE_VALIDITY_CONFLICT", "Correction requires a later effective time")
		}
		if _, e = tx.Exec(r.Context(), `UPDATE cmdb.cable_period SET recorded_to=$3 WHERE tenant_id=$1 AND period_id=$2`, tenant, old, known); e != nil {
			return nil, e
		}
		if _, e = tx.Exec(r.Context(), `INSERT INTO cmdb.cable_period SELECT $3,tenant_id,cable_id,cable_type,media_type,connector_a_type,connector_b_type,length_mm,rated_speed_bps,part_number,fact_state,revision,valid_from,$4,$5,NULL,provenance FROM cmdb.cable_period WHERE tenant_id=$1 AND period_id=$2`, tenant, old, uuid.New(), valid, known); e != nil {
			return nil, e
		}
	}
	var provenance []contract.CmdbProvenanceRef
	_ = json.Unmarshal(domainProvenance(r, known, in.EvidenceRef), &provenance)
	provenance[0].ObservedAt = valid
	prov, _ := json.Marshal(provenance)
	var raw []byte
	e = tx.QueryRow(r.Context(), `INSERT INTO cmdb.cable_period AS p(period_id,tenant_id,cable_id,cable_type,media_type,connector_a_type,connector_b_type,length_mm,rated_speed_bps,part_number,fact_state,revision,valid_from,recorded_from,provenance) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15) RETURNING `+cableJSON, uuid.New(), tenant, id, in.CableType, in.MediaType, in.ConnectorAType, in.ConnectorBType, in.LengthMm, in.RatedSpeedBps, in.PartNumber, in.FactState, revision, valid, known, prov).Scan(&raw)
	return map[string]any{"data": json.RawMessage(raw)}, e
}
