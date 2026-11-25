package flows

import f "keel/services/api/internal/flowsclient"

func deliveryTestDefinition() f.AutoJobDefinition {
	id := map[string]any{"type": "string", "format": "uuid"}
	text := map[string]any{"type": "string", "minLength": 1}
	number := map[string]any{"type": "number"}
	kinds := map[string]any{"enum": []string{"nccl", "dcgm", "nvlink", "rdma", "hpl", "workload", "storage"}}
	keys := []string{"kind", "planning_revision_id", "actual_revision_id"}
	params := map[string]any{"kind": kinds, "planning_revision_id": id, "actual_revision_id": id}
	result := map[string]any{
		"kind": kinds, "planning_revision_id": id, "actual_revision_id": id,
		"asset_ids": map[string]any{"type": "array", "minItems": 1, "items": id},
		"tool":      text, "tool_version": text, "test_profile": text, "criteria_ref": text, "conditions": text,
		"observed_at": map[string]any{"type": "string", "format": "date-time"}, "samples": map[string]any{"type": "integer", "minimum": 1},
		"metrics": map[string]any{"type": "array", "minItems": 1, "items": map[string]any{"type": "object", "additionalProperties": false,
			"required": []string{"name", "operator", "unit", "threshold", "value"},
			"properties": map[string]any{"name": text, "unit": text, "threshold": number, "value": number,
				"operator": map[string]any{"enum": []string{"gte", "lte", "eq"}}}}},
	}
	return f.AutoJobDefinition{
		TaskKey: "provision.delivery_check.v1", DisplayName: "Delivery field test", Domain: "provision",
		InputSchemaVersion: "provision.delivery-check.input.v1", OutputSchemaVersion: "provision.delivery-check.output.v1",
		RequiredPermissions: []string{"validation.run", "autojobs.execution.launch"},
		TargetTypes:         []string{"server", "management_server", "storage", "storage_appliance", "compute_tray"},
		Capabilities:        f.FlowCapabilities{SupportsCancel: true},
		DocumentationRef:    "contracts/consumption/DELIVERY-VALIDATION-PROPOSAL.md#4-判定与专项实测",
		InputSchema:         map[string]any{"type": "object", "additionalProperties": false, "required": keys, "properties": params},
		OutputSchema: map[string]any{"type": "object", "required": []string{"keel_delivery_test_report"}, "properties": map[string]any{
			"keel_delivery_test_report": map[string]any{"type": "object", "additionalProperties": false,
				"required":   append(keys, "asset_ids", "tool", "tool_version", "test_profile", "criteria_ref", "conditions", "observed_at", "samples", "metrics"),
				"properties": result},
		}},
	}
}
