package skill

import "testing"

func TestPortKnowledgeFocusRequiresPrintedTechnicalToken(t *testing.T) {
	request := Input{Evidence: []Evidence{{Kind: "project_file", Text: `{"cells":{"1":"private-host-009","2":"c0s2/p2","3":"swp20s0"}}`}}}
	focus := PortKnowledgeFocus(request, []string{"invented", "private-host-009", "c0s2/p2", "swp20s0", "swp99"})
	if len(focus) != 2 || focus[0] != "c0s2/p2" || focus[1] != "swp20s0" {
		t.Fatal(focus)
	}
	query, ok := recognitionRetrieval(Input{Task: "document_semantics", EntityTypes: []string{"engineering_plan"}, PortKnowledgeFocus: focus})
	if !ok || len(query.Domains) != 3 || query.Domains[0] != "network-infrastructure" {
		t.Fatal(query)
	}
}
