package kickoff

import (
	"encoding/json"
	"github.com/google/uuid"
	"keel/services/api/internal/kickoff/ingestion"
	"keel/services/api/internal/kickoff/skill"
	"testing"
)

func TestEngineeringExtractionRetainsMeaningAndSeparatesGroupRows(t *testing.T) {
	headers := []string{"Segment", "Local node", "Local port", "Remote node", "Remote port", "Optic", "Length", "Fibers", "A label", "First occurrence"}
	bindings := []skill.EngineeringBinding{{Column: 1, Path: "source.group"}, {Column: 2, Path: "endpoint_a.device"}, {Column: 3, Path: "endpoint_a.port"}, {Column: 4, Path: "endpoint_b.device"}, {Column: 5, Path: "endpoint_b.port"}, {Column: 6, Path: "endpoint_a.module.model"}, {Column: 7, Path: "cable.length"}, {Column: 8, Path: "cable.fiber_core_count"}, {Column: 9, Path: "endpoint_a.label"}, {Column: 10, Path: "endpoint_a.module.first_occurrence"}}
	plan := skill.EngineeringPlan{Regions: []skill.EngineeringRegion{{Name: "links", Kind: "physical_connection", Start: 2, End: 100, Required: []int{2, 3, 4, 5}, Groups: []int{1}, Bindings: bindings}}}
	groups := map[string]string{}
	group := ingestion.Row{Number: 2, Headers: headers, Cells: []ingestion.Cell{{Raw: "Compute fabric"}}}
	if got := extractEngineering(group, uuid.New(), plan, groups); len(got) != 1 || got[0].Content["entity_type"] != "engineering_evidence" || got[0].Issue != "SOURCE_CONTEXT_REFERENCE" {
		t.Fatal("group must remain reviewable source context, not a connection")
	}
	row := ingestion.Row{Number: 3, Headers: headers}
	for _, value := range []string{"1", "node-a", "p1s0", "node-b", "p2", "optical-module", "25", "12", "printed-label", "0"} {
		row.Cells = append(row.Cells, ingestion.Cell{Raw: value, Locator: map[string]any{"kind": "xlsx", "sheet": "Links", "row": 3, "column": "A", "cell": "A3"}})
	}
	got := extractEngineering(row, uuid.New(), plan, groups)
	if len(got) != 1 {
		t.Fatal(got)
	}
	a := got[0].Content["attributes"].(map[string]any)
	sem := a["engineering"].(map[string]any)
	if a["endpoint_a"] != "node-a/p1s0" || a["source_group"] != "Compute fabric" || sem["cable.length"] != "25" || sem["endpoint_a.module.first_occurrence"] != "0" || sem["endpoint_a.label"] != "printed-label" {
		t.Fatal(a)
	}
	if a["length_mm"] != nil {
		t.Fatal("invented length unit")
	}
	if len(got[0].Content["unresolved_fields"].([]string)) != 0 {
		t.Fatal("recognized engineering fields rejected by CMDB whitelist")
	}
	if len(got[0].Evidence) < len(row.Cells) {
		t.Fatal("lost cell provenance")
	}
}

func TestWorkbookPlaceholdersStayInSourceEvidence(t *testing.T) {
	plan := skill.EngineeringPlan{Regions: []skill.EngineeringRegion{{
		Name: "links", Kind: "physical_connection", Class: "gpu", Start: 2, End: 4,
		Required: []int{1, 2, 3, 4},
		Bindings: []skill.EngineeringBinding{
			{Column: 1, Path: "endpoint_a.device"}, {Column: 2, Path: "endpoint_a.port"},
			{Column: 3, Path: "endpoint_b.device"}, {Column: 4, Path: "endpoint_b.port"},
		},
	}}}
	id := uuid.New()
	noise := ingestion.Row{Number: 2, Cells: []ingestion.Cell{{Raw: "——"}, {Raw: "#REF!"}, {Raw: "�"}, {Raw: "－"}}}
	reference := extractEngineering(noise, id, plan, nil)
	if len(reference) != 1 || reference[0].Issue != filteredAuxiliaryIssue || len(reference[0].Evidence) != 4 {
		t.Fatalf("expected source references with the original values: %+v", reference)
	}
	row := ingestion.Row{Number: 3, Cells: []ingestion.Cell{{Raw: "gpu-a"}, {Raw: "swp9"}, {Raw: "leaf-b"}, {Raw: "400G"}, {Raw: "——"}}}
	out := extractEngineering(row, id, plan, nil)
	if len(out) != 1 {
		t.Fatal(out)
	}
	a := out[0].Content["attributes"].(map[string]any)
	if a["endpoint_a"] != "gpu-a/swp9" || a["endpoint_b_device"] != "leaf-b" ||
		a["endpoint_b_port"] != nil || a["engineering_class_proposal"] != "gpu" {
		t.Fatalf("valid engineering fields or classification lost: %v", a)
	}
	for _, field := range out[0].Content["unresolved_fields"].([]string) {
		if field == "source.column_5" {
			t.Fatal("placeholder created a manual field review")
		}
	}
}

