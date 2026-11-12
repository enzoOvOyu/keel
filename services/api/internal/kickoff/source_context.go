package kickoff

func auxiliaryContext(v reviewCandidate) bool {
	a := attributes(v)
	if a["source_context"] == true || textField(v.Content, "entity_type") == "engineering_evidence" {
		return true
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
	return textField(engineering, "source.group") != ""
}
