package skill

import (
	"strings"
	"testing"
)

func TestPortKnowledgeFocusRequiresPrintedTechnicalToken(t *testing.T) {
	request := Input{Evidence: []Evidence{{Kind: "project_file", Text: `{"cells":{"1":"private-host-009","2":"c0s2/p2","3":"swp20s0"}}`}}}
	focus := PortKnowledgeFocus(request, []string{"invented", "private-host-009", "c0s2/p2", "swp20s0", "swp99"})
	if len(focus) != 2 || focus[0] != "c0s2/p2" || focus[1] != "swp20s0" {
		t.Fatal(focus)
	}
	query, ok := recognitionRetrieval(Input{Task: "document_semantics", EntityTypes: []string{"engineering_plan"}, RecognitionFocus: &RecognitionKnowledgeFocus{Topic: "port_notation", Terms: focus}})
	if !ok || len(query.Domains) != 3 || query.Domains[0] != "network-infrastructure" {
		t.Fatal(query)
	}
}

func TestRecognitionDoesNotRetrieveForAnUnfocusedWorkbook(t *testing.T) {
	in := Input{Task: "document_semantics", EntityTypes: []string{"engineering_plan"}, EquipmentProfiles: []string{"b300"},
		Evidence: []Evidence{{Kind: "project_file", Text: "SN5610 RoCE"}}}
	if _, ok := recognitionRetrieval(in); ok {
		t.Fatal("initial source interpretation should not retrieve vendor material")
	}
	in.Task, in.EntityTypes = "cross_file_resolution", []string{"engineering_role"}
	if _, ok := recognitionRetrieval(in); ok {
		t.Fatal("routine role classification should not retrieve vendor material")
	}
}

func TestRecognitionKnowledgeUsesRegionalTechnicalTerms(t *testing.T) {
	in := Input{Task: "document_semantics", EntityTypes: []string{"engineering_plan"}, Evidence: []Evidence{
		{Kind: "project_file", Text: `{"cells":{"1":"BMC","2":"host-02"}}`, Locator: map[string]any{"row": 15}},
		{Kind: "project_file", Text: `{"cells":{"1":"compute tray"}}`, Locator: map[string]any{"row": 32}},
	}}
	plan := EngineeringPlan{
		Regions: []EngineeringRegion{{Name: "management", Start: 10, End: 20}, {Name: "inventory", Start: 30, End: 40}},
		KnowledgeQuestions: []RecognitionKnowledgeQuestion{
			{Region: "management", Topic: "network_purpose", Terms: []string{"BMC", "host-02", "compute tray"}},
			{Region: "inventory", Topic: "device_identity", Terms: []string{"compute tray"}},
		},
	}
	focuses := RecognitionKnowledgeQuestions(in, &plan)
	if len(focuses) != 2 || strings.Join(focuses[0].Terms, " ") != "bmc" || strings.Join(focuses[1].Terms, " ") != "compute tray" {
		t.Fatal(focuses)
	}
	in.RecognitionFocus = &focuses[1]
	query, ok := recognitionRetrieval(in)
	if !ok || query.Domains[0] != "gpu-platform" || !strings.Contains(query.Question, "compute tray") || strings.Contains(query.Question, "host-02") {
		t.Fatal(query)
	}
	excerpt := recognitionExcerpt(strings.Repeat("背景", 600)+"compute tray 的原文", 600, focuses[1].Terms)
	if !strings.Contains(excerpt, "compute tray") {
		t.Fatal("matched term fell outside the excerpt")
	}
}