func TestSideBySideMaterialRegionsAreNotAssets(t *testing.T) {
	row := ingestion.Row{Number: 2, Headers: []string{"Material", "Quantity", "", "Device", "Quantity"}, Cells: []ingestion.Cell{{Raw: "cable"}, {Raw: "100"}, {}, {Raw: "switch"}, {Raw: "20"}}}
	plan := skill.EngineeringPlan{Regions: []skill.EngineeringRegion{
		{Name: "cables", Kind: "material_summary", Start: 2, End: 10, Required: []int{1}, Bindings: []skill.EngineeringBinding{{Column: 1, Path: "material.model"}, {Column: 2, Path: "material.quantity"}}},
		{Name: "devices", Kind: "material_summary", Start: 2, End: 10, Required: []int{4}, Bindings: []skill.EngineeringBinding{{Column: 4, Path: "material.model"}, {Column: 5, Path: "material.quantity"}}},
	}}
	out := extractEngineering(row, uuid.New(), plan, map[string]string{})
	if len(out) != 2 || out[0].Content["candidate_id"] == out[1].Content["candidate_id"] {
		t.Fatal("regions collapsed")
	}
	for _, n := range out {
		if len(n.Content["unresolved_fields"].([]string)) != 0 {
			t.Fatal("adjacent table columns became missing fields")
		}
		if n.Content["entity_type"] != "material_summary" {
			t.Fatal("quantity became device instances")
		}
	}
}

func TestEndpointHeadersUsePositionAndMergedEvidence(t *testing.T) {
	headers := []string{"设备名称", "速率", "端口号", "设备名称", "端口号", "物理端口", "Vendor Cable Length"}
	row := ingestion.Row{Number: 3, Headers: headers}
	for i, raw := range []string{"", "400G", "p2", "switch-a", "20", "swp20s0", "5M"} {
		row.Cells = append(row.Cells, ingestion.Cell{Raw: raw, Locator: map[string]any{"sheet": "Links", "cell_range": string(rune('A'+i)) + "3"}})
	}
	row.Cells[0].MergeAnchor = &ingestion.Cell{Raw: "node-a", Locator: map[string]any{"sheet": "Links", "cell_range": "A2"}}
	got := extractEngineering(row, uuid.New(), skill.EngineeringPlan{}, nil)
	if len(got) != 1 {
		t.Fatalf("expected one connection, got %d", len(got))
	}
	a := got[0].Content["attributes"].(map[string]any)
	if a["endpoint_a"] != "node-a/p2" || a["endpoint_b"] != "switch-a/swp20s0" || a["length_mm"] != float64(5000) {
		t.Fatalf("wrong engineering values: %v", a)
	}
	for _, field := range got[0].Content["field_evidence"].([]map[string]any) {
		if field["field_path"] == "engineering.endpoint_a.device" &&
			field["resolved_locator"].(map[string]any)["cell_range"] == "A2" {
			return
		}
	}
	t.Fatal("merged name must link to the source anchor")
}

