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

// PlanningCatalog reads authorized latest published cable variants once per plan.
// It is a CMDB-owned read adapter, not a parallel HTTP/model catalog.
func (s *Service) PlanningCatalog(ctx context.Context, p iam.Principal) ([]c.CmdbModelRevision, error) {
	r := importContext(ctx, &p)
	canRead, e := s.tenantCatalogRead(r)
	if e != nil {
		return nil, e
	}
	rows, e := s.IAM.Pool.Query(ctx, `SELECT `+revisionJSON+` FROM cmdb.model_revision m WHERE m.model_revision_id IN (SELECT DISTINCT ON (variant_id) model_revision_id FROM cmdb.model_revision WHERE state='published' AND (tenant_id IS NULL OR (tenant_id=$1 AND $2)) AND model_id IN(SELECT model_id FROM cmdb.product_model WHERE model_type IN('cable','optic','switch')) ORDER BY variant_id,created_at DESC,model_revision_id DESC)`, p.TenantID, canRead)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []c.CmdbModelRevision{}
	for rows.Next() {
		var raw []byte
		var v c.CmdbModelRevision
		if e = rows.Scan(&raw); e != nil {
			return nil, e
		}
		if e = json.Unmarshal(raw, &v); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// ImportModelTypes exposes the authoritative classification without adding fields
// to a Revision DTO or relying on legacy extension metadata.
func (s *Service) ImportModelTypes(ctx context.Context, p iam.Principal, ids []uuid.UUID) (map[uuid.UUID]c.CmdbModelType, error) {
	canRead, err := s.tenantCatalogRead(importContext(ctx, &p))
	if err != nil {
		return nil, err
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT r.model_revision_id,m.model_type FROM cmdb.model_revision r JOIN cmdb.product_model m USING(model_id) WHERE r.model_revision_id=ANY($1::uuid[]) AND (r.tenant_id IS NULL OR (r.tenant_id=$2 AND $3))`, ids, p.TenantID, canRead)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[uuid.UUID]c.CmdbModelType{}
	for rows.Next() {
		var id uuid.UUID
		var kind c.CmdbModelType
		if err := rows.Scan(&id, &kind); err != nil {
			return nil, err
		}
		result[id] = kind
	}
	return result, rows.Err()
}
