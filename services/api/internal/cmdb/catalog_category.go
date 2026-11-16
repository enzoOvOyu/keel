package cmdb

import (
	contract "keel/services/api/internal/cmdbclient"
	"strings"
)

// Model type is the shared catalog classification used by all consumers.
// Infrastructure has its own existing profile vocabulary; interconnect-specific
// facts remain validated by their governed extension schema.
func modelInfrastructureCategory(kind contract.CmdbModelType) string {
	switch kind {
	case "storage", "cable", "optic", "adapter", "power_shelf", "patch_panel", "cpu", "memory", "nic", "hca", "dpu", "nvswitch", "pcie_switch", "drive", "storage_controller", "psu", "fan", "board", "tray_module":
		return "other"
	default:
		return string(kind)
	}
}
func modelEntityScope(resource contract.CmdbModelType) string {
	switch resource {
	case "server":
		return "server_system"
	case "switch":
		return "switch_system"
	case "gpu":
		return "gpu_component"
	default:
		return string(resource)
	}
}
func valueOrEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
func validateVariantCategory(resource contract.CmdbModelType, in contract.CmdbModelVariantCreate) error {
	if strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.EntityScope) == "" || (in.FormFactor != nil && strings.TrimSpace(*in.FormFactor) == "") {
		return failure(422, "MODEL_CONFIGURATION_INVALID", "Configuration name and applicability must be non-empty")
	}
	if resource != "other" && strings.TrimSpace(in.EntityScope) != modelEntityScope(resource) {
		return failure(422, "MODEL_CATEGORY_MISMATCH", "Configuration must inherit its model resource type")
	}
	return nil
}
func validateModelCategory(model contract.CmdbModel, in contract.CmdbModelRevisionCreate) error {
	if p := in.Specification.Infrastructure; p != nil && model.ModelType != "other" && string(p.Category) != modelInfrastructureCategory(model.ModelType) {
		return failure(422, "MODEL_CATEGORY_MISMATCH", "Infrastructure category must match the parent model")
	}
	// Unknown fields remain optional; reject contradictory facts rather than adding
	// completeness gates to draft creation or model reuse.
	if model.ModelType != "other" && model.ModelType != "gpu" && (in.Specification.GpuMemoryBytes != nil || in.Specification.GpuFormFactor != nil || in.Specification.MigCapable != nil) {
		return failure(422, "MODEL_CATEGORY_MISMATCH", "Per-GPU attributes belong to a GPU component model")
	}
	if ext := in.Specification.Extensions; ext != nil {
		if kind, ok := (*ext)["product_kind"].(string); ok && model.ModelType != "other" && kind != string(model.ModelType) && !((model.ModelType == "dpu" || model.ModelType == "nic" || model.ModelType == "hca") && kind == "adapter") {
			return failure(422, "MODEL_CATEGORY_MISMATCH", "Product kind must match the parent resource type")
		}
	}
	return nil
}

func modelMatchesAsset(kind, assetType, subtype string) bool {
	if kind == "other" || kind == assetType || (kind == "tray_module" && (assetType == "compute_tray" || assetType == "switch_tray")) {
		return true
	}
	// Auxiliary infrastructure may be an explicitly typed subtype of the existing
	// generic Asset category; this does not turn it into a new CI identity type.
	for _, auxiliary := range auxiliaryModelTypes {
		if kind == auxiliary {
			return assetType == "other" && subtype == kind
		}
	}
	return false
}

func componentModelCompatible(component, model string) bool {
	return component == model || model == "other" || component == "other" || (component == "board" && model == "baseboard") || (component == "tray_module" && model == "server")
}

var auxiliaryModelTypes = []string{"power_shelf", "patch_panel", "adapter", "optic"}

// Keep import discovery and final binding on the same compatibility definition.
func importModelCompatibilitySQL() string {
	quoted := make([]string, len(auxiliaryModelTypes))
	for i, kind := range auxiliaryModelTypes {
		quoted[i] = "'" + kind + "'"
	}
	return "(m.model_type=i.asset_type OR m.model_type='other' OR (m.model_type='tray_module' AND i.asset_type IN('compute_tray','switch_tray')) OR (i.asset_type='other' AND m.model_type=i.asset_subtype AND m.model_type IN(" + strings.Join(quoted, ",") + ")))"
}
