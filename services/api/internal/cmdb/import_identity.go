package cmdb

import (
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ports"
)

// A reviewed BOM can propose an identity, never verify observed hardware.
// Use the canonical external_ref and its manufacturer/category exclusions;
// the observed Identity Reconciliation workflow retains promotion authority.
func (s *Service) applyImportIdentity(r *http.Request, tx pgx.Tx, evidence ports.ImportEvidence, id uuid.UUID, key c.CmdbIdentityKey) (int64, error) {
	if evidence.DecisionID == uuid.Nil || len(evidence.EvidenceIDs) == 0 {
		return 0, iam.Invalid
	}
	key.Provider = "kickoff"
	key, e := NormalizeIdentity(key)
	if e != nil {
		return 0, e
	}
	if key.IdentifierType != "serial_number" || key.ManufacturerId == nil || key.ScopeCiId != nil || key.Generation != nil || key.ParentExternalRefId != nil || key.ProviderInstance != nil {
		return 0, iam.Invalid
	}
	tenant := iam.Current(r).TenantID
	var kind string
	var revision int64
	var manufacturer *uuid.UUID
	if e = tx.QueryRow(r.Context(), `SELECT a.asset_type,c.revision,(SELECT pm.manufacturer_id FROM cmdb.model_binding_period b JOIN cmdb.model_revision mr USING(model_revision_id) JOIN cmdb.product_model pm USING(model_id) WHERE b.tenant_id=a.tenant_id AND b.asset_id=a.ci_id AND b.recorded_to IS NULL AND tstzrange(b.valid_from,b.valid_to,'[)') @> now()) FROM cmdb.asset a JOIN cmdb.ci c USING(tenant_id,ci_id) WHERE a.tenant_id=$1 AND a.ci_id=$2 FOR UPDATE OF c`, tenant, id).Scan(&kind, &revision, &manufacturer); e != nil {
		return 0, e
	}
	if kind != key.EntityFamily || manufacturer != nil && *manufacturer != *key.ManufacturerId {
		return 0, failure(409, "IDENTITY_CATEGORY_CONFLICT", "Serial manufacturer/category must match the asset and model")
	}
	if _, e = tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, tenant.String()+key.ManufacturerId.String()+kind+key.IdentifierValue); e != nil {
		return 0, e
	}
	var conflict, duplicate bool
	if e = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM cmdb.external_ref WHERE tenant_id=$1 AND identifier_type='serial_number' AND recorded_to IS NULL AND valid_to IS NULL AND ((ci_id=$2 AND (normalized_value<>$3 OR manufacturer_id IS DISTINCT FROM $4)) OR(ci_id<>$2 AND manufacturer_id=$4 AND entity_family=$5 AND normalized_value=$3))),EXISTS(SELECT 1 FROM cmdb.external_ref WHERE tenant_id=$1 AND ci_id=$2 AND identifier_type='serial_number' AND normalized_value=$3 AND manufacturer_id=$4 AND recorded_to IS NULL AND valid_to IS NULL)`, tenant, id, key.IdentifierValue, key.ManufacturerId, kind).Scan(&conflict, &duplicate); e != nil {
		return 0, e
	}
	if conflict {
		return 0, failure(409, "SERIAL_IDENTITY_CONFLICT", "Existing serial identity requires explicit reconciliation; imports cannot overwrite or merge it")
	}
	if duplicate {
		return revision, nil
	}
	now := time.Now().UTC()
	if _, e = tx.Exec(r.Context(), `INSERT INTO cmdb.external_ref(external_ref_id,tenant_id,ci_id,provider,entity_family,identifier_type,normalized_value,raw_value,valid_from,first_seen_at,last_seen_at,evidence_ref,source_revision,verification_state,match_method,manufacturer_id) VALUES($1,$2,$3,'kickoff',$4,'serial_number',$5,$5,$6,$6,$6,$7,$8,'candidate','manual',$9)`, uuid.New(), tenant, id, kind, key.IdentifierValue, now, evidence.EvidenceIDs[0], evidence.SourceRevisionID.String(), key.ManufacturerId); e != nil {
		return 0, e
	}
	if _, e = tx.Exec(r.Context(), `UPDATE cmdb.ci SET revision=revision+1,updated_at=$3 WHERE tenant_id=$1 AND ci_id=$2`, tenant, id, now); e != nil {
		return 0, e
	}
	if e = s.change(r, tx, id, revision+1, "AssetIdentityProposed", []string{"identity.external_ref"}); e != nil {
		return 0, e
	}
	return revision + 1, nil
}