func TestExplicitConnectionHeadersOverrideRateAndRetainLocalReference(t *testing.T) {
	row := ingestion.Row{Number: 2, Headers: []string{"Device No", "Device Rack", "Rack Unit", "Network Type", "A Side Port Number", "Z Side Device Name", "Z Side Port Name", "Estimated length"}}
	for _, raw := range []string{"7", "rack-a", "U12", "400G", "p1", "switch-a", "swp1", "3m"} {
		row.Cells = append(row.Cells, ingestion.Cell{Raw: raw})
	}
	old := skill.EngineeringPlan{Regions: []skill.EngineeringRegion{{
		Kind: "physical_connection", Start: 2, End: 2, Bindings: []skill.EngineeringBinding{
			{Column: 4, Path: "endpoint_a.port"}, {Column: 1, Path: "endpoint_a.device"},
		},
	}}}
	got := extractEngineering(row, uuid.New(), old, nil)
	a := got[0].Content["attributes"].(map[string]any)
	engineering := a["engineering"].(map[string]any)
	if a["endpoint_a"] != nil || a["endpoint_a_port"] != "p1" || a["length_mm"] != nil ||
		engineering["endpoint_a.device_reference"] != "7" || engineering["endpoint_a.rack"] != "rack-a" {
		t.Fatalf("a local reference or estimate was treated as a confirmed field: %v", a)
	}
	sources := newWorkbookSources()
	sources.devicesAtSlot.add("rack-a|12", "node-a", map[string]any{"field_path": "engineering.device.name"})
	patch, _ := sources.merge(workbookRecord{kind: "physical_connection", attrs: a, data: engineering})
	if patch.Attrs["endpoint_a"] != "node-a/p1" {
		t.Fatalf("exact workbook position was not joined: %v", patch)
	}
	sources.devicesAtSlot.add("rack-a|12", "node-b", map[string]any{"field_path": "engineering.device.name"})
	patch, _ = sources.merge(workbookRecord{kind: "physical_connection", attrs: a, data: engineering})
	if patch.Attrs["endpoint_a"] != nil {
		t.Fatal("ambiguous slot acquired an identity")
	}

	inventory := ingestion.Row{
		Number:  2,
		Headers: []string{"设备名称", "设备型号", "机柜编号", "机柜U位"},
		Cells:   []ingestion.Cell{{}, {Raw: "Model A"}, {Raw: "rack-a"}, {Raw: "12U"}},
	}
	id := uuid.New()
	extracted := extractEngineering(inventory, id, skill.EngineeringPlan{}, nil)
	if len(extracted) != 1 || extracted[0].Content["entity_type"] != "device" {
		t.Fatalf("explicit unnamed planning record was lost: %v", extracted)
	}
	record := extracted[0].Content
	values := record["attributes"].(map[string]any)
	sources = newWorkbookSources()
	sources.collect(workbookRecord{id: id, kind: "device", attrs: values, data: values["engineering"].(map[string]any), fields: record["field_evidence"].([]map[string]any)})
	patch, _ = sources.merge(workbookRecord{kind: "physical_connection", attrs: a, data: engineering})
	if patch.Engineering["endpoint_a.device_candidate_id"] != id.String() || patch.Attrs["endpoint_a"] != nil {
		t.Fatalf("an explicitly placed but unnamed device needs a traceable candidate, got %v", patch)
	}
}

