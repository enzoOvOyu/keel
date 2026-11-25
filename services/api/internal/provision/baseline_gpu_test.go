package provision

import (
	"testing"
	"time"
)

func TestInventoryCoverageAndGPURequirement(t *testing.T) {
	now := time.Now().UTC()
	expected := 8
	for _, tc := range []struct {
		name, probe, wantProbe, wantState string
		required, inapplicable            bool
		expected                          *int
		gpus                              int
	}{
		{"uncollected GPU server", "not_collected", "not_collected", "mismatch", true, false, &expected, 0},
		{"confirmed missing GPUs", "empty", "empty", "mismatch", true, false, &expected, 0},
		{"partially collected GPU server", "observed", "observed", "mismatch", true, false, &expected, 7},
		{"fully collected GPU server", "observed", "observed", "passed", true, false, &expected, 8},
		{"CPU node", "not_collected", "not_applicable", "passed", false, true, nil, 0},
		{"unknown device", "not_collected", "not_collected", "passed", false, false, nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := baselineState{InstalledAt: now.Add(-time.Minute), InstalledSerial: "SN1",
				ExpectedGPU: tc.expected, GPURequired: tc.required, GPUNotApplicable: tc.inapplicable}
			got, err := evaluateBaseline(run, DiscoveryResult{Serial: "SN1", Software: map[string]string{"os": "Linux", "kernel": "6.8"},
				GPUInventoryState: tc.probe, GPU: make([]DiscoveryGPU, tc.gpus),
				Hardware: []DiscoveryHardware{{ComponentType: "memory", Slot: "DIMM0"}}}, &now)
			if err != nil || string(got.State) != tc.wantState || got.GpuInventoryState == nil ||
				string(*got.GpuInventoryState) != tc.wantProbe || got.InventoryCoverage.Counts["memory"] != 1 {
				t.Fatalf("unexpected baseline: %+v, %v", got, err)
			}
		})
	}
}
