package kickoff

import (
	"testing"

	"github.com/google/uuid"
	"keel/services/api/internal/kickoff/ingestion"
	"keel/services/api/internal/kickoff/skill"
)

func TestPrintedPDUWiringStaysInPowerResults(t *testing.T) {
	row := ingestion.Row{
		Number:  4,
		Headers: []string{"Asset ID", "Rack Number", "PSU Slot", "PDU", "Phase", "Circuit", "Port"},
		Cells: []ingestion.Cell{{Raw: "server-12"}, {Raw: "R12"}, {Raw: "PSU0"}, {Raw: "A"},
			{Raw: "L1"}, {Raw: "C2"}, {Raw: "17"}},
	}
	plan := skill.EngineeringPlan{Regions: []skill.EngineeringRegion{
		{Name: "link", Kind: "physical_connection", Start: 4, End: 4, Bindings: []skill.EngineeringBinding{
			{Column: 1, Path: "endpoint_a.device"}, {Column: 3, Path: "endpoint_a.port"},
			{Column: 4, Path: "endpoint_b.device"}, {Column: 7, Path: "endpoint_b.port"},
		}},
	}}
	results := extractEngineering(row, uuid.New(), plan, nil)
	if len(results) != 1 || results[0].Content["entity_type"] != "engineering_evidence" {
		t.Fatalf("power wiring interpreted as a network connection: %v", results)
	}
	values := results[0].Content["attributes"].(map[string]any)["engineering"].(map[string]any)
	if values["source.record_kind"] != "power_wiring" || values["power.device_asset_number"] != "server-12" ||
		values["power.circuit"] != "C2" || values["power.outlet"] != "17" {
		t.Fatal(values)
	}
}

func TestLayoutLookupPreservesDiagramAndSetsAsideWorkingRows(t *testing.T) {
	lookup := "ABS(MIN(IF($B$10:$G$23=H49,ROW($B$10:$G$23)))-MIN(IF($B$10:$G$23=I49,COLUMN($B$10:$G$23))))"
	working := ingestion.Row{Number: 49, Cells: []ingestion.Cell{
		{Raw: "A01"}, {Raw: "A02"}, {Raw: "5", Formula: lookup, Locator: map[string]any{"sheet": "Layout", "cell_range": "J49"}},
	}}
	result := extractEngineering(working, uuid.New(), skill.EngineeringPlan{}, nil)
	if len(result) != 1 || result[0].Issue != filteredAuxiliaryIssue || len(result[0].Evidence) == 0 {
		t.Fatalf("working row classification: %+v", result)
	}
	working.Number++
	shape := indexEngineeringRows([]ingestion.Row{working, {Number: 49, Cells: working.Cells}})
	if len(shape.Bounds.LayoutRanges) != 1 || shape.Bounds.LayoutRanges[0] != "B10:G23" {
		t.Fatal(shape.Bounds.LayoutRanges)
	}
	diagram := ingestion.Row{Number: 13, Cells: []ingestion.Cell{{}, {Raw: "A01"}, {Raw: "A02"}}}
	plan := appendLayoutRegions(skill.EngineeringPlan{}, diagram, sourceLayoutGrids(shape.Bounds.LayoutRanges))
	diagramResults := extractEngineering(diagram, uuid.New(), plan, nil)
	if len(diagramResults) != 1 || diagramResults[0].Issue == filteredAuxiliaryIssue {
		t.Fatalf("diagram classification: %+v", diagramResults)
	}
	working.Headers = []string{"A端", "Z端", "布线路径长度(m)", "路径编号"}
	working.Cells = append(working.Cells, ingestion.Cell{Raw: "route-12"})
	route := extractEngineering(working, uuid.New(), skill.EngineeringPlan{}, nil)
	if len(route) != 1 || route[0].Issue == filteredAuxiliaryIssue {
		t.Fatal("published route was treated as a working row")
	}
}

func TestModelAuxiliaryOnlyFiltersAnEvidenceBackedWholeRow(t *testing.T) {
	row := ingestion.Row{Number: 6, Cells: []ingestion.Cell{{Raw: "automatic layout note"}}}
	plan := skill.EngineeringPlan{Regions: []skill.EngineeringRegion{{
		Kind: "engineering_evidence", Start: 6, End: 6, ProjectRefs: []uuid.UUID{uuid.New()},
		Bindings: []skill.EngineeringBinding{{Column: 1, Path: "source.auxiliary"}},
	}}}
	if !modelAuxiliaryRow(row, plan) {
		t.Fatal("model mapped all row content with original evidence")
	}
	row.Cells = append(row.Cells, ingestion.Cell{Raw: "PSU0"})
	if modelAuxiliaryRow(row, plan) {
		t.Fatal("uninterpreted engineering field was hidden")
	}
}
