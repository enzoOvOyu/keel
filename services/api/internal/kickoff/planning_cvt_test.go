package kickoff

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/ingestion"
)

func TestCVTWorkbookJoinsPatchSegmentsAndPublishedMaterials(t *testing.T) {
	workbook := excelize.NewFile()
	defer workbook.Close()
	for name, rows := range map[string][][]string{
		"Nodes": {
			{"NodeName", "Keel-Device-Key"}, {"tray-01", "rack-00001/tray-001"}, {"leaf-a", "leaf-00001"},
		},
		"Links": {
			{"Rail", "Z-Port", "A-Node", "Circuit-ID", "Plane", "Protocol", "Z-Node", "A-Port", "Keel-Purpose", "Keel-Line-Rate-Bps", "Cable-PN", "Shuffle-ID"},
			{"R4", "lane-3", "tray-01", "C1", "P8", "ethernet", "leaf-a", "cluster/lane-1", "compute", "200000000000", "", "SH-1"},
			{"R3", "lane-2", "tray-01", "", "P7", "ethernet", "leaf-a", "cluster/lane-2", "compute", "200000000000", "PN-01"},
			{"", "oob", "tray-01", "C3", "", "ethernet", "leaf-a", "bmc", "oob"},
		},
		"Patch": {
			{"Circuit-ID", "Segment-Index", "Termination-1-Name", "Termination-1-Port", "Termination-1-Keel-Channel",
				"Termination-2-Name", "Termination-2-Port", "Termination-2-Keel-Channel", "Cable-PN"},
			{"C1", "2", "panel-00001", "out", "3", "leaf-a", "lane-3", "", "PN-02"},
			{"C1", "1", "tray-01", "cluster/lane-1", "", "panel-00001", "in", "1", "PN-01"},
		},
	} {
		if _, err := workbook.NewSheet(name); err != nil {
			t.Fatal(err)
		}
		for i, row := range rows {
			axis, _ := excelize.CoordinatesToCellName(1, i+1)
			if err := workbook.SetSheetRow(name, axis, &row); err != nil {
				t.Fatal(err)
			}
		}
	}
	path := filepath.Join(t.TempDir(), "cvt.xlsx")
	if err := workbook.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	parsed := map[string]*resourceTable{}
	if err := ingestion.Parse(context.Background(), path, "cvt.xlsx", func(row ingestion.Row) error {
		name := strings.ToLower(row.Section)
		if parsed[name] == nil {
			parsed[name] = &resourceTable{Section: row.Section, Headers: row.Headers}
		}
		var cells []string
		for _, cell := range row.Cells {
			cells = append(cells, cell.Raw)
		}
		parsed[name].Rows = append(parsed[name].Rows, cells)
		parsed[name].RowNumbers = append(parsed[name].RowNumbers, row.Number)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	tables := map[string]*cvtTable{}
	for name, table := range parsed {
		tables[name] = indexCVTTable(table)
	}
	a, b := uuid.New(), uuid.New()
	materials := cvtMaterials{byPN: map[string][]uuid.UUID{
		cvtMaterialKey(cm.CmdbModelType("cable"), "PN-01"): {a},
		cvtMaterialKey(cm.CmdbModelType("cable"), "PN-02"): {b},
	}}
	routes, err := normalizeCVT(tables, materials)
	if err != nil {
		t.Fatal(err)
	}
	if len(routes) != 2 || len(routes[0].Panels) != 1 || len(routes[1].Panels) != 0 ||
		routes[0].SourceDevice != "rack-00001/tray-001" || routes[0].PlannedCompute.Plane != "P8" ||
		routes[0].Panels[0].Ingress.Channel != 1 || routes[0].Panels[0].Egress.Channel != 3 ||
		routes[0].CableModelRevisionIds[0] != a || routes[0].CableModelRevisionIds[1] != b {
		t.Fatalf("wrong normalized routes: %+v", routes)
	}
	tables["patch"].Rows[0][2] = "unexpected-panel"
	if _, err := normalizeCVT(tables, materials); err == nil || !strings.Contains(err.Error(), "Patch!2") {
		t.Fatalf("expected original Patch row for discontinuity, got %v", err)
	}
}
