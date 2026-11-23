package kickoff

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"keel/services/api/internal/kickoff/ingestion"
	"keel/services/api/internal/kickoff/skill"
)

func TestWorkbookConvertsMergedElevationToBottomU(t *testing.T) {
	row := func(number int, values ...string) ingestion.Row {
		r := ingestion.Row{Section: "落位图", Number: number}
		for _, value := range values {
			r.Cells = append(r.Cells, ingestion.Cell{Raw: value})
		}
		return r
	}
	state := map[string]string{}
	extractEngineering(row(1, "Rack Power", "", "A10", "", "PSU", "Rack Power", "", "A01", "", "PSU"), uuid.New(), skill.EngineeringPlan{}, state)
	sources := newWorkbookSources()
	elevations := []struct {
		row    ingestion.Row
		merged any
	}{
		{row(14, "", "40", "HDD-01 (4U)", "40"), []string{"C14:C17"}},
		{row(7, "", "", "", "", "", "", "47", "PB-EW-SP-10", "47"), []any{"H7:H8"}},
	}
	for _, input := range elevations {
		input.row.Metadata = map[string]any{"merged_ranges": input.merged}
		for _, entry := range extractEngineering(input.row, uuid.New(), skill.EngineeringPlan{}, state) {
			var attrs map[string]any
			if err := json.Unmarshal(marsh(entry.Content["attributes"]), &attrs); err != nil {
				t.Fatal(err)
			}
			sources.collect(workbookRecord{
				attrs: attrs, data: attrs["engineering"].(map[string]any),
				fields: entry.Content["field_evidence"].([]map[string]any),
			})
		}
	}
	for _, tc := range []struct {
		rack, label, path       string
		oldStart, height, start float64
	}{
		{"A10", "HDD-01", "location.original_label", 40, 4, 37},
		{"a01-", "PB-EW-SP 10", "device.role", 47, 2, 46},
	} {
		device := workbookRecord{kind: "device", attrs: map[string]any{
			"rack_name": tc.rack, "u_start": tc.oldStart, "u_height": tc.height,
		}, data: map[string]any{tc.path: tc.label}}
		patch, ok := sources.merge(device)
		if !ok || patch.Attrs["u_start"] != tc.start || len(patch.Evidence) != 2 {
			t.Fatalf("%s: %+v", tc.label, patch)
		}
		locator := patch.Evidence[1]["resolved_locator"].(map[string]any)
		if locator["sheet"] != "落位图" || locator["cell_range"] == "" {
			t.Fatalf("missing merge evidence: %v", locator)
		}
		device.attrs["u_start"] = float64(10)
		if conflict, _ := sources.merge(device); conflict.Attrs["u_start"] != nil {
			t.Fatalf("overwrote conflicting explicit U: %+v", conflict)
		}
	}
}

func TestWorkbookSeparatesRouteEstimatesFromCables(t *testing.T) {
	headers := []string{"点位", "区域", "地图行", "地图列", "估算", "路径编号", "A端", "Z端", "路线", "估算"}
	values := []string{"A01", "A", "7", "8", "30", "1", "B01", "B11", "同列直达", "14.6"}
	row := ingestion.Row{Headers: headers, Number: 2}
	for _, v := range values {
		row.Cells = append(row.Cells, ingestion.Cell{Raw: v})
	}
	out := extractEngineering(row, uuid.New(), skill.EngineeringPlan{}, nil)
	if len(out) != 2 {
		t.Fatalf("records: %d, want grid point and route estimate", len(out))
	}
	for _, record := range out {
		if record.Content["entity_type"] != "engineering_evidence" {
			t.Fatal(record.Content)
		}
		a := record.Content["attributes"].(map[string]any)["engineering"].(map[string]any)
		if a["source.record_kind"] == "route_estimate" && a["route.estimated_length"] != "14.6" {
			t.Fatal(a)
		}
	}
}

