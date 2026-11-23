package ingestion

import (
	"context"
	"errors"
	"fmt"
	"github.com/xuri/excelize/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSourceLocatorsAndFormats(t *testing.T) {
	for _, tc := range []struct{ name, data string }{{"inventory.csv", "\ufeff设备名称;SN\nnode-1;00123\n"}, {"inventory.json", `[{"设备名称":"node-1","SN":"00123"}]`}, {"inventory.yaml", "- 设备名称: node-1\n  SN: '00123'\n"}} {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), tc.name)
			os.WriteFile(p, []byte(tc.data), 0600)
			var rows []Row
			e := Parse(context.Background(), p, tc.name, func(r Row) error { rows = append(rows, r); return nil })
			if e != nil || len(rows) != 1 {
				t.Fatalf("rows=%d error=%v", len(rows), e)
			}
			found := false
			for _, c := range rows[0].Cells {
				if c.Raw == "00123" {
					found = true
				}
				if len(c.Locator) == 0 {
					t.Fatal("lost locator")
				}
			}
			if !found {
				t.Fatal("serial leading zeros lost")
			}
		})
	}
	p := filepath.Join(t.TempDir(), "inventory.xlsx")
	f := excelize.NewFile()
	f.SetCellValue("Sheet1", "A1", "SN")
	f.SetCellValue("Sheet1", "A2", "00123")
	f.SetCellValue("Sheet1", "B1", "formula")
	f.SetCellFormula("Sheet1", "B2", "1+1")
	f.SetRowVisible("Sheet1", 2, false)
	if e := f.SaveAs(p); e != nil {
		t.Fatal(e)
	}
	f.Close()
	if e := Parse(context.Background(), p, "inventory.xlsx", func(r Row) error {
		if !r.Cells[0].Hidden || r.Cells[0].Raw != "00123" || r.Cells[1].Formula != "1+1" {
			t.Fatalf("source metadata lost: %+v", r)
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
}

func TestXLSXIgnoresWideBlankTailAndKeepsMergeAnchor(t *testing.T) {
	p := filepath.Join(t.TempDir(), "planning.xlsx")
	f := excelize.NewFile()
	defer f.Close()
	for cell, value := range map[string]string{"A1": "Device", "B1": "Port", "A2": "node-1", "B2": "p1", "B3": "p2", "GX3": "\u3000", "HA3": "   "} {
		if err := f.SetCellValue("Sheet1", cell, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.MergeCell("Sheet1", "A2", "A3"); err != nil {
		t.Fatal(err)
	}
	if err := f.SaveAs(p); err != nil {
		t.Fatal(err)
	}
	seen := false
	if err := Parse(context.Background(), p, "planning.xlsx", func(r Row) error {
		if r.Number == 3 {
			seen = true
			cell := r.Cells[0]
			if cell.Raw != "" || cell.MergeAnchor == nil || cell.MergeAnchor.Raw != "node-1" || cell.MergeAnchor.Locator["cell_range"] != "A2" {
				t.Fatalf("lost real merge provenance: %+v", cell)
			}
		}
		return nil
	}); err != nil || !seen {
		t.Fatalf("wide blank tail truncated sheet: seen=%t err=%v", seen, err)
	}
	if err := f.SetCellFormula("Sheet1", "HA3", "1+1"); err != nil {
		t.Fatal(err)
	}
	if err := f.SaveAs(p); err != nil {
		t.Fatal(err)
	}
	if err := Parse(context.Background(), p, "planning.xlsx", func(Row) error { return nil }); err == nil || err.Error() != "COLUMN_LIMIT" {
		t.Fatalf("a real formula outside the width limit must be reported, got %v", err)
	}
}
func TestXLSXMergeKeepsFormulasAtTheirOrigin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "merged.xlsx")
	f := excelize.NewFile()
	defer f.Close()
	for axis, value := range map[string]string{
		"A1": "Device", "B1": "Port", "C1": "Other port", "D1": "Section", "I1": "Heading",
		"B2": "p1", "B3": "p2", "B4": "p3", "B5": "p4", "G2": "row value", "G4": "row value",
		"G3": "node-1", "H3": "p9", "I3": "layout note",
	} {
		if err := f.SetCellValue("Sheet1", axis, value); err != nil {
			t.Fatal(err)
		}
	}
	for axis, formula := range map[string]string{"F1": "I1", "A3": "G3", "C3": "H3", "D3": "I3"} {
		if err := f.SetCellFormula("Sheet1", axis, formula); err != nil {
			t.Fatal(err)
		}
	}
	for _, bounds := range [][2]string{{"F1", "F2"}, {"A3", "A4"}, {"C3", "C4"}, {"D3", "E4"}} {
		if err := f.MergeCell("Sheet1", bounds[0], bounds[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	seen := map[int]Row{}
	if err := Parse(context.Background(), path, "merged.xlsx", func(row Row) error {
		seen[row.Number] = row
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 4 || seen[3].Cells[0].Raw != "node-1" {
		t.Fatalf("missing source rows or formula result: %v", seen)
	}
	row4 := seen[4]
	for column, origin := range map[int]string{0: "A3", 2: "C3"} {
		cell := row4.Cells[column]
		if cell.Raw != "" || cell.Formula != "" || cell.MergeAnchor == nil ||
			cell.MergeAnchor.Locator["cell_range"] != origin || cell.MergeAnchor.FormulaResult == nil {
			t.Fatalf("formula appeared outside its original cell: %+v", cell)
		}
	}
	for _, cell := range []Cell{seen[2].Cells[5], row4.Cells[3], row4.Cells[4], seen[5].Cells[0]} {
		if cell.Raw != "" || cell.Formula != "" || cell.MergeAnchor != nil {
			t.Fatalf("a heading, rectangle or expired merge leaked across rows: %+v", cell)
		}
	}
	ranges := row4.Metadata["merged_ranges"].([]string)
	if !strings.Contains(strings.Join(ranges, ","), "D3:E4") {
		t.Fatalf("lost layout merge bounds: %v", ranges)
	}
}

func TestRejectUnsupportedAndMalformed(t *testing.T) {
	for _, tc := range []struct{ name, data string }{{"file.docx", "not supported"}, {"file.json", `[{"name":"a"}] garbage`}, {"file.yaml", "- name: a\n---\n- name: b\n"}} {
		p := filepath.Join(t.TempDir(), tc.name)
		os.WriteFile(p, []byte(tc.data), 0600)
		if e := Parse(context.Background(), p, tc.name, func(Row) error { return nil }); e == nil {
			t.Fatalf("accepted %s", tc.name)
		}
	}
}

// Uses the exact Poppler binary shipped in the development backend image.
func TestDigitalPDFAndNoOCR(t *testing.T) {
	if _, e := exec.LookPath("pdftotext"); e != nil {
		t.Skip("run in backend image with Poppler")
	}
	for _, text := range []string{"Kickoff node-01", ""} {
		var b strings.Builder
		b.WriteString("%PDF-1.4\n")
		offsets := []int{0}
		objects := []string{"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>", "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>", "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"}
		content := "BT /F1 12 Tf 72 720 Td (" + text + ") Tj ET\n"
		objects = append(objects, fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(content), content))
		for i, object := range objects {
			offsets = append(offsets, b.Len())
			fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, object)
		}
		xref := b.Len()
		fmt.Fprintf(&b, "xref\n0 6\n0000000000 65535 f \n")
		for _, offset := range offsets[1:] {
			fmt.Fprintf(&b, "%010d 00000 n \n", offset)
		}
		fmt.Fprintf(&b, "trailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xref)
		p := filepath.Join(t.TempDir(), "source.pdf")
		os.WriteFile(p, []byte(b.String()), 0600)
		var result []Row
		e := Parse(context.Background(), p, "source.pdf", func(r Row) error { result = append(result, r); return nil })
		if text == "" {
			if !errors.Is(e, ErrUnsupported) {
				t.Fatal("empty/scanned PDF must not claim extraction", e)
			}
		} else if e != nil || len(result) != 1 || !strings.Contains(result[0].Cells[0].Raw, text) || result[0].Cells[0].Locator["page"] != 1 {
			t.Fatalf("PDF source lost: %+v %v", result, e)
		}
	}
}