func TestMergedEndpointReferenceRetainsTypedPlanningDeviceWithoutModel(t *testing.T) {
	inventory := ingestion.Row{
		Number:  23,
		Headers: []string{"设备名称", "设备类型", "设备型号", "机柜编号", "机柜U位", "设备角色"},
		Cells: []ingestion.Cell{{}, {Raw: "server"}, {}, {Raw: "rack-c"}, {
			Raw: "U3", Locator: map[string]any{"sheet": "Inventory", "cell_range": "E23"},
		}, {Raw: "Manager"}},
	}
	id := uuid.New()
	extracted := extractEngineering(inventory, id, skill.EngineeringPlan{}, nil)
	if len(extracted) != 1 || extracted[0].Content["entity_type"] != "device" {
		t.Fatalf("lost the explicitly placed device: %v", extracted)
	}
	record := extracted[0].Content
	attrs := record["attributes"].(map[string]any)
	engineering := attrs["engineering"].(map[string]any)
	if attrs["asset_type"] != "server" || attrs["display_name"] != nil || attrs["model_name"] != nil || engineering["device.role"] != "Manager" {
		t.Fatalf("unexpected inventory values: %v", attrs)
	}
	sources := newWorkbookSources()
	sources.collect(workbookRecord{id: id, kind: "device", attrs: attrs, data: engineering, fields: record["field_evidence"].([]map[string]any)})

	connection := ingestion.Row{
		Number:  3,
		Headers: []string{"Device No", "Device Type", "Device Rack", "Rack Unit", "A Side Port Number", "Z Side Device Name", "Port Number"},
		Cells:   []ingestion.Cell{{}, {}, {}, {}, {Raw: "p2"}, {Raw: "switch-a"}, {Raw: "swp7"}},
	}
	for i, value := range []string{"1", "Manager", "rack-c", "U3"} {
		connection.Cells[i].MergeAnchor = &ingestion.Cell{Raw: value, Locator: map[string]any{
			"sheet": "Links", "cell_range": string(rune('A'+i)) + "2",
		}}
	}
	extracted = extractEngineering(connection, uuid.New(), skill.EngineeringPlan{}, nil)
	record = extracted[0].Content
	attrs = record["attributes"].(map[string]any)
	engineering = attrs["engineering"].(map[string]any)
	link := workbookRecord{kind: "physical_connection", attrs: attrs, data: engineering, fields: record["field_evidence"].([]map[string]any)}
	categoryEvidence := link.evidence("endpoint_a.device_category")
	if engineering["endpoint_a.device_category"] != "Manager" || categoryEvidence == nil ||
		categoryEvidence["resolved_locator"].(map[string]any)["cell_range"] != "B2" {
		t.Fatalf("missing the device type or its merge anchor: %v", record)
	}
	patch, _ := sources.merge(link)
	if patch.Engineering["endpoint_a.device_candidate_id"] != id.String() || patch.Attrs["endpoint_a"] != nil {
		t.Fatalf("expected a candidate reference with no invented hostname: %v", patch)
	}
	connection.Cells[4] = ingestion.Cell{MergeAnchor: &ingestion.Cell{Raw: "p1"}}
	extracted = extractEngineering(connection, uuid.New(), skill.EngineeringPlan{}, nil)
	if extracted[0].Content["attributes"].(map[string]any)["endpoint_a_port"] != nil {
		t.Fatal("an inherited device group must not supply a physical port")
	}
}

func TestPrintedEndpointPortUsesOnlyItsExactSourceLabel(t *testing.T) {
	row := ingestion.Row{Number: 2, Headers: []string{"Device No", "A Side Port Number", "Z Side Device Name", "Z Side Port Name", "Server Label Name", "A Side Lable Name"}}
	for _, raw := range []string{"7", "", "switch-a", "swp1", "node-a-", "node-a-eth0"} {
		row.Cells = append(row.Cells, ingestion.Cell{Raw: raw})
	}
	for _, tc := range []struct{ label, want string }{{"node-a-eth0", "node-a-/eth0"}, {"node-a-400G-1", ""}, {"node-a-400G", ""}, {"node-b-eth0", ""}} {
		row.Cells[5].Raw = tc.label
		got := extractEngineering(row, uuid.New(), skill.EngineeringPlan{}, nil)
		a := got[0].Content["attributes"].(map[string]any)
		if textField(a, "endpoint_a") != tc.want || a["endpoint_b"] != "switch-a/swp1" {
			t.Fatalf("unexpected endpoint for %q: %v", tc.label, a)
		}
	}
}

func TestMissingIdentityDoesNotDiscardRecognizedModel(t *testing.T) {
	row := ingestion.Row{Number: 2, Headers: []string{"Name", "Model"}, Cells: []ingestion.Cell{{}, {Raw: "Known family"}}}
	plan := skill.EngineeringPlan{Regions: []skill.EngineeringRegion{{Name: "inventory", Kind: "device", Start: 2, End: 10, Required: []int{1}, Bindings: []skill.EngineeringBinding{{Column: 1, Path: "device.name"}, {Column: 2, Path: "device.model"}}}}}
	out := extractEngineering(row, uuid.New(), plan, map[string]string{})
	if len(out) != 1 || out[0].Content["attributes"].(map[string]any)["model_name"] != "Known family" {
		t.Fatal("missing identity erased recognized engineering data")
	}
}

