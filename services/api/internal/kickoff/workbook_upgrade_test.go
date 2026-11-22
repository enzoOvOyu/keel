package kickoff

import (
	"testing"

	"github.com/google/uuid"
	"keel/services/api/internal/kickoff/ingestion"
	"keel/services/api/internal/kickoff/skill"
)

func TestWorkbookTypedIdentityRetainsProofAndDoesNotGuess(t *testing.T) {
	b := newWorkbookSources()
	node := uuid.New()
	b.collect(workbookRecord{id: node, kind: "device", attrs: map[string]any{"display_name": "host-01"}, data: map[string]any{
		"device.customer_asset_id": "AS-01", "device.serial_number": "S001", "device.guid": "AABB",
	}, fields: []map[string]any{{"field_path": "engineering.device.name", "project_evidence_ref": uuid.NewString(), "resolved_locator": map[string]any{"sheet": "Inventory", "cell_range": "A2"}}}})
	record := workbookRecord{id: uuid.New(), kind: "physical_connection", attrs: map[string]any{"endpoint_a_port": "p1"}, data: map[string]any{
		"endpoint_a.asset_number": "AS-01", "endpoint_a.guid": "aabb",
	}}
	patch, _ := b.merge(record)
	if patch.Attrs["endpoint_a"] != "host-01/p1" || patch.Engineering["endpoint_a.device_candidate_id"] != node.String() || len(patch.Evidence) == 0 {
		t.Fatalf("typed identity was not preserved: %+v", patch)
	}
	record.data["endpoint_a.serial_number"] = "S002"
	patch, _ = b.merge(record)
	if patch.Attrs["endpoint_a"] != nil || patch.Engineering["endpoint_a.identity_conflict"] != true {
		t.Fatalf("contradicting serial should prevent inference: %+v", patch)
	}
	record.attrs["endpoint_a_device"] = "host-01"
	delete(record.data, "endpoint_a.asset_number")
	delete(record.data, "endpoint_a.guid")
	patch, _ = b.merge(record)
	if patch.Engineering["endpoint_a.identity_conflict"] != true || patch.Engineering["endpoint_a.device_candidate_id"] != nil {
		t.Fatalf("same name must not override an unmatched serial: %+v", patch)
	}
}

func TestWorkbookConnectionCanonicalPairsAndBreakoutChannels(t *testing.T) {
	document := uuid.New()
	left, right, third := uuid.NewString(), uuid.NewString(), uuid.NewString()
	record := func(a, b, aPort, bPort, channel string) workbookRecord {
		return workbookRecord{id: uuid.New(), document: document, kind: "physical_connection", attrs: map[string]any{
			"endpoint_a_port": aPort, "endpoint_b_port": bPort,
		}, data: map[string]any{"endpoint_a.device_candidate_id": a, "endpoint_b.device_candidate_id": b, "endpoint_a.breakout_channel": channel}}
	}
	rows := []workbookRecord{record(left, right, "p1", "p2", ""), record(right, left, "p2", "p1", ""),
		record(left, right, "p3", "p4", "1"), record(left, third, "p3", "p4", "2"), record(left, third, "p3", "p5", "1")}
	patches := make([]workbookPatch, len(rows))
	for i := range rows {
		patches[i].Engineering = map[string]any{}
	}
	reconcileWorkbookConnections(rows, patches, map[uuid.UUID]*workbookSources{document: newWorkbookSources()})
	if patches[1].Engineering["connection.duplicate_of"] != rows[0].id.String() {
		t.Fatalf("reversed pair should point at the retained record: %+v", patches)
	}
	if patches[3].Engineering["connection.validation"] != nil ||
		patches[2].Engineering["connection.validation"] != "multiple_peers" ||
		patches[4].Engineering["connection.validation"] != "multiple_peers" {
		t.Fatalf("breakout channels must remain distinct: %+v", patches)
	}
}

func TestSecondaryTableUnderNativeHeadersIsStillInterpreted(t *testing.T) {
	headers := []string{"A side device name", "A side port name", "Z side device name", "Z side port name"}
	row := ingestion.Row{Number: 22, Headers: headers}
	for _, value := range []string{"", "", "", "", "server-a", "p1", "switch-a", "swp1"} {
		row.Cells = append(row.Cells, ingestion.Cell{Raw: value})
	}
	if !outsideNativeLayout(row, nativeSourceColumns(headers)) {
		t.Fatal("secondary row was skipped")
	}
	plan := skill.EngineeringPlan{Regions: []skill.EngineeringRegion{{Name: "secondary", Kind: "physical_connection", Start: 22, End: 22, Bindings: []skill.EngineeringBinding{
		{Column: 5, Path: "endpoint_a.device"}, {Column: 6, Path: "endpoint_a.port"}, {Column: 7, Path: "endpoint_b.device"}, {Column: 8, Path: "endpoint_b.port"},
	}}}}
	got := extractEngineering(row, uuid.New(), plan, nil)
	if len(got) != 1 || got[0].Content["entity_type"] != "physical_connection" {
		t.Fatalf("secondary region not interpreted: %+v", got)
	}
}

