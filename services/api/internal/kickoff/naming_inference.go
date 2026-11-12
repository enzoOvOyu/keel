package kickoff

import (
	"fmt"
	"github.com/google/uuid"
	"keel/services/api/internal/kickoff/ingestion"
	"keel/services/api/internal/kickoff/skill"
	"regexp"
	"strconv"
	"strings"
)

// Rules come from the document-level Skill interpretation, not a fixed XLSX
// parser. Direct source columns win; naming alone produces reviewable proposals.
func inferNamedLocation(n *normalized, row ingestion.Row, id uuid.UUID, region skill.EngineeringRegion) {
	if region.Kind != "device" {
		return
	}
	attrs := n.Content["attributes"].(map[string]any)
	proposals := []map[string]any{}
	for _, rule := range region.NamingRules {
		if rule.Column < 1 || rule.Column > len(row.Cells) {
			continue
		}
		re, err := regexp.Compile(rule.Pattern)
		if err != nil {
			continue
		}
		cell := row.Cells[rule.Column-1]
		matches := re.FindStringSubmatch(cell.Raw)
		if len(matches) == 0 {
			continue
		}
		key := uuid.NewSHA1(uuid.Nil, []byte(region.Name+":"+rule.Pattern)).String()
		for capture, field := range map[string]string{"rack": "rack_name", "u_start": "u_start", "u_height": "u_height"} {
			group := re.SubexpIndex(capture)
			if group < 1 || group >= len(matches) || matches[group] == "" {
				continue
			}
			if existing := attrs[field]; existing != nil && strings.TrimSpace(fmt.Sprint(existing)) != "" {
				continue
			}
			var value any = matches[group]
			if field != "rack_name" {
				number, e := strconv.ParseFloat(matches[group], 64)
				if e != nil || number <= 0 {
					continue
				}
				value = number
			}
			ref := uuid.NewSHA1(id, []byte("naming:"+key+":"+field))
			n.Evidence = append(n.Evidence, evidenceValue{ref, cell.Locator, cell.Raw, value})
			fields := n.Content["field_evidence"].([]map[string]any)
			n.Content["field_evidence"] = append(fields, map[string]any{"field_path": "inference_proposals." + field, "source_kind": "project_file", "project_evidence_ref": ref, "resolved_locator": cell.Locator, "raw_value": cell.Raw, "normalized_value": value, "resolution_rule_ref": "name-inference:" + key})
			proposals = append(proposals, map[string]any{"field_path": field, "value": value, "source_value": cell.Raw, "rule_ref": key, "description": rule.Description, "evidence_ref": ref.String()})
		}
	}
	if len(proposals) > 0 {
		attrs["inference_proposals"] = proposals
	}
}

func pendingNamingInference(v reviewCandidate) bool {
	proposals, _ := attributes(v)["inference_proposals"].([]any)
	return len(proposals) > 0 && v.Resolution["naming_confirmed"] != true
}

func confirmNamingInference(v *reviewCandidate) {
	a := attributes(*v)
	proposals, _ := a["inference_proposals"].([]any)
	for _, raw := range proposals {
		item, _ := raw.(map[string]any)
		field := textField(item, "field_path")
		switch field {
		case "rack_name", "u_start", "u_height":
			// Original explicit fields are not replaced by a naming hypothesis.
			if a[field] == nil || strings.TrimSpace(fmt.Sprint(a[field])) == "" {
				a[field] = item["value"]
			}
		}
	}
	if v.Resolution == nil {
		v.Resolution = map[string]any{}
	}
	v.Resolution["naming_confirmed"] = true
}
