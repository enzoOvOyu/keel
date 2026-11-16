package fabric

import (
	"github.com/google/uuid"
	f "keel/services/api/internal/fabricclient"
	"testing"
)

func TestConfigurationResultsArePerDevice(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	good := map[string]any{"asset_id": a.String(), "status": "failed", "observed_at": "2026-11-16T16:00:00Z", "nos_version": "5.16.0", "configuration": map[string]any{}, "error": "real device error", "native_readback": "raw text is evidence"}
	bad := map[string]any{"asset_id": b.String(), "status": "invented"}
	output := map[string]any{"schema_version": "fabric.configuration.output.v1", "targets": []any{good, bad, good, map[string]any{"asset_id": uuid.New().String(), "status": "failed"}}}
	results, issues := decodeDeviceResults[f.FabricConfiguredTarget](&output, "fabric.configuration.output.v1", "result", []uuid.UUID{a, b})
	if len(results) != 1 || results[a].Status != "failed" || len(issues) != 1 || issues[b] == "" {
		t.Fatalf("valid target must survive another target's invalid output: results=%v issues=%v", results, issues)
	}
	conflicting := map[string]any{"asset_id": a.String(), "status": "failed", "error": "contradiction"}
	output["targets"] = []any{good, conflicting, good}
	results, issues = decodeDeviceResults[f.FabricConfiguredTarget](&output, "fabric.configuration.output.v1", "result", []uuid.UUID{a})
	if len(results) != 0 || len(issues) != 1 {
		t.Fatal("contradictory duplicate must not become a fact")
	}
}

func TestPlanNoticeIsTargetedAndIgnoresLabels(t *testing.T) {
	a, b, plane := uuid.New(), uuid.New(), uuid.New()
	before := f.FabricPlan{Planes: []f.FabricPlane{{PlaneId: plane, Name: "Original", Purpose: "compute", Technology: "ethernet"}}, Devices: []f.FabricDeviceIntent{{AssetId: a, PlaneId: plane, Role: "leaf"}, {AssetId: b, PlaneId: plane, Role: "spine"}}}
	after := before
	after.Planes = append([]f.FabricPlane{}, before.Planes...)
	after.Devices = append([]f.FabricDeviceIntent{}, before.Devices...)
	after.Planes[0].Name = "Label only"
	after.Devices[1].Role = "leaf"
	old, new := planTargetSignatures(before), planTargetSignatures(after)
	if old[a] != new[a] || old[b] == new[b] {
		t.Fatal("Unrelated/label edits must not mark every target stale")
	}
	after.Planes[0].Purpose = "storage"
	new = planTargetSignatures(after)
	if old[a] == new[a] {
		t.Fatal("A changed target plane must be visible")
	}
}
