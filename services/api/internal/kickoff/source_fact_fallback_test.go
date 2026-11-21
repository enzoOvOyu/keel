package kickoff

import (
	"testing"

	"github.com/google/uuid"
	"keel/services/api/internal/kickoff/ingestion"
	"keel/services/api/internal/kickoff/skill"
)

func TestExplicitSourceFactsSurviveUnavailableUnderstanding(t *testing.T) {
	cases := []struct {
		name, kind     string
		headers, cells []string
		expected       map[string]any
	}{
		{"compact endpoint headers", "physical_connection",
			[]string{"序号", "A设备名", "A设备端口", "B设备名", "B设备端口"},
			[]string{"1", "core-a", "21", "recorder-b", "eth1"},
			map[string]any{"endpoint_a": "core-a/21", "endpoint_b": "recorder-b/eth1"}},
		{"serial scoped placement", "rack_placement",
			[]string{"设备SN", "机架位全称", "机柜", "槽位", "U数"},
			[]string{"SERIAL-1", "cab-1-u17", "cab-1", "U17", "2"},
			map[string]any{"serial_number": "SERIAL-1", "rack_name": "cab-1", "u_start": float64(17), "u_height": float64(2)}},
		{"explicit server identity", "device",
			[]string{"Asset ID", "SN", "Model", "Server Label Name"},
			[]string{"A-1", "SERIAL-1", "Model X", "server-01"},
			map[string]any{"display_name": "server-01", "asset_type": "server", "serial_number": "SERIAL-1"}},
		{"arrival report", "engineering_evidence",
			[]string{"SN", "ETA Date", "Config", "Batch", "Stock SN"},
			[]string{"SERIAL-1", "2026-11-10", "Config X", "1", "SERIAL-2"},
			map[string]any{"source_context": true}},
		{"spare cable schedule", "engineering_evidence",
			[]string{"设备名称", "备线号", "接口类型", "设备名称", "备线号", "接口类型"},
			[]string{"core-a", "spare-01", "LC", "core-b", "spare-02", "LC"},
			map[string]any{"source_context": true}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			row := ingestion.Row{Number: 2, Headers: test.headers}
			for _, value := range test.cells {
				row.Cells = append(row.Cells, ingestion.Cell{Raw: value})
			}
			got := extractEngineering(row, uuid.New(), skill.EngineeringPlan{}, nil)
			if len(got) != 1 || got[0].Content["entity_type"] != test.kind {
				t.Fatalf("expected %s: %+v", test.kind, got)
			}
			a := got[0].Content["attributes"].(map[string]any)
			for k, value := range test.expected {
				if a[k] != value {
					t.Errorf("%s: got %v, want %v", k, a[k], value)
				}
			}
		})
	}
}
