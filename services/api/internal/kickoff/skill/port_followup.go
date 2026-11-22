package skill

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Only send compact technical notation from the local workbook sample. Context
// such as host names, serials and user text stays in the project.
var portSyntaxTerm = regexp.MustCompile(`(?i)^(?:(?:swp|eth(?:ernet)?|xe|ge|ib|hca|cx|osfp|qsfp|gi|te|mgt|mgmt|bmc|p)[0-9]*(?:s[0-9]+)?|c[0-9]+s[0-9]+)(?:[/.:](?:p|s)?[0-9]+){0,5}$`)

type RecognitionKnowledgeQuestion struct {
	Region string   `json:"region"`
	Topic  string   `json:"topic"`
	Terms  []string `json:"terms"`
}

type RecognitionKnowledgeFocus struct {
	Topic   string
	Terms   []string
	Regions []string
}

var engineeringKnowledgeTerm = regexp.MustCompile(`(?i)^(?:tray|compute tray|switch tray|management switch|leaf|spine|bmc|hca|dpu|nic|bond|oob|vlan|vni|vrf|aoc|dac|osfp|qsfp(?:dd)?|mpo(?:12|16)?|400g|800g|power shelf|rack geometry|托盘|计算托盘|交换托盘|带外|带内|管理网|存储网|计算网|无损网络|光模块|机柜|电源架)$`)

func RecognitionKnowledgeQuestions(in Input, plan *EngineeringPlan) []RecognitionKnowledgeFocus {
	var focuses []RecognitionKnowledgeFocus
	for _, q := range plan.KnowledgeQuestions {
		region := slices.IndexFunc(plan.Regions, func(r EngineeringRegion) bool { return r.Name == q.Region })
		if region < 0 {
			continue
		}
		bounds := plan.Regions[region]
		local := in
		local.Evidence = slices.DeleteFunc(slices.Clone(in.Evidence), func(e Evidence) bool {
			row, ok := e.Locator["row"].(int)
			return ok && (row < bounds.Start-2 || row > bounds.End)
		})
		terms := printedKnowledgeTerms(local, q.Terms, func(term string) bool {
			if q.Topic == "port_notation" && portSyntaxTerm.MatchString(term) {
				return true
			}
			return engineeringKnowledgeTerm.MatchString(term) || deviceTerm.FindString(term) == term ||
				engineeringFamilyTerm.FindString(term) == term || networkTerm.FindString(term) == term
		})
		if len(terms) == 0 {
			continue
		}
		i := slices.IndexFunc(focuses, func(f RecognitionKnowledgeFocus) bool { return f.Topic == q.Topic })
		if i < 0 {
			if len(focuses) == 2 {
				continue
			}
			focuses = append(focuses, RecognitionKnowledgeFocus{Topic: q.Topic})
			i = len(focuses) - 1
		}
		focus := &focuses[i]
		if !slices.Contains(focus.Regions, q.Region) {
			focus.Regions = append(focus.Regions, q.Region)
		}
		for _, term := range terms {
			if len(focus.Terms) < 6 && !slices.Contains(focus.Terms, term) {
				focus.Terms = append(focus.Terms, term)
			}
		}
		slices.Sort(focus.Terms)
	}
	return focuses
}

func PortKnowledgeFocus(in Input, proposals []string) []string {
	return printedKnowledgeTerms(in, proposals, portSyntaxTerm.MatchString)
}

// SourceKnowledgeFocus selects public terminology from the unbound source
// cells. Cell values and workbook identifiers stay in the original AI context.
func SourceKnowledgeFocus(values []string) (RecognitionKnowledgeFocus, bool) {
	focus := RecognitionKnowledgeFocus{}
	for _, value := range values {
		term := strings.ToLower(strings.TrimSpace(value))
		if portSyntaxTerm.MatchString(term) && strings.ContainsAny(term, "0123456789") && !slices.Contains(focus.Terms, term) {
			focus.Topic = "port_notation"
			focus.Terms = append(focus.Terms, term)
		}
	}
	if focus.Topic == "" {
		for _, value := range values {
			term := strings.ToLower(strings.TrimSpace(value))
			topic := ""
			switch {
			case networkTerm.FindString(term) == term && term != "":
				topic = "network_purpose"
			case engineeringKnowledgeTerm.MatchString(term), term != "" && deviceTerm.FindString(term) == term,
				term != "" && engineeringFamilyTerm.FindString(term) == term:
				topic = "device_identity"
			}
			if topic != "" && (focus.Topic == "" || focus.Topic == topic) && !slices.Contains(focus.Terms, term) {
				focus.Topic = topic
				focus.Terms = append(focus.Terms, term)
			}
		}
	}
	slices.Sort(focus.Terms)
	focus.Terms = focus.Terms[:min(4, len(focus.Terms))]
	return focus, focus.Topic != ""
}

func printedKnowledgeTerms(in Input, proposals []string, allowed func(string) bool) []string {
	focus := []string{}
	for _, proposal := range proposals {
		term := strings.ToLower(strings.TrimSpace(proposal))
		if len(term) > 40 || !allowed(term) || slices.Contains(focus, term) {
			continue
		}
		for _, evidence := range in.Evidence {
			if evidence.Kind != "project_file" {
				continue
			}
			text := strings.ToLower(evidence.Text)
			tokens := strings.FieldsFunc(text, func(c rune) bool {
				return unicode.IsSpace(c) || strings.ContainsRune("\"{}[],;=()\\", c)
			})
			if slices.Contains(tokens, term) || strings.Contains(text, `"`+term+`"`) {
				focus = append(focus, term)
				break
			}
		}
		if len(focus) >= 3 {
			break
		}
	}
	return focus
}
