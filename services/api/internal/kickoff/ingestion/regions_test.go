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
