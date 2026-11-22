package kickoff

import (
	"github.com/google/uuid"
	"testing"
)

func TestAdoptionIntentDoesNotRequireMaterializedEndpoints(t *testing.T) {
	v := reviewCandidate{State: "needs_input", Issue: "CONNECTION_ENDPOINTS_REQUIRED", Content: map[string]any{"entity_type": "physical_connection", "attributes": map[string]any{"endpoint_a": "node/A", "endpoint_b": "switch/B"}, "field_evidence": []any{map[string]any{"project_evidence_ref": uuid.New().String()}}}, Rules: []map[string]any{{"rule_id": "CONNECTION_ENDPOINTS_REQUIRED"}}}
	if adoptableCandidate(v) {
		t.Fatal("a missing device owner cannot be inferred from two endpoint strings")
	}
	generation := uuid.New()
	v.Generation = &generation
	if !adoptableCandidate(v) {
		t.Fatal("complete source intent cannot be frozen")
	}
	v.Rules = append(v.Rules, map[string]any{"rule_id": "CONNECTION_ENDPOINT_AMBIGUOUS"})
	if adoptableCandidate(v) {
		t.Fatal("real ambiguity was hidden by dependency status")
	}
}

func TestDeterministicPlanningDependencyWaitsForWriteWave(t *testing.T) {
	generation := uuid.New()
	v := reviewCandidate{Generation: &generation, State: "needs_input", Issue: "ENDPOINT_OWNER_REQUIRED", Content: map[string]any{"entity_type": "port", "attributes": map[string]any{"display_name": "server-01", "port_name": "eth1"}, "field_evidence": []any{map[string]any{"project_evidence_ref": uuid.New().String()}}}, Rules: []map[string]any{{"rule_id": "ENDPOINT_OWNER_REQUIRED"}}}
	if !adoptableCandidate(v) {
		t.Fatal("deterministic port dependency cannot be frozen")
	}
	v.Generation = nil
	if adoptableCandidate(v) {
		t.Fatal("source ambiguity treated as trusted planning dependency")
	}
	v.Generation = &generation
	v.Rules = append(v.Rules, map[string]any{"rule_id": "ENDPOINT_OWNER_AMBIGUOUS"})
	if adoptableCandidate(v) {
		t.Fatal("true ambiguity was hidden")
	}
}
