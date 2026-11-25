package flows

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/lifecycle/evidence"
)

// ValidateLifecycleReference checks persisted execution identity without contacting Kestra.
func (s *Service) ValidateLifecycleReference(ctx context.Context, p iam.Principal, kind string, id uuid.UUID) error {
	if p.ProjectID == nil {
		return iam.Denied
	}
	if err := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, *p.ProjectID, p.DeploymentID, "autojobs.execution.read", false); err != nil {
		return err
	}
	var query string
	switch kind {
	case "flows_execution":
		query = `SELECT keel_execution_id FROM flows.execution WHERE project_id=$1 AND deployment_id IS NOT DISTINCT FROM $2::uuid AND keel_execution_id=$3`
	case "flows_script_batch":
		query = `SELECT batch_id FROM flows.script_batch WHERE project_id=$1 AND deployment_id IS NOT DISTINCT FROM $2::uuid AND batch_id=$3`
	default:
		return iam.Invalid
	}
	err := s.IAM.Pool.QueryRow(ctx, query, p.ProjectID, p.DeploymentID, id).Scan(&id)
	if err == pgx.ErrNoRows {
		return iam.Missing
	}
	return err
}

// ReadLifecycleFieldTest reads a typed output from a completed AutoJob. A
// successful execution or arbitrary stdout alone does not supply a test report.
func (s *Service) ReadLifecycleFieldTest(ctx context.Context, p iam.Principal, id uuid.UUID) (out evidence.DeliveryTestExecution, err error) {
	if p.ProjectID == nil {
		return out, iam.Denied
	}
	if err = s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, *p.ProjectID, p.DeploymentID, "autojobs.execution.read", false); err != nil {
		return out, err
	}
	var completed *time.Time
	var rawTargets []byte
	var resultValid bool
	var dryRun bool
	var status, task string
	var params json.RawMessage
	err = s.IAM.Pool.QueryRow(ctx, `SELECT outputs->'keel_delivery_test_report',request->'target_assets',
 started_at,ended_at,coalesce(result_valid,false),coalesce((request->>'dry_run')::boolean,false),status,task_key,request->'parameters' FROM flows.execution
 WHERE project_id=$1 AND deployment_id IS NOT DISTINCT FROM $2::uuid AND keel_execution_id=$3`,
		*p.ProjectID, p.DeploymentID, id).Scan(&out.Report, &rawTargets, &out.StartedAt, &completed, &resultValid, &dryRun, &status, &task, &params)
	if err == pgx.ErrNoRows {
		return out, iam.Missing
	}
	if err != nil {
		return out, err
	}
	if completed == nil || !resultValid || dryRun || (status != "success" && status != "warning") ||
		len(out.Report) == 0 || string(out.Report) == "null" {
		return out, &iam.Failure{Status: 422, Code: "FIELD_TEST_REPORT_UNAVAILABLE", Message: "This execution has no completed, schema-validated delivery test result."}
	}
	if err = json.Unmarshal(rawTargets, &out.AssetIDs); err != nil {
		return out, err
	}
	if task == "provision.delivery_check.v1" {
		type contextRef struct {
			Kind     string    `json:"kind"`
			Planning uuid.UUID `json:"planning_revision_id"`
			Actual   uuid.UUID `json:"actual_revision_id"`
		}
		var requested, reported contextRef
		if json.Unmarshal(params, &requested) != nil || json.Unmarshal(out.Report, &reported) != nil || requested != reported {
			return out, &iam.Failure{Status: 422, Code: "FIELD_TEST_REPORT_SCOPE_MISMATCH", Message: "The result does not identify the dispatched test and revisions."}
		}
	}
	out.CompletedAt = *completed
	return out, nil
}
