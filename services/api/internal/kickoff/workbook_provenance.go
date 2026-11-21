package kickoff

import (
	"encoding/json"
	"regexp"
	"strings"

	"keel/services/api/internal/kickoffclient"
)

var gpuModelWord = regexp.MustCompile(`(?i)\b(?:[a-z][0-9]{3}|[a-z]{2}[0-9]{3})(?:[_ -]?nvl72)?\b`)

func sourceGPUProfile(model string) string {
	var observed string
	for _, term := range gpuModelWord.FindAllString(strings.ToLower(model), -1) {
		term = strings.TrimRight(strings.TrimSuffix(term, "nvl72"), " _-")
		if !kickoffclient.KickoffInteractiveInputEquipmentProfiles(term).Valid() {
			continue
		}
		if observed != "" && observed != term {
			return ""
		}
		observed = term
	}
	return observed
}

func saveGroupProof(groups map[string]string, key, caption string, record normalized) {
	if caption == "" {
		return
	}
	groups[key+".scope"] = caption
	fields, _ := record.Content["field_evidence"].([]map[string]any)
	for _, field := range fields {
		if textField(field, "raw_value") == caption {
			groups[key+".proof"] = string(marsh(field))
			return
		}
	}
}

func addGroupProof(fields []map[string]any, groups map[string]string, key, caption string) []map[string]any {
	var proof map[string]any
	if caption != "" && json.Unmarshal([]byte(groups[key+".proof"]), &proof) == nil {
		proof["field_path"] = "engineering.source.group"
		proof["normalized_value"] = caption
		proof["resolution_rule_ref"] = "kickoff.source-caption-v1"
		return append(fields, proof)
	}
	return fields
}
