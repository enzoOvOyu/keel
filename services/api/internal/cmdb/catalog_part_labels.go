package cmdb

import (
	"context"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
)

// ModelRevisionPartLabels resolves exact catalog revisions for engineering exports, including archived releases.
func (s *Service) ModelRevisionPartLabels(ctx context.Context, principal iam.Principal, ids []uuid.UUID) (map[string]string, error) {
	canRead, err := s.tenantCatalogRead(importContext(ctx, &principal))
	if err != nil {
		return nil, err
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT r.model_revision_id::text, m.model_name,
		coalesce(nullif(btrim(r.extensions->>'manufacturer_part_number'), ''), nullif(btrim(r.extensions->>'legacy_opn'), ''), '')
		FROM cmdb.model_revision r JOIN cmdb.product_model m USING (model_id)
		WHERE r.model_revision_id=ANY($1::uuid[]) AND r.state IN ('published', 'deprecated')
		AND (r.tenant_id IS NULL OR (r.tenant_id=$2 AND $3))`, ids, principal.TenantID, canRead)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	labels := make(map[string]string, len(ids))
	for rows.Next() {
		var id, name, part string
		if err := rows.Scan(&id, &name, &part); err != nil {
			return nil, err
		}
		if part != "" && part != name {
			name += " · " + part
		}
		labels[id] = name
	}
	return labels, rows.Err()
}
