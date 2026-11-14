package flows

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNativeDraftValidation(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value any
		valid bool
	}{
		{"native valid", []any{map[string]any{"constraints": nil, "warnings": []any{}}}, true},
		{"native invalid", []any{map[string]any{"constraints": "Unknown task type"}}, false},
		{"error", map[string]any{"errors": []any{"missing task"}}, false},
		{"invalid response", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := validFlowValidation(tc.value); got != tc.valid {
				t.Fatalf("validation=%v want=%v", got, tc.valid)
			}
		})
	}
}

func TestChartKeepsProjectScope(t *testing.T) {
	for _, source := range []string{"Executions", "Logs"} {
		raw, _ := json.Marshal(map[string]any{"chart": "id: scoped\ntype: io.kestra.plugin.core.dashboard.chart.TimeSeries\ndata:\n  type: io.kestra.plugin.core.dashboard.data." + source + "\n", "globalFilter": map[string]any{"filters": []any{map[string]any{"field": "namespace", "operation": "EQUALS", "value": "foreign"}}}})
		scoped, err := scopeChart(raw, "own")
		if err != nil || strings.Contains(string(scoped), "foreign") || !strings.Contains(string(scoped), `"value":"own"`) {
			t.Fatalf("chart scope: %s %v", scoped, err)
		}
	}
}
