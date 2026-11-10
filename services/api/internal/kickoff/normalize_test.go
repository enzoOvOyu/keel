package kickoff

import (
	"github.com/google/uuid"
	"keel/services/api/internal/kickoff/ingestion"
	c "keel/services/api/internal/kickoffclient"
	"testing"
)

func TestNormalizationKeepsIdentityAndUnknowns(t *testing.T) {
	row := ingestion.Row{Headers: []string{"SN", "起始U位", "Power input", "unknown"}, Cells: []ingestion.Cell{{Raw: "00017"}, {Raw: "12"}, {Raw: "2.5"}, {Raw: "retain this"}}}
	from, to := "kW", "W"
	n := normalize(row, uuid.New(), []c.KickoffMappingField{{SourceColumn: "Power input", TargetFieldPath: "power_w", Normalizer: "unit", SourceUnit: &from, TargetUnit: &to}}, "")
	attrs := n.Content["attributes"].(map[string]any)
	if attrs["serial_number"] != "00017" || attrs["u_start"] != float64(12) || attrs["power_w"] != float64(2500) {
		t.Fatalf("incorrect normalization: %v", attrs)
	}
	if n.State != "needs_input" || len(n.Evidence) < 4 {
		t.Fatal("unknown data/evidence lost")
	}
	row.Cells[2].Raw = "NaN"
	n = normalize(row, uuid.New(), []c.KickoffMappingField{{SourceColumn: "Power input", TargetFieldPath: "power_w", Normalizer: "decimal"}}, "")
	if _, ok := n.Content["attributes"].(map[string]any)["power_w"]; ok {
		t.Fatal("non-finite value persisted")
	}
}
