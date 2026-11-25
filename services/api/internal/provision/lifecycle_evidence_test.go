package provision

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"keel/services/api/internal/lifecycle/evidence"
	h "keel/services/api/internal/platform/httpapi"
)

func TestLifecycleProvisionKeepsApprovedBaselineAndMissingRulesDistinct(t *testing.T) {
	at := time.Now().UTC()
	baselineID := uuid.New()
	req := evidence.Request{Side: "right", Baseline: evidence.Baseline{ID: baselineID}}
	run := baselineState{
		AssetID: uuid.New(),
		Config:  InstallConfig{Profile: Profile{Revision: uuid.New(), Baseline: map[string]string{"gpu_driver": "550.54.15"}}},
		Record: h.ProvisionBaselineRecord{
			BaselineId: baselineID, State: "mismatch", CollectedAt: &at,
			Actual:      map[string]string{"gpu_driver": "535.54.15", "kernel": "6.8"},
			Differences: map[string]string{"gpu_driver": "535.54.15"},
		},
	}
	records := lifecycleBaselineRecords(req, run, "Server")
	if len(records) != 2 || records[0].Outcome != "version_mismatch" || records[1].State != "unknown" || records[1].Outcome != "rule_not_found" {
		t.Fatalf("invalid version conclusions: %+v", records)
	}
	run.Record.State = "failed"
	records = lifecycleBaselineRecords(req, run, "Server")
	if records[0].State != "source_unavailable" || records[0].Outcome != "" {
		t.Fatalf("failed collection produced a version conclusion: %+v", records[0])
	}
}

func TestLifecycleProvisionBIOSRequiresAfterReadback(t *testing.T) {
	desired := map[string]any{"SecureBoot": "Enabled"}
	op := hardwareOperation{ProvisionHardwareOperation: h.ProvisionHardwareOperation{
		OperationId: uuid.New(), Kind: "bios", BiosAttributes: &desired,
	}}
	verified := map[string]any{
		"current": map[string]any{"SecureBoot": "Disabled"},
		"pending": map[string]any{"SecureBoot": "Enabled"},
	}
	target := hardwareTarget{
		ProvisionHardwareTarget: h.ProvisionHardwareTarget{AssetId: uuid.New(), State: "reboot_required", Verified: &verified},
		Plan:                    plannedHardwareTarget{Before: map[string]any{"bios_current": map[string]any{"SecureBoot": "Disabled"}}},
	}
	req := evidence.Request{Side: "right"}
	records := lifecycleOperationRecords(req, op, target)
	if len(records) != 1 || records[0].State != "not_observed" || records[0].Outcome != "" {
		t.Fatalf("pending reboot was treated as an after state: %+v", records)
	}
	target.State = "failed"
	records = lifecycleOperationRecords(req, op, target)
	if records[0].Outcome != "comparison_error" || records[0].Value.Text == nil || *records[0].Value.Text != "Disabled" {
		t.Fatalf("post-operation deviation was not retained: %+v", records)
	}
}
