package kickoff

import "strconv"

func auxiliaryContext(v reviewCandidate) bool {
	a := attributes(v)
	if a["source_context"] == true || textField(v.Content, "entity_type") == "engineering_evidence" {
		return true
	}
	if textField(v.Content, "entity_type") == "rack_placement" && textField(a, "display_name") == "" && idField(a, "asset_id") == nil && textField(a, "rack_name") != "" {
		engineering, _ := a["engineering"].(map[string]any)
		if textField(engineering, "location.device_u_assignments") != "" {
			return true
		}
	}
	if textField(v.Content, "entity_type") != "physical_connection" {
		return false
	}
	for _, key := range []string{"endpoint_a", "endpoint_b", "endpoint_a_device", "endpoint_b_device", "endpoint_a_port", "endpoint_b_port"} {
		if textField(a, key) != "" && textField(a, key) != "-" {
			return false
		}
	}
	engineering, _ := a["engineering"].(map[string]any)
	if textField(engineering, "source.group") != "" {
		return true
	}
	// A textual sequence cell can be a section caption; a numeric row number
	// alone is not enough to hide an incomplete connection.
	sequence := textField(engineering, "source.sequence")
	_, numeric := strconv.ParseFloat(sequence, 64)
	return sequence != "" && sequence != "-" && numeric != nil
}
