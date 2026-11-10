package cmdb

import (
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
)

// 资产外部标识沿用 Observation → Candidate → Human Decision；确认别名不创建或合并 CI。
func (s *Service) materializeAssetIdentity(r *http.Request, tx pgx.Tx, observation uuid.UUID, v inventoryReview, in contract.CmdbIdentityConflictDecision) (uuid.UUID, error) {
	id := v.Item.CiId
	tenant := *iam.Current(r).TenantID
	invalid := func(code, msg string) (uuid.UUID, error) { return uuid.Nil, failure(409, code, msg) }
	if in.Decision != "same_ci" || in.TargetCiId == nil || *in.TargetCiId != id {
		return invalid("ASSET_IDENTITY_TARGET_REQUIRED", "Confirm the existing asset; device alias enrichment cannot create or merge assets")
	}
	key, e := NormalizeIdentity(*v.AssetIdentity)
	if e != nil {
		return uuid.Nil, e
	}
	if !slices.Contains([]string{"serial_number", "service_tag", "asset_tag", "hostname", "redfish_id", "external_id"}, string(key.IdentifierType)) {
		return invalid("ASSET_IDENTIFIER_TYPE_REQUIRED", "GPU, interface and runtime identifiers belong to their typed CI services")
	}
	if v.Item.FactState != "observed" || v.Item.ObservedAt.After(time.Now().UTC()) {
		return invalid("OBSERVED_IDENTITY_REQUIRED", "Identity confirmation requires an observed, non-future source assertion")
	}
	if e = s.observationCIInScope(r, tx, contract.CmdbObservationBulkCreate{ProjectId: v.Project, DeploymentId: v.Deployment}, id); e != nil {
		return uuid.Nil, e
	}
	if e = s.writeScope(r, tx, id); e != nil {
		return uuid.Nil, e
	}
	var enabled bool
	if e = tx.QueryRow(r.Context(), `SELECT p.enabled FROM cmdb.fact_observation o JOIN cmdb.observation_batch b USING(batch_id) JOIN cmdb.observation_producer p USING(producer_id) WHERE o.observation_id=$1 FOR SHARE OF p`, observation).Scan(&enabled); e != nil {
		return uuid.Nil, e
	}
	if !enabled {
		return invalid("OBSERVATION_PRODUCER_DISABLED", "Source registration has been disabled")
	}
	ci, e := database.New(tx).CMDBLockCI(r.Context(), database.CMDBLockCIParams{TenantID: tenant, CiID: id})
	if e != nil {
		return uuid.Nil, e
	}
	var kind string
	if e = tx.QueryRow(r.Context(), `SELECT asset_type FROM cmdb.asset WHERE tenant_id=$1 AND ci_id=$2`, tenant, id).Scan(&kind); e != nil {
		return uuid.Nil, e
	}
	if key.EntityFamily != kind {
		return invalid("IDENTITY_CATEGORY_MISMATCH", "Use the asset's device category as identity entity family")
	}
	serial := key.IdentifierType == "serial_number" || key.IdentifierType == "service_tag"
	if serial && (key.ManufacturerId == nil || *key.ManufacturerId == uuid.Nil || key.ScopeCiId != nil || key.Generation != nil || key.ParentExternalRefId != nil) {
		return invalid("MANUFACTURER_SCOPE_REQUIRED", "Device serial identity requires manufacturer and device category, without runtime scope")
	}
	if !serial && key.ManufacturerId != nil {
		return invalid("MANUFACTURER_SCOPE_NOT_APPLICABLE", "Manufacturer scope applies to device serial and service tags")
	}
	if serial {
		var exists bool
		if e = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM cmdb.manufacturer WHERE manufacturer_id=$1)`, key.ManufacturerId).Scan(&exists); e != nil {
			return uuid.Nil, e
		}
		if !exists {
			return invalid("MANUFACTURER_NOT_FOUND", "Use an existing manufacturer")
		}
	}
	matches, e := inventoryMatches(r, tx, tenant, []contract.CmdbIdentityKey{key}, v.Item.ObservedAt)
	if e != nil {
		return uuid.Nil, e
	}
	for _, match := range matches {
		if match != id {
			return invalid("IDENTITY_ALREADY_ASSIGNED", "This scoped identity belongs to another CI; automatic merge is forbidden")
		}
	}
	var known time.Time
	if e = tx.QueryRow(r.Context(), `SELECT clock_timestamp()`).Scan(&known); e != nil {
		return uuid.Nil, e
	}
	if serial {
		var cannotCorrect bool
		if e = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM cmdb.external_ref WHERE tenant_id=$1 AND ci_id=$2 AND identifier_type=$3 AND recorded_to IS NULL AND valid_to IS NULL AND (normalized_value<>$4 OR manufacturer_id IS DISTINCT FROM $5) AND valid_from >= $6)`, tenant, id, key.IdentifierType, key.IdentifierValue, key.ManufacturerId, v.Item.ObservedAt).Scan(&cannotCorrect); e != nil {
			return uuid.Nil, e
		}
		if cannotCorrect {
			return invalid("IDENTITY_VALIDITY_CONFLICT", "Identity correction requires a later effective time")
		}
		_, e = tx.Exec(r.Context(), `WITH old AS(UPDATE cmdb.external_ref SET recorded_to=$7 WHERE tenant_id=$1 AND ci_id=$2 AND identifier_type=$3 AND recorded_to IS NULL AND valid_to IS NULL AND (normalized_value<>$4 OR manufacturer_id IS DISTINCT FROM $5) RETURNING *)
 INSERT INTO cmdb.external_ref(external_ref_id,tenant_id,ci_id,provider,provider_instance,entity_family,identifier_type,normalized_value,raw_value,scope_ci_id,generation,parent_external_ref_id,valid_from,valid_to,recorded_from,first_seen_at,last_seen_at,evidence_ref,source_revision,verification_state,match_method,manufacturer_id)
 SELECT gen_random_uuid(),tenant_id,ci_id,provider,provider_instance,entity_family,identifier_type,normalized_value,raw_value,scope_ci_id,generation,parent_external_ref_id,valid_from,$6,$7,first_seen_at,last_seen_at,evidence_ref,source_revision,verification_state,match_method,manufacturer_id FROM old`, tenant, id, key.IdentifierType, key.IdentifierValue, key.ManufacturerId, v.Item.ObservedAt, known)
		if e != nil {
			return uuid.Nil, e
		}
	}
	// 同来源的相同有效别名保留原证据，新的确认仍进入 decision/event；不制造重复别名。
	var duplicate bool
	e = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM cmdb.external_ref WHERE tenant_id=$1 AND ci_id=$2 AND provider=$3 AND provider_instance IS NOT DISTINCT FROM $4 AND entity_family=$5 AND identifier_type=$6 AND normalized_value=$7 AND scope_ci_id IS NOT DISTINCT FROM $8 AND generation IS NOT DISTINCT FROM $9 AND parent_external_ref_id IS NOT DISTINCT FROM $10 AND manufacturer_id IS NOT DISTINCT FROM $11 AND recorded_to IS NULL AND tstzrange(valid_from,valid_to,'[)') @> $12::timestamptz)`, tenant, id, key.Provider, key.ProviderInstance, key.EntityFamily, key.IdentifierType, key.IdentifierValue, key.ScopeCiId, key.Generation, key.ParentExternalRefId, key.ManufacturerId, v.Item.ObservedAt).Scan(&duplicate)
	if e != nil {
		return uuid.Nil, e
	}
	if !duplicate {
		_, e = tx.Exec(r.Context(), `INSERT INTO cmdb.external_ref(external_ref_id,tenant_id,ci_id,provider,provider_instance,entity_family,identifier_type,normalized_value,raw_value,scope_ci_id,generation,parent_external_ref_id,valid_from,recorded_from,first_seen_at,last_seen_at,evidence_ref,source_revision,verification_state,match_method,manufacturer_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$8,$9,$10,$11,$12,$13,$12,$12,$14,$15,'verified','manual',$16)`, uuid.New(), tenant, id, key.Provider, key.ProviderInstance, key.EntityFamily, key.IdentifierType, key.IdentifierValue, key.ScopeCiId, key.Generation, key.ParentExternalRefId, v.Item.ObservedAt, known, observation, v.Provenance.SourceRevisionId, key.ManufacturerId)
		if e != nil {
			return uuid.Nil, e
		}
	}
	if _, e = tx.Exec(r.Context(), `UPDATE cmdb.ci SET revision=revision+1,updated_at=$3 WHERE tenant_id=$1 AND ci_id=$2`, tenant, id, known); e != nil {
		return uuid.Nil, e
	}
	if e = s.change(r, tx, id, ci.Revision+1, "AssetIdentityReconciled", []string{"identity.external_ref"}); e != nil {
		return uuid.Nil, e
	}
	return id, nil
}
