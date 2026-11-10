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

func (s *Service) retireAsset(w http.ResponseWriter, r *http.Request) error {
	id, e := nonzeroID(r, "assetId")
	if e != nil {
		return e
	}
	revision, e := iam.Revision(r)
	if e != nil {
		return e
	}
	var in contract.CmdbLifecycleTransition
	if iam.Decode(r, &in) != nil || strings.TrimSpace(in.Reason) == "" {
		return iam.Invalid
	}
	if in.ExpectedRevision != nil && int64(*in.ExpectedRevision) != revision {
		return failure(422, "REVISION_ARGUMENT_MISMATCH", "expected_revision must match If-Match")
	}
	auth := func(tx pgx.Tx, _ uuid.UUID) error {
		_, e := s.authorize(r, tx, id, "cmdb.assets.retire")
		if e != nil {
			return e
		}
		return s.writeScope(r, tx, id)
	}
	result, e := s.command(r, "cmdb.asset.retire:"+id.String(), in, auth, func(tx pgx.Tx) (commandResult, error) {
		if e := auth(tx, id); e != nil {
			return commandResult{}, e
		}
		return s.applyRetirement(r, tx, id, revision, in)
	})
	if e != nil {
		return e
	}
	var out contract.CmdbAssetResponse
	if e = json.Unmarshal(result.Body, &out); e != nil {
		return e
	}
	etag(w, int64(out.Data.Revision))
	iam.JSON(w, result.Status, result.Body)
	return nil
}

func (s *Service) applyRetirement(r *http.Request, tx pgx.Tx, id uuid.UUID, revision int64, in contract.CmdbLifecycleTransition) (commandResult, error) {
	ci, e := database.New(tx).CMDBLockCI(r.Context(), database.CMDBLockCIParams{TenantID: *iam.Current(r).TenantID, CiID: id})
	if e != nil {
		return commandResult{}, e
	}
	if ci.Revision != revision {
		return commandResult{}, failure(412, "REVISION_MISMATCH", "Reload this asset before retiring")
	}
	if ci.LifecycleState == "retired" || ci.LifecycleState == "replaced" {
		return commandResult{}, failure(409, "LIFECYCLE_TRANSITION_INVALID", "This asset is already retired or replaced")
	}
	var recorded time.Time
	if e = tx.QueryRow(r.Context(), `SELECT now()`).Scan(&recorded); e != nil {
		return commandResult{}, e
	}
	effective := recorded
	if in.EffectiveAt != nil {
		effective = in.EffectiveAt.UTC().Truncate(time.Microsecond)
	}
	if effective.After(recorded) || effective.Before(ci.CreatedAt.Time) {
		return commandResult{}, failure(422, "INVALID_EFFECTIVE_TIME", "Retirement evidence must be between asset creation and now; future scheduling is not supported")
	}
	_, e = tx.Exec(r.Context(), `INSERT INTO cmdb.asset_retirement(tenant_id,asset_id,aggregate_revision,previous_state,reason,effective_at,actor_id) VALUES($1,$2,$3,$4,$5,$6,$7)`, iam.Current(r).TenantID, id, revision+1, ci.LifecycleState, strings.TrimSpace(in.Reason), effective, iam.Current(r).UserID)
	if e != nil {
		return commandResult{}, e
	}
	_, e = tx.Exec(r.Context(), `UPDATE cmdb.ci SET lifecycle_state='retired',revision=revision+1,updated_at=now() WHERE tenant_id=$1 AND ci_id=$2`, iam.Current(r).TenantID, id)
	if e != nil {
		return commandResult{}, e
	}
	if e = s.change(r, tx, id, revision+1, "AssetRetired", []string{"lifecycle_state"}); e != nil {
		return commandResult{}, e
	}
	a, e := s.asset(r, tx, id)
	if e != nil {
		return commandResult{}, e
	}
	raw, e := json.Marshal(contract.CmdbAssetResponse{Data: a})
	return commandResult{ID: id, Status: 200, Body: raw}, e
}
