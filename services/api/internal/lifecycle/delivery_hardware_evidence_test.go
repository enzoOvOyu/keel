package lifecycle

import (
	"testing"

	"github.com/google/uuid"

	"keel/services/api/internal/lifecycle/evidence"
	h "keel/services/api/internal/platform/httpapi"
)

func TestDeliveryHardwareCoverageUsesExpectedComponents(t *testing.T) {
	host, management := uuid.New(), uuid.New()
	record := func(asset uuid.UUID, kind string) evidence.Record {
		return evidence.Record{Rule: "hardware.count", Key: asset.String() + ":" + kind,
			Domain: "hardware", Subject: evidence.Subject{AssetID: asset}, State: "present"}
	}
	want := record(host, "memory")
	gpu := record(host, "gpu")
	input := deliveryInputs{
		computeTargets: []evidence.DeliveryTarget{{ID: host, ExpectedGPUCount: pointer(4)}, {ID: management}},
		expected:       evidence.Snapshot{Records: []evidence.Record{want}},
		provision: deliveryStageEvidence{actual: evidence.Snapshot{Records: []evidence.Record{
			want, gpu, record(host, "nic"), record(management, "drive"),
		}}},
	}
	pair := deliveryHardwarePairs(input, h.LifecycleSource{})
	if len(pair.left) != 3 || len(pair.right) != 3 || pair.right[0].State != "not_observed" ||
		pair.right[1].Key != want.Key || pair.right[2].Key != gpu.Key {
		t.Fatalf("expected declared memory, GPU and one unresolved management baseline, got %#v", pair)
	}
}

func TestDeliveryNVLinkCountsBothObservedGPUEndpoints(t *testing.T) {
	hostA, hostB, gpuA, gpuB := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	identity := func(host, gpu uuid.UUID) evidence.Record {
		return evidence.Record{Rule: "gpu.identity", Key: gpu.String() + ":gpu_uuid",
			Subject: evidence.Subject{AssetID: host, ComponentID: &gpu},
			Value:   evidence.Value{Text: pointer(gpu.String())}, State: "present"}
	}
	edge := evidence.Record{Rule: "gpu.topology", State: "present",
		Value: evidence.Value{Text: pointer("nvlink_connected_to"), Items: []string{"nvlink", "bidirectional"}, IDs: []uuid.UUID{gpuA, gpuB}}}
	input := deliveryInputs{
		computeTargets: []evidence.DeliveryTarget{{ID: hostA, ExpectedGPUCount: pointer(4)}, {ID: hostB, ExpectedGPUCount: pointer(4)}},
		provision: deliveryStageEvidence{actual: evidence.Snapshot{Records: []evidence.Record{
			identity(hostA, gpuA), identity(hostB, gpuB), edge,
		}}},
	}
	pair := deliveryGPUPairs(input, h.LifecycleSource{}, true)
	if len(pair.right) != 2 || pair.right[0].State != "present" || pair.right[1].State != "present" {
		t.Fatalf("one observed relation should cover both scoped endpoints, got %#v", pair.right)
	}
	for i, kind := range []string{"nvlink_domain_member", "pcie_parent"} {
		edge.Value.Text = &kind
		input.provision.actual.Records[2] = edge
		pair := deliveryGPUPairs(input, h.LifecycleSource{}, true)
		if pair.right[0].State != "not_observed" || pair.right[1].State != "not_observed" {
			t.Fatalf("case %d: an unrelated relation must not assert NVLink", i)
		}
	}
}
