package cmdb

import (
	"context"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
)

type PlanningBOMModel struct {
	LengthM                    float32
	Revision, Model            uuid.UUID
	Type, Label, Platform, Key string
}

// Resolve the complete set of BOM names in one authorized catalog read.
func (s *Service) PlanningBOMModels(ctx context.Context, actor iam.Principal, names []string) ([]PlanningBOMModel, error) {
	tenantRead, err := s.tenantCatalogRead(importContext(ctx, &actor))
	if err != nil {
		return nil, err
	}
	rows, err := s.IAM.Pool.Query(ctx, `WITH requested AS (
 SELECT raw, regexp_replace(regexp_replace(lower(btrim(raw)), ' (· ra-11859 reference server|ncp reference server)$', ''), '[[:space:]]+', '', 'g') AS token
 FROM unnest($3::text[]) raw WHERE btrim(raw)<>''
 ), published AS (
 SELECT DISTINCT ON (r.variant_id) r.model_revision_id,r.model_id,m.model_type,m.model_name,v.name AS variant_name,v.configuration_key,
 r.extensions,coalesce(i.compute_platform,'') AS platform,r.revision_label
 , CASE WHEN starts_with(lower(m.model_name),lower(maker.name)||' ')
    THEN substr(m.model_name,char_length(maker.name)+2) ELSE m.model_name END AS short_name
 FROM cmdb.model_revision r JOIN cmdb.product_model m USING(model_id) JOIN cmdb.model_variant v USING(variant_id)
 JOIN cmdb.manufacturer maker USING(manufacturer_id) LEFT JOIN cmdb.infrastructure_profile i USING(model_revision_id)
 WHERE r.state='published' AND (r.tenant_id IS NULL OR (r.tenant_id=$1 AND $2))
 ORDER BY r.variant_id,r.published_at DESC,r.model_revision_id DESC
 )
 SELECT DISTINCT p.model_revision_id,p.model_id,p.model_type,concat_ws(' · ',p.model_name,p.variant_name,p.revision_label),p.platform,requested.raw,CASE WHEN jsonb_typeof(p.extensions->'length_m')='number' THEN (p.extensions->>'length_m')::real ELSE 0 END
 FROM published p
 CROSS JOIN LATERAL (SELECT lower(btrim(x)) AS key FROM unnest(ARRAY[p.model_revision_id::text,p.model_name,
 p.short_name,regexp_replace(p.short_name,' system$','','i'),p.variant_name,p.revision_label,
 p.extensions->>'manufacturer_part_number',p.extensions->>'legacy_opn',p.configuration_key]) x) keys
 JOIN requested ON requested.token=regexp_replace(keys.key,'[[:space:]]+','','g')`, actor.TenantID, tenantRead, names)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PlanningBOMModel{}
	for rows.Next() {
		var model PlanningBOMModel
		if err := rows.Scan(&model.Revision, &model.Model, &model.Type, &model.Label, &model.Platform, &model.Key, &model.LengthM); err != nil {
			return nil, err
		}
		out = append(out, model)
	}
	return out, rows.Err()
}
