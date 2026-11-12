package kickoff

import "testing"

func TestSourceContextKeepsIncompleteConnectionsActionable(t *testing.T) {
	v := reviewCandidate{Content: map[string]any{"entity_type": "physical_connection", "attributes": map[string]any{"engineering": map[string]any{"source.group": "Compute fabric"}, "endpoint_a": "-", "endpoint_b": "-"}}}
	if !auxiliaryContext(v) {
		t.Fatal("group title treated as cable")
	}
	attributes(v)["endpoint_a_device"] = "leaf-01"
	if auxiliaryContext(v) {
		t.Fatal("partial real connection hidden as reference")
	}
}
