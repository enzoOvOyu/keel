package kickoff

import (
	"fmt"
	"testing"

	"keel/services/api/internal/kickoff/ingestion"
	"keel/services/api/internal/kickoff/skill"
)

func TestEngineeringStructureFindsInteriorChanges(t *testing.T) {
	rows := []ingestion.Row{}
	for n := 2; n <= 601; n++ {
		rows = append(rows, ingestion.Row{Number: n, Cells: []ingestion.Cell{{Raw: fmt.Sprintf("gpu%03d", n)}, {Raw: "SN5610"}, {Raw: "Eth1/1"}}})
	}
	// Same-width mid-file header, a different model and a rare port notation.
	rows[268].Cells = []ingestion.Cell{{Raw: "本端设备名称"}, {Raw: "对端设备名称"}, {Raw: "线缆型号"}}
	rows[269].Cells[1].Raw = "MMS4X00-NM-T"
	rows[421].Cells[2].Raw = "mlx5_0:1"
	indexes := []engineeringStructure{}
	for start := 0; start < len(rows); start += 200 {
		indexes = append(indexes, indexEngineeringRows(rows[start:min(start+200, len(rows))]))
	}
	chosen, omitted := chooseEngineeringSamples(indexes, 512)
	for _, n := range []int{2, 270, 271, 423, 601} {
		if !chosen[n] {
			t.Fatalf("interior structure %d was not sampled", n)
		}
	}
	if omitted != 0 || len(chosen) >= 50 {
		t.Fatalf("uniform rows wasted samples: %d omitted %d", len(chosen), omitted)
	}
	if indexes[2].Bounds.End != 601 {
		t.Fatal("row count used as end coordinate")
	}
}

func TestEngineeringSamplingBudgetSpansEntireSource(t *testing.T) {
	index := engineeringStructure{Bounds: skill.SourceBounds{Start: 2, End: 1001}}
	for n := 2; n <= 1001; n++ {
		index.Samples = append(index.Samples, engineeringSample{n, fmt.Sprint(n)})
	}
	chosen, omitted := chooseEngineeringSamples([]engineeringStructure{index}, 100)
	if len(chosen) != 100 || omitted != 900 || !chosen[2] || !chosen[1001] {
		t.Fatal(len(chosen), omitted)
	}
	middle := false
	for row := range chosen {
		if row > 450 && row < 550 {
			middle = true
		}
	}
	if !middle {
		t.Fatal("budget only sampled source prefix")
	}
}

func TestEngineeringCoverageKeepsSideBySideAndMissingCellsVisible(t *testing.T) {
	row := ingestion.Row{Number: 25, Cells: []ingestion.Cell{{Raw: "a"}, {Raw: "b"}, {Raw: "note"}}}
	plan := skill.EngineeringPlan{Regions: []skill.EngineeringRegion{
		{Start: 25, End: 25, Bindings: []skill.EngineeringBinding{{Column: 1}}},
		{Start: 25, End: 25, Bindings: []skill.EngineeringBinding{{Column: 2}}},
	}}
	active, missing := engineeringRowCoverage(row, plan)
	if !active || missing != 1 {
		t.Fatal(active, missing)
	}
	row.Number = 26
	active, missing = engineeringRowCoverage(row, plan)
	if active || missing != 3 {
		t.Fatal("uncovered source row disappeared")
	}
}

func TestNativeEndpointRowsCanContainAnotherTable(t *testing.T) {
	headers := []string{"A设备名", "A设备端口", "B设备名", "B设备端口", "", "", ""}
	rows := []ingestion.Row{
		{Number: 25, Headers: headers, Cells: []ingestion.Cell{{Raw: "leaf1"}, {Raw: "swp1"}, {Raw: "gpu1"}, {Raw: "eth1"}, {}, {Raw: "Asset Tag"}, {Raw: "柜位"}}},
		{Number: 26, Headers: headers, Cells: []ingestion.Cell{{Raw: "leaf2"}, {Raw: "swp2"}, {Raw: "gpu2"}, {Raw: "eth2"}, {}, {Raw: "DC-42"}, {Raw: "A06"}}},
	}
	index := indexEngineeringRows(rows)
	chosen, omitted := chooseEngineeringSamples([]engineeringStructure{index}, 2)
	if len(index.Uncovered) != 2 || !chosen[25] || !chosen[26] || omitted != 0 {
		t.Fatal(index, chosen, omitted)
	}
}

func TestEngineeringSamplesCollapseUniqueCableIdentifiers(t *testing.T) {
	var rows []ingestion.Row
	for i := 2; i <= 257; i++ {
		model := "SN5610"
		if i >= 160 {
			model = "SN2201"
		}
		rows = append(rows, ingestion.Row{Number: i, Cells: []ingestion.Cell{
			{Raw: fmt.Sprintf("B300-C%05d", i)},
			{Raw: fmt.Sprintf("leaf%03d", i)},
			{Raw: model},
		}})
	}
	index := indexEngineeringRows(rows)
	chosen, omitted := chooseEngineeringSamples([]engineeringStructure{index}, 0)
	if omitted != 0 || len(chosen) > 12 || !chosen[2] || !chosen[160] || !chosen[257] {
		t.Fatalf("unexpected samples: %v, omitted %d", chosen, omitted)
	}
}

func TestSplitUnderstandingPreservesAbsoluteCoordinates(t *testing.T) {
	input := skill.Input{
		Context: map[string]any{"headers": []string{"Device", "Port"}},
		SourceBounds: &skill.SourceBounds{Start: 20, End: 90, Columns: 2,
			Spans: []skill.SourceSpan{{Start: 20, End: 90, Width: 2, Columns: []int{1, 2}}}},
		Evidence: []skill.Evidence{
			{Locator: map[string]any{"row": 22}},
			{Locator: map[string]any{"row": 60}},
		},
	}
	left, right := splitUnderstandingInput(input)
	if left.SourceBounds.Start != 20 || left.SourceBounds.Spans[0].End != 59 ||
		right.SourceBounds.Spans[0].Start != 60 || right.SourceBounds.End != 90 ||
		len(left.Evidence) != 1 || len(right.Evidence) != 1 || right.Context["headers"] == nil ||
		input.SourceBounds.Spans[0].End != 90 || input.Context["source_bounds"] != nil {
		t.Fatalf("invalid source partition: %+v / %+v", left, right)
	}
}
