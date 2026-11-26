package provision

import (
	"context"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
)

// TopologyInstallSoftware returns the accepted software observations frozen by one
// completed installation delivery. CMDB resolves the facts in the exact revision.
func (s *Service) TopologyInstallSoftware(ctx context.Context, p iam.Principal, delivery, asset uuid.UUID) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := s.IAM.Pool.QueryRow(ctx, `SELECT ARRAY(SELECT jsonb_array_elements_text(target->'software_ids')::uuid)`+deliveryJoins+`
	CROSS JOIN LATERAL jsonb_array_elements(d.evidence) target
	WHERE `+scopedManifest+` AND d.delivery_id=$4 AND d.delivered_at IS NOT NULL
	  AND $5=ANY(d.asset_ids) AND (target->>'asset_id')::uuid=$5`,
		p.TenantID, p.ProjectID, p.DeploymentID, delivery, asset).Scan(&ids)
	return ids, visibleRowError(err)
}