func TestNamingLocationRequiresConfirmationAndKeepsExplicitColumns(t *testing.T) {
	plan := skill.EngineeringPlan{Regions: []skill.EngineeringRegion{{Name: "inventory", Kind: "device", Start: 2, End: 20, Required: []int{1}, Bindings: []skill.EngineeringBinding{{Column: 1, Path: "device.name"}, {Column: 2, Path: "location.rack"}, {Column: 3, Path: "location.u_start"}}, NamingRules: []skill.NamingRule{{Column: 1, Pattern: `(?i)(?P<rack>[a-z][0-9]{2})[-_]?u(?P<u_start>[0-9]+)`, Description: "机柜字母编号后接 u 和起始U位"}}}}}
	row := ingestion.Row{Number: 2, Headers: []string{"Device", "Rack", "U"}, Cells: []ingestion.Cell{{Raw: "site-a07u18-gpu-01", Locator: map[string]any{"kind": "xlsx", "sheet": "Inventory", "row": 2, "column": "A", "cell": "A2"}}, {}, {}}}
	got := extractEngineering(row, uuid.New(), plan, map[string]string{})
	if len(got) != 1 {
		t.Fatal(got)
	}
	raw := marsh(got[0].Content)
	v := reviewCandidate{Resolution: map[string]any{}}
	if err := json.Unmarshal(raw, &v.Content); err != nil {
		t.Fatal(err)
	}
	if attributes(v)["rack_name"] != nil || attributes(v)["u_start"] != nil || !pendingNamingInference(v) {
		t.Fatal("inference became fact before confirmation", v.Content)
	}
	confirmNamingInference(&v)
	if pendingNamingInference(v) || attributes(v)["rack_name"] != "a07" || attributes(v)["u_start"] != float64(18) {
		t.Fatal(v.Content)
	}
	row.Cells[1].Raw = "explicit-rack"
	row.Cells[2].Raw = "24"
	got = extractEngineering(row, uuid.New(), plan, map[string]string{})
	attrs := got[0].Content["attributes"].(map[string]any)
	if attrs["rack_name"] != "explicit-rack" || attrs["u_start"] != float64(24) || attrs["inference_proposals"] != nil {
		t.Fatal("naming overrode direct evidence", attrs)
	}
}

func TestEngineeringExtractionKeepsExplicitInterfaceBindingAndAddress(t *testing.T) {
	row := ingestion.Row{Number: 2, Headers: []string{"Switch", "Interface", "Kind", "Purpose", "Port", "IP"}}
	var bindings []skill.EngineeringBinding
	paths := []string{"device.name", "interface.name", "interface.kind", "interface.purpose", "interface.port", "interface.address"}
	for i, raw := range []string{"switch-a", "mgmt0", "physical", "management", "p1", "192.0.2.20/24"} {
		row.Cells = append(row.Cells, ingestion.Cell{Raw: raw})
		bindings = append(bindings, skill.EngineeringBinding{Column: i + 1, Path: paths[i]})
	}
	plan := skill.EngineeringPlan{Regions: []skill.EngineeringRegion{{Name: "interfaces", Kind: "interface", Start: 2, End: 2, Bindings: bindings}}}
	items := extractEngineering(row, uuid.New(), plan, nil)
	if len(items) != 1 || items[0].Content["entity_type"] != "interface" || items[0].State != "suggested" {
		t.Fatal(items)
	}
	v := reviewCandidate{Content: items[0].Content}
	a := attributes(v)
	details := reviewedImportDetails(v)
	if a["display_name"] != "switch-a" || a["port_name"] != "p1" || a["network_purpose"] != "management" ||
		details.Engineering["management_ip"] != "192.0.2.20/24" || details.Engineering["management_interface"] != "mgmt0" {
		t.Fatal(a, details)
	}
}
