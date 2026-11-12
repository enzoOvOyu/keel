package cmdb

import (
	"context"
	"github.com/google/uuid"
	"keel/services/api/internal/iam"
)

// Context uses the same immutable member set as the gap rules. Templates are
// available inputs, not installed ports or observed hardware.
func (s *Service) TopologyPreparationContexts(ctx context.Context, p iam.Principal, revision uuid.UUID, targets []uuid.UUID) (map[uuid.UUID]map[string]any, error) {
	if _, e := s.ReadRevision(ctx, p, revision); e != nil {
		return nil, e
	}
	rows, e := s.IAM.Pool.Query(ctx, topologyCTE+` SELECT a.ci_id,jsonb_build_object('source_details',av.attributes->'reviewed_import','display_name',a.display_name,'asset_type',a.asset_type,'model_revision_id',a.model_revision_id,'model_u_height',m.u_height,'expected_port_count',(SELECT count(*) FROM cmdb.port_template pt WHERE pt.model_revision_id=a.model_revision_id),'suggested_values',jsonb_strip_nulls(jsonb_build_object('u_height',m.u_height))) FROM assets a JOIN cmdb.asset_version av ON av.tenant_id=a.tenant_id AND av.ci_id=a.ci_id AND av.revision=a.asset_revision LEFT JOIN cmdb.model_revision m ON m.model_revision_id=a.model_revision_id WHERE a.ci_id=ANY($6::uuid[])`, p.TenantID, revision, "planned", uuid.Nil, "", targets)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := map[uuid.UUID]map[string]any{}
	for rows.Next() {
		var id uuid.UUID
		var v map[string]any
		if e = rows.Scan(&id, &v); e != nil {
			return nil, e
		}
		out[id] = v
	}
	return out, rows.Err()
}
