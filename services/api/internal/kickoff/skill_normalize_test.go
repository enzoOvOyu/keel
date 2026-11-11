package kickoff

import (
	"github.com/google/uuid"
	"keel/services/api/internal/kickoff/ingestion"
	c "keel/services/api/internal/kickoffclient"
	"testing"
)

func TestMappedEndpointsPreserveEvidence(t *testing.T) {
	row := ingestion.Row{Headers: []string{"Local node", "Local port", "Remote node", "Remote port", "Installer"}}
	values := []string{"leaf-1", "swp1s0", "server-1", "eth0", "Alex"}
	targets := []string{"endpoint_a_device", "endpoint_a_port", "endpoint_b_device", "endpoint_b_port", "_ignore"}
	mappings := []c.KickoffMappingField{}
	for i, v := range values {
		row.Cells = append(row.Cells, ingestion.Cell{Raw: v, Locator: map[string]any{"row": 2, "column": i + 1}})
		mappings = append(mappings, c.KickoffMappingField{SourceColumn: row.Headers[i], TargetFieldPath: targets[i], Normalizer: "trim"})
	}
	out := normalize(row, uuid.New(), mappings, "physical_connectivity")
	attrs := out.Content["attributes"].(map[string]any)
	if attrs["endpoint_a"] != "leaf-1/swp1s0" || attrs["endpoint_b"] != "server-1/eth0" || attrs["_ignore"] != nil || out.State != "suggested" {
		t.Fatal(out)
	}
	if len(out.Evidence) < 5 {
		t.Fatal("ignored source evidence lost")
	}
	row.Cells[3].Raw = ""
	out = normalize(row, uuid.New(), mappings, "physical_connectivity")
	if out.State != "needs_input" {
		t.Fatal("missing endpoint silently accepted")
	}
}
