package skill

import (
	"regexp"
	"slices"
	"strings"
)

// Only send compact technical notation from the local workbook sample. Context
// such as host names, serials and user text stays in the project.
var portSyntaxTerm = regexp.MustCompile(`(?i)^(?:(?:swp|eth(?:ernet)?|xe|ge|ib|hca|cx|osfp|qsfp|gi|te|mgt|mgmt|bmc|p)[0-9]*(?:s[0-9]+)?|c[0-9]+s[0-9]+)(?:[/.:](?:p|s)?[0-9]+){0,5}$`)

func PortKnowledgeFocus(in Input, proposals []string) []string {
	focus := []string{}
	for _, proposal := range proposals {
		term := strings.ToLower(strings.TrimSpace(proposal))
		if len(term) > 40 || !portSyntaxTerm.MatchString(term) || slices.Contains(focus, term) {
			continue
		}
		for _, evidence := range in.Evidence {
			if evidence.Kind != "project_file" {
				continue
			}
			tokens := strings.FieldsFunc(strings.ToLower(evidence.Text), func(c rune) bool {
				return strings.ContainsRune(" \t\n\r\"{}[],;=()\\", c)
			})
			if slices.Contains(tokens, term) {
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
