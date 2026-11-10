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
