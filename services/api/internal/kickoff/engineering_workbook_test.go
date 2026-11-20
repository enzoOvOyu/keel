package kickoff

import (
	"testing"

	"github.com/google/uuid"
	"keel/services/api/internal/kickoff/ingestion"
	"keel/services/api/internal/kickoff/skill"
)

func TestWorkbookSeparatesRouteEstimatesFromCables(t *testing.T) {
	headers := []string{"点位", "区域", "地图行", "地图列", "估算", "路径编号", "A端", "Z端", "路线", "估算"}
	values := []string{"A01", "A", "7", "8", "30", "1", "B01", "B11", "同列直达", "14.6"}
	row := ingestion.Row{Headers: headers, Number: 2}
	for _, v := range values {
		row.Cells = append(row.Cells, ingestion.Cell{Raw: v})
	}
	out := extractEngineering(row, uuid.New(), skill.EngineeringPlan{}, nil)
	if len(out) != 2 {
		t.Fatalf("records: %d, want grid point and route estimate", len(out))
	}
	for _, record := range out {
		if record.Content["entity_type"] != "engineering_evidence" {
			t.Fatal(record.Content)
		}
		a := record.Content["attributes"].(map[string]any)["engineering"].(map[string]any)
		if a["source.record_kind"] == "route_estimate" && a["route.estimated_length"] != "14.6" {
			t.Fatal(a)
		}
	}
}

func TestWorkbookLengthRequiresMatchingMetricSpecification(t *testing.T) {
	records := newWorkbookSources()
	evidence := map[string]any{"field_path": "engineering.material.length", "project_evidence_ref": uuid.NewString()}
	records.collect(workbookRecord{kind: "material_summary", attrs: map[string]any{"engineering_units": map[string]any{"material.length": "m"}},
		data: map[string]any{"source.record_kind": "material_bill", "material.model": "cable A", "material.length": "15"}, fields: []map[string]any{evidence}})
	conn := workbookRecord{kind: "physical_connection", attrs: map[string]any{}, data: map[string]any{"cable.model": "cable A", "cable.length": "15.0"}}
	p, ok := records.merge(conn)
	if !ok || p.Attrs["length_mm"] != 15000.0 || len(p.Evidence) != 1 || p.Evidence[0]["project_evidence_ref"] != evidence["project_evidence_ref"] {
		t.Fatalf("merge = %#v", p)
	}
	conn.attrs["length_mm"] = 12000.0
	if _, ok = records.merge(conn); ok {
		t.Fatal("overwrote an explicit length")
	}
}
