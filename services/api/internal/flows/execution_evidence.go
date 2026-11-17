package flows

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"keel/services/api/internal/iam"
)

// ReadExecutionOutputs supplies already validated, persisted evidence to authorized domain consumers.
// It does not refresh Kestra or load execution graphs/logs.
func (s *Service) ReadExecutionOutputs(ctx context.Context, p iam.Principal, ids []uuid.UUID) (map[uuid.UUID]map[string]interface{}, error) {
	if p.ProjectID == nil {
		return nil, iam.Denied
	}
	if e := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, *p.ProjectID, p.DeploymentID, "autojobs.execution.read", false); e != nil {
		return nil, e
	}
	out := map[uuid.UUID]map[string]interface{}{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, e := s.IAM.Pool.Query(ctx, `SELECT keel_execution_id,outputs FROM flows.execution WHERE project_id=$1 AND keel_execution_id=ANY($2) AND result_valid IS TRUE`, *p.ProjectID, ids)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var raw []byte
		if e = rows.Scan(&id, &raw); e != nil {
			return nil, e
		}
		var v map[string]interface{}
		if len(raw) > 0 {
			if e = json.Unmarshal(raw, &v); e != nil {
				return nil, e
			}
			out[id] = v
		}
	}
	return out, rows.Err()
}
