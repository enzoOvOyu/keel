package cmdb

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
)

// Read exact published templates once per distinct revision, not once per imported device.
func (s *Service) ImportModelTemplates(ctx context.Context, p iam.Principal, ids []uuid.UUID) (map[uuid.UUID]c.CmdbModelRevision, error) {
	r := importContext(ctx, &p)
	canRead, e := s.tenantCatalogRead(r)
	if e != nil {
		return nil, e
	}
	rows, e := s.IAM.Pool.Query(ctx, `SELECT `+revisionJSON+` FROM cmdb.model_revision m WHERE m.model_revision_id=ANY($1::uuid[]) AND m.state='published' AND (m.tenant_id IS NULL OR(m.tenant_id=$2 AND $3))`, ids, p.TenantID, canRead)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := map[uuid.UUID]c.CmdbModelRevision{}
	for rows.Next() {
		var raw []byte
		var model c.CmdbModelRevision
		if e = rows.Scan(&raw); e != nil {
			return nil, e
		}
		if e = json.Unmarshal(raw, &model); e != nil {
			return nil, e
		}
		out[model.ModelRevisionId] = model
	}
	return out, rows.Err()
}
