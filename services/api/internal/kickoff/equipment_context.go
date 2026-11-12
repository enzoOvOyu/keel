package kickoff

import (
	"context"
	"keel/services/api/internal/kickoff/skill"
)

// Import-scoped hints are immutable for that run. They narrow knowledge retrieval,
// never identify a physical server or override explicit workbook evidence.
func (s *Service) equipmentContext(ctx context.Context, in *skill.Input) error {
	if err := s.IAM.Pool.QueryRow(ctx, `SELECT equipment_profiles FROM kickoff.import_job WHERE import_id=$1 AND tenant_id=$2 AND project_id=$3`, in.ImportID, in.TenantID, in.ProjectID).Scan(&in.EquipmentProfiles); err != nil {
		return err
	}
	if in.Context == nil {
		in.Context = map[string]any{}
	}
	in.Context["equipment_profiles"] = in.EquipmentProfiles
	in.Context["equipment_profile_authority"] = "optional project hints; explicit source evidence wins; GPU family is not an OEM system model"
	return nil
}
