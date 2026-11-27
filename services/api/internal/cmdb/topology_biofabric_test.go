package cmdb

import (
	"slices"
	"testing"

	"github.com/google/uuid"
)

func TestBioFabricDeviceRowsAndCableColumns(t *testing.T) {
	a, b, c, d := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	first, second, parallel, missing, ambiguous, unbound := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	groups := []bioFabricGroup{
		{Cable: &first, A: &a, B: &b, ALabel: "A", BLabel: "B", Count: 1, Complete: 1, Pairs: 1},
		{Cable: &second, A: &c, B: &b, ALabel: "C", BLabel: "B", Count: 1, Complete: 1, Pairs: 1},
		{Cable: &parallel, A: &b, B: &a, ALabel: "B", BLabel: "A", Count: 2, Complete: 2, Pairs: 1},
		{Cable: &missing, A: &d, ALabel: "D", Count: 1, KnownPorts: 1},
		{Cable: &ambiguous, A: &a, B: &d, Count: 2, Complete: 2, Pairs: 2},
		{Connection: &unbound, A: &d, B: &a, Count: 1, Complete: 1, Pairs: 1},
	}
	layout := buildBioFabric(groups)
	if len(layout.rows) != 4 || len(layout.columns) != 4 || len(layout.exceptions) != 3 || layout.included != 5 || layout.records != 8 {
		t.Fatalf("wrong scope counts: rows %d columns %d exceptions %d included %d total %d", len(layout.rows), len(layout.columns), len(layout.exceptions), layout.included, layout.records)
	}
	for row, id := range []uuid.UUID{b, a, c, d} {
		if layout.rows[row].DeviceId != id {
			t.Fatalf("expected stable degree/BFS order, wrong row %d", row)
		}
	}
	for _, id := range []uuid.UUID{first, parallel} {
		column := layout.columns[layout.columnByCable[id]]
		if column.FirstDeviceId != b || column.LastDeviceId == nil || *column.LastDeviceId != a {
			t.Fatalf("incorrect endpoints for parallel cable: %+v", column)
		}
	}
	stub := layout.columns[layout.columnByCable[missing]]
	if stub.LastDeviceId != nil || stub.Status != "incomplete" {
		t.Fatalf("invented endpoint for incomplete cable: %+v", stub)
	}
	slices.Reverse(groups)
	reversed := buildBioFabric(groups)
	for cable, column := range layout.columnByCable {
		if reversed.columnByCable[cable] != column {
			t.Fatalf("layout depends on query order for %v", cable)
		}
	}
}