func TestWorkbookRepeatedCableCombinesComplementaryEvidence(t *testing.T) {
	doc, left, right := uuid.New(), uuid.NewString(), uuid.NewString()
	link := func(path, value string) workbookRecord {
		return workbookRecord{id: uuid.New(), document: doc, kind: "physical_connection", attrs: map[string]any{"endpoint_a_port": "swp1", "endpoint_b_port": "eth1"},
			data:   map[string]any{"endpoint_a.device_candidate_id": left, "endpoint_b.device_candidate_id": right, path: value},
			fields: []map[string]any{{"field_path": "engineering." + path, "project_evidence_ref": uuid.NewString()}}}
	}
	rows := []workbookRecord{link("cable.model", "AOC-25"), link("cable.speed", "100G")}
	patches := []workbookPatch{{Engineering: map[string]any{}}, {Engineering: map[string]any{}}}
	reconcileWorkbookConnections(rows, patches, map[uuid.UUID]*workbookSources{doc: newWorkbookSources()})
	if patches[0].Engineering["connection.validation"] != nil || patches[0].Engineering["cable.speed"] != "100G" ||
		len(patches[0].Evidence) != 1 || patches[1].Engineering["connection.duplicate_of"] != rows[0].id.String() {
		t.Fatalf("complementary details did not merge: %+v", patches)
	}
}

func TestWorkbookPortNumberSurvivesAnAdjacentConnectorCode(t *testing.T) {
	row := ingestion.Row{Number: 2, Headers: []string{"设备名称", "端口号", "设备名称", "端口", "端口编号"},
		Cells: []ingestion.Cell{{Raw: "leaf-01"}, {Raw: "M0/0/0"}, {Raw: "oob-01"}, {Raw: "47"}, {Raw: "RJ45"}}}
	result := extractEngineering(row, uuid.New(), skill.EngineeringPlan{}, nil)
	if len(result) != 1 || result[0].Content["attributes"].(map[string]any)["endpoint_b"] != "oob-01/47" {
		t.Fatalf("connector code replaced a printed port number: %+v", result)
	}
}

func TestWorkbookKeepsUnqualifiedIdentityBetweenEndpointBlocksAsEvidence(t *testing.T) {
	row := ingestion.Row{Number: 2, Headers: []string{"设备名称", "端口号", "资产编码", "设备名称", "端口"},
		Cells: []ingestion.Cell{{Raw: "leaf-01"}, {Raw: "p1"}, {Raw: "shared-code"}, {Raw: "spine-01"}, {Raw: "p2"}}}
	result := extractEngineering(row, uuid.New(), skill.EngineeringPlan{}, nil)
	if len(result) != 1 {
		t.Fatalf("expected one connection, got %d", len(result))
	}
	attrs := result[0].Content["attributes"].(map[string]any)
	values := attrs["engineering"].(map[string]any)
	if attrs["endpoint_a"] != "leaf-01/p1" || attrs["endpoint_b"] != "spine-01/p2" ||
		values["source.unscoped_asset_number"] != "shared-code" || values["endpoint_a.asset_number"] != nil ||
		values["endpoint_b.asset_number"] != nil {
		t.Fatalf("incorrect endpoint ownership: %+v", attrs)
	}
	row.Headers[2] = "本端资产编码"
	bindings := endpointColumnBindings(row.Headers)
	if left := bindings["endpoint_a.asset_number"]; len(left) != 1 || left[0].Column != 3 {
		t.Fatalf("explicitly qualified identity was lost: %+v", bindings)
	}
	row.Headers[2] = "资产编码"
	row.Headers = append(row.Headers, "资产编码")
	bindings = endpointColumnBindings(row.Headers)
	if len(bindings["endpoint_a.asset_number"]) != 1 || len(bindings["endpoint_b.asset_number"]) != 1 {
		t.Fatalf("paired identity columns were lost: %+v", bindings)
	}
}

func TestTypedInventoryRetainsPlannedDevicesWithoutAProcuredModel(t *testing.T) {
	row := ingestion.Row{Number: 2, Headers: []string{"Asset ID", "SN", "Model", "Server Label Name", "Rack Number", "Customer Rack Name", "Rack UnitU"},
		Cells: []ingestion.Cell{{}, {}, {}, {Raw: "compute-01"}, {Raw: "DC-A01"}, {Raw: "DC-A01-1"}, {Raw: "14U-"}}}
	result := extractEngineering(row, uuid.New(), skill.EngineeringPlan{}, nil)
	if len(result) != 1 {
		t.Fatalf("expected one source device, got %+v", result)
	}
	a := result[0].Content["attributes"].(map[string]any)
	if result[0].Content["entity_type"] != "device" || a["asset_type"] != "server" || a["display_name"] != "compute-01" || a["model_name"] != nil || a["u_start"] != float64(14) {
		t.Fatalf("lost qualified source facts: %+v", a)
	}
}
