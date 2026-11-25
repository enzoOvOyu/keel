package provision

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"keel/services/api/internal/iam"
	"keel/services/api/internal/lifecycle/evidence"
)

// ReadLifecycleFacilityOOB copies the latest successfully verified hardware
// snapshot. It exposes observations, not credentials, endpoints, or live calls.
func (s *Service) ReadLifecycleFacilityOOB(ctx context.Context, p iam.Principal, assets []uuid.UUID) ([]evidence.FacilityMeasurement, error) {
	if len(assets) == 0 {
		return nil, nil
	}
	if p.ProjectID == nil || p.TenantID == nil {
		return nil, iam.Invalid
	}
	if err := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, *p.ProjectID, p.DeploymentID, "provision.oob.read", false); err != nil {
		return nil, err
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT b.binding_id,b.asset_id,b.observed_at,coalesce(b.discovered#>>'{System,power_state}','')
 FROM provision.oob_binding b
 WHERE b.tenant_id=$1 AND b.project_id=$2 AND b.deployment_id IS NOT DISTINCT FROM $3
 AND b.asset_id=ANY($4::uuid[]) AND b.ended_at IS NULL AND b.discovered IS NOT NULL
 AND b.observed_at IS NOT NULL AND b.identity_recorded_at IS NOT NULL AND b.access_state='reachable' AND NOT b.simulation
 ORDER BY b.asset_id`, p.TenantID, p.ProjectID, p.DeploymentID, assets)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []evidence.FacilityMeasurement
	for rows.Next() {
		var id, asset uuid.UUID
		var at time.Time
		var power string
		if err := rows.Scan(&id, &asset, &at, &power); err != nil {
			return nil, err
		}
		out = append(out, evidence.FacilityMeasurement{AssetID: asset, Metric: "bmc_reachable", Unit: "count", Value: 1, ObservedAt: at,
			Reference: "keel://provision/oob/devices/" + asset.String() + "/" + id.String()})
		switch strings.ToLower(power) {
		case "on", "off":
			var value float64
			if strings.EqualFold(power, "on") {
				value = 1
			}
			out = append(out, evidence.FacilityMeasurement{AssetID: asset, Metric: "device_power_on", Unit: "count", Value: value, ObservedAt: at,
				Reference: "keel://provision/oob/devices/" + asset.String() + "/" + id.String()})
		}
	}
	return out, rows.Err()
}
