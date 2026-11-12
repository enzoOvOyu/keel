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
	delete(attributes(v), "endpoint_a_device")
	attributes(v)["engineering"] = map[string]any{"source.sequence": "OOB network"}
	if !auxiliaryContext(v) {
		t.Fatal("textual section caption treated as a connection")
	}
	attributes(v)["engineering"] = map[string]any{"source.sequence": "12"}
	if auxiliaryContext(v) {
		t.Fatal("numeric row without endpoints silently hidden")
	}

}

func TestRackSummaryIsNotAnIndividualPlacement(t *testing.T) {
	v := reviewCandidate{Content: map[string]any{"entity_type": "rack_placement", "attributes": map[string]any{"rack_name": "A01", "engineering": map[string]any{"location.device_u_assignments": "server-a: U1-U10"}}}}
	if !auxiliaryContext(v) {
		t.Fatal("aggregate rack schedule became an incomplete individual placement")
	}
	attributes(v)["display_name"] = "server-a"
	if auxiliaryContext(v) {
		t.Fatal("individual placement hidden")
	}
}
