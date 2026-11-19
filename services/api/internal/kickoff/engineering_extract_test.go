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
