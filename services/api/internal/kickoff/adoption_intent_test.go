package kickoff

import (
	"github.com/google/uuid"
	"testing"
)

func TestAdoptionIntentDoesNotRequireMaterializedEndpoints(t *testing.T) {
	v := reviewCandidate{State: "needs_input", Issue: "CONNECTION_ENDPOINTS_REQUIRED", Content: map[string]any{"entity_type": "physical_connection", "attributes": map[string]any{"endpoint_a": "node/A", "endpoint_b": "switch/B"}, "field_evidence": []any{map[string]any{"project_evidence_ref": uuid.New().String()}}}, Rules: []map[string]any{{"rule_id": "CONNECTION_ENDPOINTS_REQUIRED"}}}
	if !adoptableCandidate(v) {
		t.Fatal("complete source intent cannot be frozen")
	}
	v.Rules = append(v.Rules, map[string]any{"rule_id": "CONNECTION_ENDPOINT_AMBIGUOUS"})
	if adoptableCandidate(v) {
		t.Fatal("real ambiguity was hidden by dependency status")
	}
}
