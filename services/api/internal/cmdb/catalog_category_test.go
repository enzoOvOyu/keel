package cmdb

import (
	"github.com/google/uuid"
	contract "keel/services/api/internal/cmdbclient"
	"testing"
)

func TestModelCatalogCategories(t *testing.T) {
	for _, kind := range []contract.CmdbModelType{"server", "switch", "rack", "gpu", "baseboard", "rack_scale_system", "pdu", "ups", "storage", "cable", "optic", "adapter", "power_shelf", "patch_panel", "cpu", "memory", "nic", "hca", "dpu", "nvswitch", "pcie_switch", "drive", "storage_controller", "psu", "fan", "board", "tray_module", "other"} {
		t.Run(string(kind), func(t *testing.T) {
			if !kind.Valid() {
				t.Fatal("invalid category contract")
			}
			variant := contract.CmdbModelVariantCreate{Name: "R1", EntityScope: modelEntityScope(kind)}
			if err := validateVariantCategory(kind, variant); err != nil {
				t.Fatal(err)
			}
			if err := validateModelCategory(contract.CmdbModel{ModelType: kind}, contract.CmdbModelRevisionCreate{}); err != nil {
				t.Fatal("sparse draft must remain valid", err)
			}
		})
	}
	for _, kind := range []contract.CmdbModelType{"cable", "optic", "adapter"} {
		if err := validateVariantCategory(kind, contract.CmdbModelVariantCreate{Name: "bad", EntityScope: "server_system"}); err == nil {
			t.Fatal("cross-category configuration accepted")
		}
		gpu := int(8e9)
		if err := validateModelCategory(contract.CmdbModel{ModelType: kind}, contract.CmdbModelRevisionCreate{Specification: contract.CmdbModelSpecification{GpuMemoryBytes: &gpu}}); err == nil {
			t.Fatal("GPU attributes leaked to interconnect")
		}
		wrong := map[string]any{"product_kind": "switch"}
		if err := validateModelCategory(contract.CmdbModel{ModelType: kind}, contract.CmdbModelRevisionCreate{Specification: contract.CmdbModelSpecification{Extensions: &wrong}}); err == nil {
			t.Fatal("contradictory product kind accepted")
		}
	}
	// A real switch can contain a documented control CPU/DIMM. Do not ban legitimate BOMs.
	components := []contract.CmdbComponentTemplate{{ComponentType: "cpu", Quantity: 1, TemplatePath: "control/cpu"}}
	if err := validateModelCategory(contract.CmdbModel{ModelType: "switch"}, contract.CmdbModelRevisionCreate{ComponentTemplates: &components}); err != nil {
		t.Fatal(err)
	}
}

func TestModelAssetConsumerCompatibility(t *testing.T) {
	for _, v := range []struct {
		model, asset, subtype string
		want                  bool
	}{
		{"cable", "cable", "", true}, {"optic", "other", "optic", true}, {"power_shelf", "other", "power_shelf", true},
		{"optic", "cable", "", false}, {"cable", "server", "", false}, {"power_shelf", "other", "unknown", false},
		{"other", "server", "", true}, {"server", "server", "", true},
		{"tray_module", "compute_tray", "", true}, {"tray_module", "switch_tray", "", true}, {"rack_scale_system", "compute_tray", "", false}, {"server", "switch_tray", "", false},
	} {
		if modelMatchesAsset(v.model, v.asset, v.subtype) != v.want {
			t.Fatalf("incompatible mapping: %+v", v)
		}
	}
}

func TestReferencedComponentModelCategories(t *testing.T) {
	for _, c := range []struct {
		component, model string
		want             bool
	}{{"gpu", "gpu", true}, {"board", "baseboard", true}, {"tray_module", "server", true}, {"gpu", "server", false}, {"cpu", "gpu", false}, {"optic", "cable", false}, {"nic", "other", true}} {
		if componentModelCompatible(c.component, c.model) != c.want {
			t.Fatalf("wrong reference compatibility: %+v", c)
		}
	}
}

func TestSparseInfrastructureDraft(t *testing.T) {
	for _, category := range []contract.CmdbInfrastructureProfileCategory{"switch", "rack"} {
		in := contract.CmdbModelRevisionCreate{VariantId: uuid.New(), RevisionLabel: "Draft", Specification: contract.CmdbModelSpecification{Infrastructure: &contract.CmdbInfrastructureProfile{SchemaVersion: "cmdb.infrastructure.v1", Category: category}}}
		if err := validateRevision(in); err != nil {
			t.Fatalf("partial %s draft rejected: %v", category, err)
		}
		if len(modelEvidenceIssues(contract.CmdbModelRevision{Specification: in.Specification}, false)) == 0 {
			t.Fatal("draft allowance bypassed publication issues")
		}
	}
}
