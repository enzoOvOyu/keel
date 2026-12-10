package kickoff

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

func TestPlanningBOMRecognizesColumnOrderAndRows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "network.csv")
	body := "项目\n本次设备清单\n设备型号,角色,Part Number,采购数量\nNVIDIA SN5610,Leaf,SKU-1,2\n合计,,,2\n型号,数量\nNVIDIA SN2201,1.5\n物料类型,料号,数量\n线缆,MFP7E30-N007,\"1,200\"\n"
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	var rows []planningBOMRow
	err := readPlanningBOMBlocks(t.Context(), path, "network.csv", func(block planningBOMBlock) error {
		rows = append(rows, extractBOMBlock(block, nil)...)
		return nil
	})
	if err != nil || len(rows) != 3 || rows[0].Row != 4 || rows[0].SKU != "SKU-1" || rows[0].Quantity != 2 ||
		rows[1].Row != 7 || rows[1].Quantity != 0 || rows[2].Row != 9 || rows[2].Quantity != 1200 || rows[2].Model != "MFP7E30-N007" {
		t.Fatalf("unexpected BOM rows: %+v (%v)", rows, err)
	}
	if purpose, role := bomDeviceRole("network", "switch", rows[0].Role, ""); purpose != "compute" || role != "leaf" {
		t.Fatalf("compute switch role is wrong: %s %s", purpose, role)
	}
	if purpose, _ := bomDeviceRole("network", "switch", "", ""); purpose != "" {
		t.Fatal("no role evidence must leave the network switch pending")
	}
}

func TestPlanningBOMUsesSourceCellsAndKeepsUnconfirmedQuantity(t *testing.T) {
	block := planningBOMBlock{BOMBlock: skill.BOMBlock{
		Sheet: "订单", First: 3,
		Rows: []skill.BOMRow{
			{Number: 2, Cells: map[int]string{1: "Spine 汇聚"}},
			{Number: 3, Cells: map[int]string{1: "招标 NVIDIA QM9700 · 北向", 3: "14 台", 4: "89"}},
			{Number: 4, Cells: map[int]string{1: "SN2201", 3: "2", 4: "4"}},
			{Number: 5, Cells: map[int]string{1: "QM9700", 2: "合计", 3: "99"}},
		},
	}}
	rows := extractBOMBlock(block, []skill.BOMLine{
		{Row: 2, ModelColumn: 1},
		{Row: 3, ModelColumn: 1, QuantityColumn: 3, Designation: "NVIDIA QM9700", Role: "spine", RoleEvidence: skill.BOMCellRef{Row: 2, Column: 1}},
		{Row: 4, ModelColumn: 1, Designation: "invented", Role: "leaf", RoleEvidence: skill.BOMCellRef{Row: 6, Column: 1}},
		{Row: 5, ModelColumn: 1, QuantityColumn: 3},
		{Row: 11, ModelColumn: 1, QuantityColumn: 4},
	})
	if len(rows) != 2 || rows[0].Model != "NVIDIA QM9700" || rows[0].Quantity != 14 || rows[0].Role != "spine" ||
		rows[1].Model != "SN2201" || rows[1].Quantity != 0 || rows[1].Role != "" {
		t.Fatalf("wrong BOM evidence reconciliation: %+v", rows)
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

func TestPlanningBOMServiceRequiresSourceLabel(t *testing.T) {
	b := planningBOMBlock{BOMBlock: skill.BOMBlock{First: 1, Rows: []skill.BOMRow{
		{Number: 1, Cells: map[int]string{1: "DDN fixture", 2: "Data Lake"}},
		{Number: 2, Cells: map[int]string{1: "VAST fixture", 2: "Storage"}},
	}}}
	rows := extractBOMBlock(b, []skill.BOMLine{
		{Row: 1, ModelColumn: 1, ServiceLabel: "Data Lake", ServiceEvidence: skill.BOMCellRef{Row: 1, Column: 2}},
		{Row: 2, ModelColumn: 1, ServiceLabel: "CMX", ServiceEvidence: skill.BOMCellRef{Row: 2, Column: 2}},
	})
	if len(rows) != 2 || rows[0].Service != "data_lake" || rows[1].Service != "" {
		t.Fatal(rows)
	}
}

func TestPlanningBOMRetainsIndependentModelPartAndConfiguration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "variants.csv")
	if err := os.WriteFile(path, []byte("型号,料号,型号配置,数量\nSN2201,920-9N110-00R1-NC0,DC,2\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var rows []planningBOMRow
	err := readPlanningBOMBlocks(t.Context(), path, "variants.csv", func(block planningBOMBlock) error { rows = append(rows, extractBOMBlock(block, nil)...); return nil })
	if err != nil || len(rows) != 1 || rows[0].Model != "SN2201" || rows[0].SKU != "920-9N110-00R1-NC0" || rows[0].Configuration != "DC" {
		t.Fatalf("source identity lost: %+v (%v)", rows, err)
	}
}
