package cmdb

import (
	"context"
	"github.com/google/uuid"
	"keel/services/api/internal/iam"
)

// ValidateExecutionTargets is the CMDB-owned batch authorization boundary for infrastructure jobs.
func (s *Service) ValidateExecutionTargets(ctx context.Context, p iam.Principal, project uuid.UUID, dep *uuid.UUID, ids []uuid.UUID, types []string) error {
	if e := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, project, dep, "cmdb.assets.read", false); e != nil {
		return e
	}
	var n int
	e := s.IAM.Pool.QueryRow(ctx, `SELECT count(DISTINCT a.ci_id) FROM cmdb.project_ci_assignment a JOIN cmdb.asset x USING(tenant_id,ci_id) WHERE a.tenant_id=$1 AND a.project_id=$2 AND ($3::uuid IS NULL OR a.deployment_id=$3) AND a.ci_id=ANY($4::uuid[]) AND a.recorded_to IS NULL AND tstzrange(a.valid_from,a.valid_to,'[)') @> now() AND (cardinality($5::text[])=0 OR x.asset_type=ANY($5::text[]))`, p.TenantID, project, dep, ids, types).Scan(&n)
	if e != nil {
		return e
	}
	unique := map[uuid.UUID]bool{}
	for _, id := range ids {
		unique[id] = true
	}
	if n != len(unique) {
		return iam.Denied
	}
	return nil
}
