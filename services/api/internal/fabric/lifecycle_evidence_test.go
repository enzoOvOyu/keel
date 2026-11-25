package fabric

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/lifecycle/evidence"
)

func TestLifecycleFabricUsesReadbackNotCommandSuccess(t *testing.T) {
	var desired, observed f.FabricNetworkConfiguration
	const port = "8cebf74d-fb73-4fac-9654-572b9712a4a7"
	if err := json.Unmarshal([]byte(`{"ports":[{"port_id":"`+port+`","mtu":9000}]}`), &desired); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`{"ports":[{"port_id":"`+port+`","mtu":1500}]}`), &observed); err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC()
	req := evidence.Request{Side: "right", Baseline: evidence.Baseline{ID: uuid.New()}}
	target := f.FabricConfigTarget{
		AssetId: uuid.New(), Configuration: desired, Status: "applied",
		CommandExecution: &f.FabricCommandExecution{Status: "success"},
	}
	records := lifecycleFabricRecords(req, 1, target, nil)
	if len(records) != 1 || records[0].State != "not_observed" || records[0].Outcome != "" {
		t.Fatalf("command success incorrectly established comparison evidence: %+v", records)
	}
	target.ObservedConfiguration, target.ObservedAt = &observed, &at
	records = lifecycleFabricRecords(req, 1, target, nil)
	if len(records) != 1 || records[0].Outcome != "value_changed" || records[0].Value.Number == nil ||
		*records[0].Value.Number != 1500 || records[0].Evidence[0].ObservedAt != &at {
		t.Fatalf("observed MTU difference was not retained: %+v", records)
	}
	target.OperationalObservedAt = &at
	target.OperationalChecks = &[]f.FabricOperationalCheck{{Code: "bgp_neighbors", Status: "pass", Checked: 1, Passed: 1}}
	if rows := lifecycleFabricRecords(req, 1, target, nil); len(rows) != 2 {
		t.Fatalf("the operational layer lost native runtime checks: %+v", rows)
	}
	target.ObservedConfiguration = &desired
	later := at.Add(time.Minute)
	readback := configurationOperationalReadback{
		Diff: configurationDiff(observed, desired), ObservedAt: later, ExecutionID: uuid.New(), EvidenceRef: "keel://flows/operational",
	}
	if rows := lifecycleFabricRecords(req, 1, target, &readback); len(rows) != 2 || rows[0].Outcome != "value_changed" ||
		rows[0].Evidence[1].ID != readback.ExecutionID || *rows[0].Evidence[1].ObservedAt != later {
		t.Fatalf("the operational layer lost later MTU and its distinct evidence: %+v", rows)
	}
	req.ComparisonLayer = "applied"
	if rows := lifecycleFabricRecords(req, 1, target, &readback); len(rows) != 1 || rows[0].Outcome != "matched" ||
		*rows[0].Value.Number != 9000 || rows[0].Evidence[0].ObservedAt != &at {
		t.Fatalf("the applied layer consumed later operational evidence: %+v", rows)
	}
}
