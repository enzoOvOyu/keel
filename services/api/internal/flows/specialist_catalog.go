package flows

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	f "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
)

const specialistTaskKey = "validation.specialist.v1"
const specialistResultKey = "keel_specialist_result"

func specialistTaskDefinition() f.AutoJobDefinition {
	id := map[string]any{"type": "string", "format": "uuid"}
	text := map[string]any{"type": "string", "minLength": 1, "maxLength": 2000}
	number := map[string]any{"type": "number"}
	count := map[string]any{"type": "integer", "minimum": 0}
	moment := map[string]any{"type": "string", "format": "date-time"}
	hex := map[string]any{"type": "string", "pattern": "^[0-9a-f]{64}$"}
	kinds := map[string]any{"enum": []string{"nccl", "nvbandwidth", "rdma", "dcgm", "hpl", "hpl_mxp", "fio", "workload"}}
	schema := func(required []string, properties map[string]any) map[string]any {
		return map[string]any{"type": "object", "additionalProperties": false, "required": required, "properties": properties}
	}
	array := func(value any, limit int) map[string]any {
		return map[string]any{"type": "array", "maxItems": limit, "items": value}
	}
	contextNames := []string{"kind", "protocol_revision_id", "parameter_digest", "planning_revision_id", "actual_revision_id"}
	contextFields := func() map[string]any {
		return map[string]any{"kind": kinds, "protocol_revision_id": id, "parameter_digest": hex, "planning_revision_id": id, "actual_revision_id": id}
	}
	in := contextFields()
	in["configuration"] = map[string]any{"type": "object"}
	out := contextFields()
	out["target_ids"] = array(id, 1000)
	out["tool"], out["tool_version"] = text, text
	out["execution_state"] = map[string]any{"enum": []string{"completed", "failed", "cancelled", "timed_out", "incomplete"}}
	out["observed_at"], out["elapsed_seconds"] = moment, number
	out["ranks"] = array(schema([]string{"rank", "asset_id", "gpu_uuid"}, map[string]any{
		"rank": count, "asset_id": id, "gpu_uuid": text, "pci_bdf": text, "nic_id": id,
	}), 32768)
	out["measurements"] = array(schema([]string{"metric", "unit", "value"}, map[string]any{
		"metric": text, "unit": text, "value": number, "collective": text, "size_bytes": count,
		"mode": text, "timestamp": moment, "asset_id": id, "peer_id": id, "gpu_uuid": text, "peer_gpu_uuid": text,
	}), 200000)
	out["events"] = array(schema([]string{"timestamp", "kind", "message"}, map[string]any{
		"timestamp": moment, "kind": text, "message": text, "asset_id": id,
	}), 20000)
	out["artifact_sha256"] = hex
	return f.AutoJobDefinition{
		TaskKey: specialistTaskKey, DisplayName: "Engineering qualification test", Domain: "provision",
		InputSchemaVersion: "validation.specialist.input.v1", OutputSchemaVersion: "validation.specialist.output.v1",
		RequiredPermissions: []string{"validation.run", "autojobs.execution.launch"},
		TargetTypes:         []string{"server", "management_server", "storage", "storage_appliance", "compute_tray", "switch", "router"},
		Capabilities:        f.FlowCapabilities{SupportsCancel: true},
		DocumentationRef:    "contracts/consumption/LIFECYCLE-COMPARISON-CONTRACT.md",
		InputSchema:         schema(append(slices.Clone(contextNames), "configuration"), in),
		OutputSchema: map[string]any{"type": "object", "required": []string{specialistResultKey}, "properties": map[string]any{
			specialistResultKey:        schema(append(contextNames, "target_ids", "tool", "tool_version", "execution_state", "observed_at", "elapsed_seconds", "measurements"), out),
			"keel_specialist_artifact": text,
		}},
	}
}

func (s *Service) ReadLifecycleProfessionalResult(ctx context.Context, p iam.Principal, id uuid.UUID) (json.RawMessage, error) {
	if p.ProjectID == nil {
		return nil, iam.Denied
	}
	if err := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, *p.ProjectID, p.DeploymentID, "autojobs.execution.read", false); err != nil {
		return nil, err
	}
	var task string
	if err := s.IAM.Pool.QueryRow(ctx, `SELECT task_key FROM flows.execution
WHERE keel_execution_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid`,
		id, p.ProjectID, p.DeploymentID).Scan(&task); err != nil {
		if err == pgx.ErrNoRows {
			return nil, iam.Missing
		}
		return nil, err
	}
	if task != specialistTaskKey {
		return nil, iam.Missing
	}
	ex, err := s.readExecution(ctx, *p.ProjectID, id, true)
	if err != nil {
		return nil, err
	}
	// 执行器负责完整收集命令输出。测量失败由结果状态描述，仍可提供有效报告。
	if ex.EndedAt == nil || ex.ResultValid == nil || !*ex.ResultValid || ex.Outputs == nil ||
		(ex.Request.DryRun != nil && *ex.Request.DryRun) {
		return nil, &iam.Failure{Status: 409, Code: "VALIDATION_SPECIALIST_RESULT_UNAVAILABLE", Message: "The execution does not have a qualified specialist result."}
	}
	raw, err := json.Marshal((*ex.Outputs)[specialistResultKey])
	if err != nil {
		return nil, err
	}
	type specialistContext struct {
		Kind             string    `json:"kind"`
		ProtocolRevision uuid.UUID `json:"protocol_revision_id"`
		PlanningRevision uuid.UUID `json:"planning_revision_id"`
		ActualRevision   uuid.UUID `json:"actual_revision_id"`
		ParameterDigest  string    `json:"parameter_digest"`
	}
	var report struct {
		specialistContext
		Targets    []uuid.UUID `json:"target_ids"`
		ObservedAt time.Time   `json:"observed_at"`
	}
	submitted, err := json.Marshal(ex.Request.Parameters)
	if err != nil {
		return nil, err
	}
	var requested specialistContext
	if json.Unmarshal(submitted, &requested) != nil || json.Unmarshal(raw, &report) != nil ||
		requested != report.specialistContext || len(report.Targets) == 0 ||
		!sameSpecialistTargets(report.Targets, ex.Request.TargetAssets) || report.ObservedAt.IsZero() ||
		(ex.StartedAt != nil && report.ObservedAt.Before(*ex.StartedAt)) || report.ObservedAt.After(*ex.EndedAt) {
		return nil, &iam.Failure{Status: 422, Code: "VALIDATION_SPECIALIST_RESULT_SCOPE_MISMATCH", Message: "The test report differs from the frozen protocol, actual scope, or execution window."}
	}
	if artifact, ok := (*ex.Outputs)["keel_specialist_artifact"].(string); ok &&
		strings.HasPrefix(artifact, "kestra:///") && ex.KestraExecutionId != nil {
		var document map[string]json.RawMessage
		if err = json.Unmarshal(raw, &document); err != nil {
			return nil, err
		}
		document["artifact_ref"], _ = json.Marshal(wbRef(*p.ProjectID, "execution", *ex.KestraExecutionId, artifact))
		return json.Marshal(document)
	}
	return raw, nil
}

func sameSpecialistTargets(left, right []uuid.UUID) bool {
	if len(left) != len(right) {
		return false
	}
	sortIDs := func(ids []uuid.UUID) []uuid.UUID {
		copied := slices.Clone(ids)
		slices.SortFunc(copied, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
		return copied
	}
	return slices.Equal(sortIDs(left), sortIDs(right))
}
