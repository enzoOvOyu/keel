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
