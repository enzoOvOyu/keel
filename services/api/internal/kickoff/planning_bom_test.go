package kickoff

import (
	"testing"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

func TestPlanningBOMRecognizesColumnOrderAndRows(t *testing.T) {
	rows := planningBOMRows([]resourceTable{
		{Section: "设备", Headers: []string{"项目"},
			Rows:       [][]string{{"本次设备清单"}, {"设备型号", "角色", "Part Number", "采购数量"}, {"NVIDIA SN5610", "Leaf", "SKU-1", "2"}, {"合计", "", "", "2"}, {"型号", "数量"}, {"NVIDIA SN2201", "1.5"}},
			RowNumbers: []int{3, 5, 6, 7, 10, 11}},
		{Section: "物料", Headers: []string{"物料类型", "料号", "数量"}, Rows: [][]string{{"线缆", "MFP7E30-N007", "1,200"}}},
	})
	if len(rows) != 3 || rows[0].row != 6 || rows[0].sku != "SKU-1" || rows[0].quantity != 2 ||
		rows[1].row != 11 || rows[1].quantity != 0 || rows[2].quantity != 1200 || rows[2].model != "MFP7E30-N007" {
		t.Fatalf("unexpected BOM rows: %+v", rows)
	}
	if purpose, role := bomDeviceRole("network", "switch", rows[0].role, ""); purpose != "compute" || role != "leaf" {
		t.Fatalf("compute switch role is wrong: %s %s", purpose, role)
	}
	if purpose, _ := bomDeviceRole("network", "switch", "", ""); purpose != "" {
		t.Fatal("no role evidence must leave the network switch pending")
	}
}

func TestMaterialSparesUseOnlySelectedSKUQuantities(t *testing.T) {
	cable, optics, unselected := uuid.New(), uuid.New(), uuid.New()
	cableKind, opticKind := c.KickoffPlanningRecordProcurementKind("cable"), c.KickoffPlanningRecordProcurementKind("optic_requirement")
	n15, n7, n4 := 15, 7, 4
	demands := []c.KickoffPlanningMaterialDemand{
		{ModelRevisionId: cable, MaterialType: "cable", Quantity: 20},
		{ModelRevisionId: optics, MaterialType: "optic", Quantity: 6},
		{ModelRevisionId: unselected, MaterialType: "cable", Quantity: 3},
	}
	records := []c.KickoffPlanningRecord{
		{Kind: "bom", ModelRevisionId: &cable, ProcurementKind: &cableKind, Quantity: &n15},
		{Kind: "bom", ModelRevisionId: &optics, ProcurementKind: &opticKind, Quantity: &n7},
		{Kind: "connection", ModelRevisionId: &cable, ProcurementKind: &cableKind, Quantity: &n4},
	}
	models := map[uuid.UUID]cm.CmdbModelRevision{
		cable:      {RevisionLabel: "7m", Specification: cm.CmdbModelSpecification{Extensions: &map[string]any{"manufacturer_part_number": "CABLE-7M", "length_m": 7.0}}},
		unselected: {RevisionLabel: "10m"},
	}
	spares, issues := materialSpares(demands, models, records)
	if len(spares) != 3 || deref(spares[0].Quantity) != 5 || deref(spares[0].LengthM) != 7 || spares[1].Item != nil || deref(spares[1].RequestedMaterialQuantity) != 6 || deref(spares[2].Quantity) != 3 {
		t.Fatalf("unexpected material balances: %+v", spares)
	}
	if info := deref(spares[0].Item.Attributes.Engineering); info["planning.inventory_role"] != "spare" || info["planning.stock_quantity"] != "5" {
		t.Fatalf("wrong CMDB input: %v", info)
	}
	if len(issues) != 1 || issues[0].Code != "MATERIAL_DEMAND_SHORTAGE" || issues[0].Count != 1 {
		t.Fatalf("missing shortage: %+v", issues)
	}
}
