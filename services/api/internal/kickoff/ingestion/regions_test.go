package ingestion

import (
	"context"
	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"
	c "keel/services/api/internal/kickoffclient"
	"path/filepath"
	"testing"
)

func TestConfirmedRegions(t *testing.T) {
	file := filepath.Join(t.TempDir(), "engineering.xlsx")
	f := excelize.NewFile()
	for axis, value := range map[string]string{"A1": "Engineering delivery", "A2": "Local", "B2": "Local", "A3": "Device", "B3": "Port", "A4": "leaf-1", "B4": "swp1", "A5": "leaf-2", "B5": "swp2", "D2": "Rack", "E2": "Height U", "D3": "R01", "E3": "52", "D4": "R02", "E4": "52"} {
		f.SetCellValue("Sheet1", axis, value)
	}
	if err := f.SaveAs(file); err != nil {
		t.Fatal(err)
	}
	f.Close()
	source := uuid.New()
	regions := []c.KickoffSourceRegion{{SourceDocumentId: source, Sheet: "Sheet1", HeaderStart: 2, HeaderEnd: 3, DataStart: 4, DataEnd: 5, ColumnStart: 1, ColumnEnd: 2}, {SourceDocumentId: source, Sheet: "Sheet1", HeaderStart: 2, HeaderEnd: 2, DataStart: 3, DataEnd: 4, ColumnStart: 4, ColumnEnd: 5}}
	var rows []Row
	if err := ParseRegions(context.Background(), file, "engineering.xlsx", regions, func(row Row) error { rows = append(rows, row); return nil }); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 4 {
		t.Fatalf("expected two independent tables, got %d", len(rows))
	}
	for _, row := range rows {
		if row.Cells[0].Raw == "Device" || row.Cells[0].Raw == "Local" {
			t.Fatal("header became a fact")
		}
		if len(row.Metadata["header_rows"].([]Row)) == 0 {
			t.Fatal("header evidence missing")
		}
	}
	regions[1] = regions[0]
	if err := ParseRegions(context.Background(), file, "engineering.xlsx", regions, func(Row) error { return nil }); err == nil {
		t.Fatal("overlapping source scope accepted")
	}
}

func TestConfirmedRegionKeepsMergedOwnerAndLocalFormulaProvenance(t *testing.T) {
	path := filepath.Join(t.TempDir(), "source.xlsx")
	f := excelize.NewFile()
	defer f.Close()
	if _, err := f.NewSheet("Source values"); err != nil {
		t.Fatal(err)
	}
	for cell, value := range map[string]string{"A1": "Device", "B1": "Port", "A2": "leaf-1", "B2": "swp1"} {
		if err := f.SetCellValue("Sheet1", cell, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.SetCellValue("Source values", "D4", "swp2"); err != nil {
		t.Fatal(err)
	}
	if err := f.SetCellFormula("Sheet1", "B3", "'Source values'!$D$4"); err != nil {
		t.Fatal(err)
	}
	if err := f.MergeCell("Sheet1", "A2", "A3"); err != nil {
		t.Fatal(err)
	}
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	region := c.KickoffSourceRegion{Sheet: "Sheet1", HeaderStart: 1, HeaderEnd: 1, DataStart: 2, DataEnd: 3, ColumnStart: 1, ColumnEnd: 2}
	var seen bool
	err := ParseRegions(context.Background(), path, "source.xlsx", []c.KickoffSourceRegion{region}, func(row Row) error {
		if row.Number != 3 {
			return nil
		}
		seen = true
		anchor, result := row.Cells[0].MergeAnchor, row.Cells[1].FormulaResult
		if anchor == nil || anchor.Raw != "leaf-1" || anchor.Locator["cell_range"] != "A2" || row.Cells[1].Raw != "swp2" ||
			result == nil || result.Status != "local_reference" || len(result.References) != 1 || result.References[0] != (FormulaReference{"Source values", "D4"}) {
			t.Fatalf("provenance lost: %+v", row.Cells)
		}
		return nil
	})
	if err != nil || !seen {
		t.Fatalf("row was not emitted: %v", err)
	}
	seen = false
	if err := ParseFrom(context.Background(), path, "source.xlsx", 1, func(row Row) error {
		if row.Section != "Sheet1" {
			return nil
		}
		if row.Number != 3 || row.Cells[0].MergeAnchor == nil || row.Cells[0].MergeAnchor.Locator["cell_range"] != "A2" || row.Cells[1].Raw != "swp2" {
			t.Fatalf("resume changed the source after the checkpoint: %+v", row)
		}
		seen = true
		return nil
	}); err != nil || !seen {
		t.Fatalf("resume omitted the next row: %v", err)
	}
}

func TestLocalExactLookupPreservesTheReferencedCells(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	if _, err := f.NewSheet("PDU Index"); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		sheet, axis string
		value       any
	}{
		{"Sheet1", "A2", 7}, {"Sheet1", "A3", "7"}, {"Sheet1", "A4", 8},
		{"PDU Index", "A2", 7}, {"PDU Index", "B2", "Phase A"}, {"PDU Index", "A3", 8}, {"PDU Index", "B3", "Phase B"},
		{"PDU Index", "A4", 8}, {"PDU Index", "B4", "Phase C"},
	} {
		if err := f.SetCellValue(row.sheet, row.axis, row.value); err != nil {
			t.Fatal(err)
		}
	}
	resolver := newFormulaResolver(context.Background(), f)
	for _, test := range []struct{ row, value, status string }{{"2", "Phase A", "local_exact_lookup"}, {"3", "", "missing_result"}, {"4", "", "missing_result"}} {
		cell := Cell{Formula: "_xlfn.XLOOKUP(A" + test.row + ",'PDU Index'!A:A,'PDU Index'!B:B)"}
		resolver.fill("Sheet1", "B"+test.row, &cell)
		if cell.Raw != test.value || cell.FormulaResult == nil || cell.FormulaResult.Status != test.status {
			t.Fatalf("row %s: unexpected formula result %+v", test.row, cell.FormulaResult)
		}
		if test.row == "2" && (len(cell.FormulaResult.References) != 3 || cell.FormulaResult.References[2] != (FormulaReference{"PDU Index", "B2"})) {
			t.Fatalf("lookup provenance: %+v", cell.FormulaResult)
		}
	}
}