func TestWorkbookLengthRequiresMatchingMetricSpecification(t *testing.T) {
	records := newWorkbookSources()
	evidence := map[string]any{"field_path": "engineering.material.length", "project_evidence_ref": uuid.NewString()}
	records.collect(workbookRecord{kind: "material_summary", attrs: map[string]any{"engineering_units": map[string]any{"material.length": "m"}},
		data: map[string]any{"source.record_kind": "material_bill", "material.model": "cable A", "material.length": "15"}, fields: []map[string]any{evidence}})
	conn := workbookRecord{kind: "physical_connection", attrs: map[string]any{}, data: map[string]any{"cable.model": "cable A", "cable.length": "15.0"}}
	p, ok := records.merge(conn)
	if !ok || p.Attrs["length_mm"] != 15000.0 || len(p.Evidence) != 1 || p.Evidence[0]["project_evidence_ref"] != evidence["project_evidence_ref"] {
		t.Fatalf("merge = %#v", p)
	}
	conn.attrs["length_mm"] = 12000.0
	if _, ok = records.merge(conn); ok {
		t.Fatal("overwrote an explicit length")
	}
}

func TestWorkbookCarriesExplicitNVL72RackScale(t *testing.T) {
	const path = "location.planned_rack_height_u"
	row := func(number int, values ...string) ingestion.Row {
		r := ingestion.Row{Section: "Elevation", Number: number}
		for _, value := range values {
			r.Cells = append(r.Cells, ingestion.Cell{Raw: value})
		}
		return r
	}
	state := map[string]string{}
	extractEngineering(row(60, "Rack Power", "", "B03\nGB03", "", "PSU"), uuid.New(), skill.EngineeringPlan{}, state)
	results := extractEngineering(row(61, "", "52", "", "52", ""), uuid.New(), skill.EngineeringPlan{}, state)
	sources := newWorkbookSources()
	for _, result := range results {
		attributes := result.Content["attributes"].(map[string]any)
		sources.collect(workbookRecord{
			attrs: attributes, data: attributes["engineering"].(map[string]any),
			fields: result.Content["field_evidence"].([]map[string]any),
		})
	}
	device := workbookRecord{kind: "device", attrs: map[string]any{"asset_type": "rack_scale_system", "rack_name": "B03"}}
	merged, _ := sources.merge(device)
	if merged.Engineering[path] != "52" || merged.Units[path] != "U" || len(merged.Evidence) != 1 {
		t.Fatalf("missing source-backed scale: %#v", merged)
	}
	device.attrs["asset_type"] = "server"
	if ordinary, _ := sources.merge(device); ordinary.Engineering[path] != nil {
		t.Fatalf("ordinary device consumed NVL72 scale: %#v", ordinary)
	}
}

func TestWorkbookMergesOnlyEvidencedRackAliases(t *testing.T) {
	record := func(name, alternate, room string) workbookRecord {
		proof := func(value string) map[string]any {
			return map[string]any{"field_path": "engineering.location.rack", "source_kind": "project_file",
				"raw_value": value, "normalized_value": value, "project_evidence_ref": uuid.NewString()}
		}
		r := workbookRecord{kind: "device", attrs: map[string]any{"rack_name": name},
			data: map[string]any{"location.rack": name, "location.room_code": room}, fields: []map[string]any{proof(name)}}
		if alternate != "" {
			r.fields = append(r.fields, proof(alternate))
		}
		return r
	}
	for _, tc := range []struct {
		name, input, other, canonical, room string
		want                                string
	}{
		{"same cabinet across worksheets", "a10-", "a10", "A10", "room1", "A10"},
		{"arbitrary cabinet label", "edge-rack-23-", "edge-rack-23", "EDGE-RACK-23", "room1", "EDGE-RACK-23"},
		{"different rooms", "a10-", "a10", "A10", "room2", ""},
		{"no alias evidence", "a10-", "", "A10", "room1", ""},
		{"different cabinet numbers", "a10-", "a11", "A10", "room1", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newWorkbookSources()
			r := record(tc.input, tc.other, "room1")
			b.collectRackAliases(record(tc.canonical, "", tc.room))
			b.collectRackAliases(r)
			patch, updated := b.merge(r)
			if got := textField(patch.Attrs, "rack_name"); got != tc.want || updated != (tc.want != "") {
				t.Fatalf("rack alias = %q, want %q", got, tc.want)
			}
			if updated && (patch.Engineering["location.rack"] != tc.want || len(patch.Evidence) != 2 || r.fields[0]["raw_value"] != tc.input) {
				t.Fatalf("rack evidence lost: %#v", patch)
			}
		})
	}
}
