package provision

import (
	"fmt"
	"strings"
	"testing"
	"time"

	c "keel/services/api/internal/cmdbclient"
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
		{"incomplete scan with expected count", "not_collected", "not_collected", "mismatch", true, false, &expected, 8},
		{"CPU node", "not_collected", "not_applicable", "passed", false, true, nil, 0},
		{"unknown device", "not_collected", "not_collected", "passed", false, false, nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := baselineState{InstalledAt: now.Add(-time.Minute), InstalledSerial: "SN1",
				ExpectedGPU: tc.expected, GPURequired: tc.required, GPUNotApplicable: tc.inapplicable}
			gpus := make([]DiscoveryGPU, tc.gpus)
			for i := range gpus {
				gpus[i].UUID = fmt.Sprintf("GPU-%08x-0000-0000-0000-000000000001", i)
			}
			got, err := evaluateBaseline(run, DiscoveryResult{Serial: "SN1", Software: map[string]string{"os": "Linux", "kernel": "6.8"},
				GPUInventoryState: tc.probe, GPU: gpus,
				Hardware: []DiscoveryHardware{{ComponentType: "memory", Slot: "DIMM0"}}}, &now)
			if err != nil || string(got.State) != tc.wantState || got.GpuInventoryState == nil ||
				string(*got.GpuInventoryState) != tc.wantProbe || got.InventoryCoverage.Counts["memory"] != 1 {
				t.Fatalf("unexpected baseline: %+v, %v", got, err)
			}
			if tc.wantProbe == "not_collected" && (got.ObservedGpuCount != nil || got.InventoryCoverage.Counts["gpu"] != tc.gpus) {
				t.Fatalf("incomplete records must not assert total GPU count: %+v", got)
			}
		})
	}
}

func TestGPUInventoryUsesOnlyUniqueValidUUIDs(t *testing.T) {
	id := "GPU-abcdef12-0000-0000-0000-000000000001"
	observed := DiscoveryResult{GPUInventoryState: "observed", GPU: []DiscoveryGPU{
		{UUID: id, Slot: "GPU 1"},
		{UUID: strings.ToUpper(id), Slot: "GPU 2"},
		{UUID: "bad record"},
	}}
	got, state := discoveryGPUInventory(observed)
	if state != "not_collected" || len(got) != 1 || got[0].UUID != id || got[0].Slot != "" {
		t.Fatalf("unexpected identity coverage %q: %+v", state, got)
	}

	got, state = discoveryGPUInventory(DiscoveryResult{GPU: []DiscoveryGPU{{UUID: id}}})
	if state != "observed" || len(got) != 1 {
		t.Fatalf("valid historical collection: %q %+v", state, got)
	}
}

func TestProvisionGPURequirementFollowsInstalledDeviceKind(t *testing.T) {
	trayGPUCount := 4
	for _, tc := range []struct {
		name, kind, role        string
		expected                *int
		required, notApplicable bool
	}{
		{"GPU server", "server", "gpu_compute", nil, true, false},
		{"NVL72 tray", "compute_tray", "", &trayGPUCount, true, false},
		{"CPU server", "server", "cpu_compute", nil, false, true},
		{"storage", "server", "storage_server", nil, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, required, notApplicable := installationGPUPlan(c.CmdbAsset{
				AssetType: tc.kind, DeviceRole: &tc.role, ProvisionExpectedGpuCount: tc.expected,
			})
			if got != tc.expected || required != tc.required || notApplicable != tc.notApplicable {
				t.Fatalf("unexpected plan: %v %v %v", got, required, notApplicable)
			}
		})
	}
}
