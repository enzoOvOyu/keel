package lifecycle

import (
	"testing"
	"time"

	"github.com/google/uuid"
	h "keel/services/api/internal/platform/httpapi"
)

func TestFieldTestUsesRecordedValues(t *testing.T) {
	for _, raw := range []string{
		`{"metrics":[{"threshold":0}]}`,
		`{"metrics":[{"value":0,"threshold":null}]}`,
	} {
		if err := requireFieldTestNumbers([]byte(raw)); err == nil {
			t.Fatalf("accepted metrics with missing measurements or criteria: %s", raw)
		}
	}
	if err := requireFieldTestNumbers([]byte(`{"metrics":[{"value":0,"threshold":0}]}`)); err != nil {
		t.Fatalf("an explicit zero is a measured value: %v", err)
	}
	now := time.Now().UTC()
	assets := []uuid.UUID{uuid.New(), uuid.New()}
	sample := h.LifecycleTestReport{Kind: "nccl", PlanningRevisionId: uuid.New(), ActualRevisionId: uuid.New(),
		AssetIds: assets, Tool: "nccl-test", ToolVersion: "approved", CriteriaRef: "test-spec/version-1",
		TestProfile: "scope-v1", ObservedAt: now, Conditions: "fixture", Samples: 3,
		Metrics: []h.LifecycleTestMetric{{Name: "bus_bandwidth", Unit: "GB/s", Operator: "gte", Value: 65, Threshold: 70}}}
	if passed, err := evaluateFieldReport(&sample, now); err != nil || passed {
		t.Fatalf("measurement below criterion passed or failed to parse: %v, %v", passed, err)
	}
	failedFingerprint := fieldTestFingerprint(sample)
	sample.Metrics[0].Value = 70
	if passed, err := evaluateFieldReport(&sample, now); err != nil || !passed {
		t.Fatalf("measurement exactly at criterion did not pass: %v, %v", passed, err)
	}
	if fieldTestFingerprint(sample) != failedFingerprint {
		t.Fatal("repeated measurement changed comparable test identity")
	}
	sample.Metrics[0].Threshold = 80
	if fieldTestFingerprint(sample) == failedFingerprint {
		t.Fatal("updated criterion reused the original test identity")
	}
}
