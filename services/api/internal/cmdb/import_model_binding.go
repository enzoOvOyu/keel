package cmdb

import (
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"net/http"
)

// Catalog availability is optional enrichment for an approved source import.
// Lock the exact revision until commit so retirement cannot race with binding.
// Identity, category, authorization and relationship failures are not swallowed.
func (s *Service) applyOptionalImportModel(r *http.Request, tx pgx.Tx, asset uuid.UUID, revision int64, in c.CmdbModelBindingCreate, canRead bool) (bool, error) {
	var state string
	err := tx.QueryRow(r.Context(), `SELECT state FROM cmdb.model_revision WHERE model_revision_id=$1 AND (tenant_id IS NULL OR (tenant_id=$2 AND $3)) FOR SHARE`, in.ModelRevisionId, iam.Current(r).TenantID, canRead).Scan(&state)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if state != "published" {
		return false, nil
	}
	_, err = s.applyModelBinding(r, tx, asset, revision, in, canRead)
	return err == nil, err
}
