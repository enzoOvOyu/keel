package cmdb

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ports"
)

// ImportMaterialModels pins uniquely identified catalogue variants. Source
// procurement lengths remain valid even when the exact commercial SKU is absent.
func (s *Service) ImportMaterialModels(ctx context.Context, p iam.Principal, project uuid.UUID, deployment *uuid.UUID, specifications []ports.ImportMaterialSpec) (map[ports.ImportMaterialSpec]uuid.UUID, error) {
	if err := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, project, deployment, "cmdb.assets.read", false); err != nil {
		return nil, err
	}
	catalogRead, err := s.tenantCatalogRead(importContext(ctx, &p))
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(specifications)
	if err != nil {
		return nil, err
	}
	rows, err := s.IAM.Pool.Query(ctx, `
WITH catalogue AS MATERIALIZED (
 SELECT DISTINCT ON (r.variant_id) r.model_revision_id,m.model_type,
 lower(m.model_name) name, lower(coalesce(r.extensions->>'legacy_opn','')) opn,
 lower(coalesce(r.extensions->>'manufacturer_part_number','')) part,
 CASE WHEN jsonb_typeof(r.extensions->'length_m')='number' THEN (r.extensions->>'length_m')::numeric*1000 END length_mm
 FROM cmdb.model_revision r JOIN cmdb.product_model m USING(model_id)
 WHERE r.state='published' AND m.model_type IN ('cable','optic') AND (r.tenant_id IS NULL OR (r.tenant_id=$2 AND $3))
 ORDER BY r.variant_id,r.published_at DESC,r.created_at DESC,r.model_revision_id
)
SELECT i.kind,i.model,i.length_mm,c.model_revision_id
FROM jsonb_to_recordset($1::jsonb) i(kind text,model text,length_mm numeric)
JOIN catalogue c ON c.model_type=i.kind AND (
 lower(i.model) IN (c.name,c.opn,c.part)
 OR (i.kind='cable' AND i.length_mm>0 AND c.opn ~ '-n[0-9]+$' AND lower(i.model)=regexp_replace(c.opn,'-n[0-9]+$',''))
) AND (i.kind<>'cable' OR i.length_mm=0 OR c.length_mm=i.length_mm)`, raw, p.TenantID, catalogRead)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[ports.ImportMaterialSpec]uuid.UUID{}
	ambiguous := map[ports.ImportMaterialSpec]bool{}
	for rows.Next() {
		var spec ports.ImportMaterialSpec
		var id uuid.UUID
		if err = rows.Scan(&spec.Kind, &spec.Model, &spec.LengthMM, &id); err != nil {
			return nil, err
		}
		if old := out[spec]; old != uuid.Nil && old != id {
			ambiguous[spec] = true
		}
		out[spec] = id
	}
	for spec := range ambiguous {
		delete(out, spec)
	}
	return out, rows.Err()
}
