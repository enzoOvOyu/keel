package skill

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	c "keel/services/api/internal/kickoffclient"
)

func TestReviewedAdviceKeepsIndependentSourcesAndExactHardware(t *testing.T) {
	project, published, rag, spare := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	model := uuid.New()
	input := c.KickoffInteractiveInput{DeviceGroups: []c.KickoffInteractiveDeviceGroup{
		{GroupKey: "servers", AssetType: "server", Purpose: "compute", Quantity: 32, ModelRevisionId: &model},
		{GroupKey: "leaf", AssetType: "switch", Purpose: "compute", Quantity: 8, ModelRevisionId: &model},
	}}
	ctx := PlanningContext(input, nil)
	ctx["compute_review_complete"] = true
	ctx["reviewed_compute_networks"] = []c.KickoffEffectiveComputeNetwork{{ReferenceId: "dgx-h200", PatternId: "ib-rail-leaf-spine"}}
	in := Input{Context: ctx, Evidence: []Evidence{
		{ID: project, Kind: "project_input"},
		{ID: published, Kind: "knowledge_pack", Text: strings.Repeat("published reference ", 200), Locator: map[string]any{"topic": "scale_out"}},
		{ID: rag, Kind: "knowledge_pack", Text: "verified rail excerpt", Locator: map[string]any{"origin": "ragflow"}},
		{ID: spare, Kind: "knowledge_pack", Text: "irrelevant switch manual"},
	}}
	state := planningKnowledge{
		Catalog:   c.KickoffEngineeringCatalog{References: []c.KickoffEngineeringReference{{ReferenceId: "dgx-h200", ScalableUnitSize: 32}}},
		Support:   map[string][]uuid.UUID{"dgx-h200": {published, rag, spare}},
		Retrieval: &RetrievalEvidence{Injected: []KnowledgeInjection{{Ref: rag}, {Ref: spare}}},
	}
	advice, ok := reviewedAdvice(&in, &state)
	if !ok || len(in.Evidence) != 3 || len(state.Retrieval.Injected) != 1 || !strings.Contains(string(marshal(advice)), model.String()) {
		t.Fatal("reviewed architecture must retain exact revisions, published and RAG evidence")
	}
	if ids := state.Support["dgx-h200"]; len(ids) != 2 || ids[0] != rag || ids[1] != published || len([]rune(in.Evidence[1].Text)) > 740 {
		t.Fatal("architecture received an unrelated or oversized excerpt")
	}
	projectInput := ctx["input"].(map[string]any)
	projectInput["site_notes"] = []string{"put the leaf in rack C02"}
	if _, ok := reviewedAdvice(&in, &state); ok {
		t.Fatal("free-text placement still needs the full planning task")
	}
	projectInput["site_notes"] = []string{}
	projectInput["device_groups"] = input.DeviceGroups[:1]
	if _, ok := reviewedAdvice(&in, &state); ok {
		t.Fatal("unspecified switch selection still needs model capabilities")
	}
}
