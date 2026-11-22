package kickoff

import "strconv"

func auxiliaryContext(v reviewCandidate) bool {
	a := attributes(v)
	if a["source_context"] == true || textField(v.Content, "entity_type") == "engineering_evidence" {
		return true
	}
	if textField(v.Content, "entity_type") != "physical_connection" {
		return false
	}
	data, _ := a["engineering"].(map[string]any)
	if textField(data, "connection.duplicate_of") != "" {
		return true
	}
	if hasSourceEndpoint(a, data) {
		return false
	}
	if sourceValuePresent(textField(data, "source.group")) {
		return true
	}
	// A textual sequence cell can be a section caption; a numeric row number
	// alone is not enough to hide an incomplete connection.
	sequence := textField(data, "source.sequence")
	_, numeric := strconv.ParseFloat(sequence, 64)
	return sourceValuePresent(sequence) && numeric != nil
}
