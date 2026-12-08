package skill

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/knowledge"
	c "keel/services/api/internal/kickoffclient"
	"keel/services/api/internal/platform/ragflow"
)

func TestPlanningReferenceDocumentScope(t *testing.T) {
	base := "https://docs.nvidia.com/enterprise-reference-architectures/hgx-ai-factory/latest/network-logical-architecture.html"
	for _, test := range []struct {
		source string
		want   bool
	}{
		{"https://docs.nvidia.com/enterprise-reference-architectures/hgx-ai-factory/latest/components.html", true},
		{"https://docs.nvidia.com/enterprise-reference-architectures/hgx-ai-factory-h100-h200-b200/latest/components.html", false},
		{"https://docs.nvidia.com/dgx/dgx-os-7-user-guide/index.html", false},
		{"https://other.example/enterprise-reference-architectures/hgx-ai-factory/latest/components.html", false},
	} {
		if got := sameReferenceDocument(base, test.source); got != test.want {
			t.Fatal(test.source, got)
		}
	}
}

func TestPlanningKnowledgeQueriesRespectTechnologyAndReference(t *testing.T) {
	source := knowledge.PlanningSource{Revision: uuid.New(), URL: "https://docs.nvidia.com/dgx-superpod/reference-architecture/scalable-infrastructure-h200/latest/network-fabrics.html"}
	input := PlanningContext(c.KickoffInteractiveInput{NetworkTechnology: "infiniband"}, nil)
	state, queries, err := planningKnowledgeQueries(Input{Context: input}, []string{"h200"}, []knowledge.PlanningSource{source, {Revision: uuid.New(), URL: "https://docs.nvidia.com/dgx/dgx-os-7-user-guide/index.html"}})
	if err != nil || len(state.Catalog.References) != 1 || state.Catalog.References[0].ReferenceId != "dgx-h200-superpod-ib" || len(queries) == 0 {
		t.Fatal(state, queries, err)
	}
	for _, q := range queries {
		if q.Source != source.Revision {
			t.Fatal("unrelated OS source entered planning context")
		}
	}
}

func TestPlanningKnowledgePreservesExactB300Product(t *testing.T) {
	model := cm.CmdbModelRevision{ModelRevisionId: uuid.New(), ModelId: uuid.MustParse("22d2d008-7f9a-53a9-be9d-9c204bb69193")}
	platform := c.KickoffInteractiveDeviceGroupPlatform("b300")
	pattern := c.KickoffInteractiveInputComputePattern("roce-rail-leaf-spine")
	in := c.KickoffInteractiveInput{
		NetworkTechnology: "roce", ComputePattern: &pattern,
		DeviceGroups: []c.KickoffInteractiveDeviceGroup{{AssetType: "server", Platform: &platform, ModelRevisionId: &model.ModelRevisionId}},
	}
	modelContext := map[string]any{model.ModelRevisionId.String(): model}
	_, _, err := planningKnowledgeQueries(Input{Context: PlanningContext(in, modelContext)}, []string{"b300"}, nil)
	var conflict *PlanningReferenceIntentConflict
	if !errors.As(err, &conflict) || conflict.ReferenceID != "dgx-b300-spectrum" {
		t.Fatalf("explicit RoCE rail input silently selected another product reference: %v", err)
	}
	pattern = "ethernet-dual-plane"
	state, _, err := planningKnowledgeQueries(Input{Context: PlanningContext(in, modelContext)}, []string{"h200", "b300"}, nil)
	if err != nil || len(state.Catalog.References) != 2 || state.Catalog.References[0].ReferenceId != "hgx-h100-h200-b200" || state.Catalog.References[1].ReferenceId != "dgx-b300-spectrum" {
		t.Fatalf("valid dual-plane and mixed-family references were not preserved: %v, %v", state.Catalog.References, err)
	}
}

func TestPlanningKnowledgePublishedSourcesAndReferenceCitations(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("published knowledge pack required; model is stubbed")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var pack uuid.UUID
	if err = pool.QueryRow(ctx, "SELECT revision_id FROM platform.knowledge_active WHERE singleton").Scan(&pack); err != nil {
		t.Fatal(err)
	}
	reports := []map[string]any{}
	for _, test := range []struct{ family, technology, reference, pattern string }{
		{"h100", "roce", "hgx-h100-h200-b200", "roce-rail-leaf-spine"},
		{"h100", "infiniband", "dgx-h100-superpod-ib", "ib-rail-leaf-spine"},
		{"h200", "infiniband", "dgx-h200-superpod-ib", "ib-rail-leaf-spine"},
		{"b200", "infiniband", "dgx-b200-superpod-ib", "ib-rail-leaf-spine"},
		{"b300", "roce", "hgx-b300", "roce-rail-leaf-spine"},
		{"gb200", "infiniband", "gb200-nvl72", "ib-rail-leaf-spine"},
		{"gb300", "roce", "gb300-nvl72", "ethernet-dual-plane"},
	} {
		t.Run(test.family, func(t *testing.T) {
			in := Input{ImportID: uuid.New(), ProjectID: uuid.New(), SourceID: uuid.New(), PackRevision: &pack, Authorized: true, AIAllowed: true, Context: map[string]any{"input": map[string]any{"network_technology": test.technology}}}
			in.Evidence = []Evidence{{ID: uuid.New(), ImportID: in.ImportID, ProjectID: in.ProjectID, SourceID: in.SourceID, Kind: "project_input", Text: "QA planning input, no fact writes"}}
			runner := Runner{Knowledge: &knowledge.Service{IAM: &iam.Service{Pool: pool}}}
			support, err := runner.addPlanningKnowledge(ctx, &in, []string{test.family})
			if err != nil {
				t.Fatal(err)
			}
			ids := support.Support[test.reference]
			if len(ids) == 0 {
				t.Fatal("reference has no approved support", support.Missing)
			}
			refs := []map[string]any{}
			for _, ev := range in.Evidence {
				if ev.Kind == "knowledge_pack" {
					if strings.Contains(ev.Text, "On this page") || strings.Contains(ev.Text, "NVIDIA Agent Toolkit is an open-source") || strings.Contains(ev.Text, "Table 1: Supported DGX Systems") {
						t.Fatal("navigation/OS noise returned")
					}
					refs = append(refs, map[string]any{"evidence_ref": ev.ID, "source_revision_id": ev.Locator["source_revision_id"], "canonical_url": ev.Locator["canonical_url"], "section": ev.Locator["section"], "topic": ev.Locator["topic"], "characters": len([]rune(ev.Text))})
				}
			}
			runner.Gateway = gatewayFunc(func(_ context.Context, req Request) (Response, error) {
				var actual map[string]any
				_ = json.Unmarshal(req.Context, &actual)
				if actual["engineering_catalog"] == nil || !strings.Contains(string(req.Context), "reference_knowledge_support") {
					t.Fatal("support mapping not supplied to model")
				}
				return Response{JSON: marshal(c.KickoffEngineeringProposal{ReferenceId: test.reference, PatternIds: []string{test.pattern}, NetworkPlanes: []string{"compute"}, Rationale: "Only supplied exact reference sources", Assumptions: []string{}, Warnings: []string{}, KnowledgeEvidenceRefs: ids[:1]})}, nil
			})
			in.Evidence = in.Evidence[:1]
			_, p, err := runner.Propose(ctx, in, []string{test.family})
			if err != nil || p == nil {
				t.Fatal(err)
			}
			reports = append(reports, map[string]any{"family": test.family, "technology": test.technology, "reference": test.reference, "evidence": refs, "missing_topics": support.Missing})
		})
	}
	if file := os.Getenv("PLANNING_KNOWLEDGE_REPORT"); file != "" {
		if err = os.WriteFile(file, append(marshal(map[string]any{"pack_revision": pack, "cases": reports, "model_call": "stubbed; actual retrieval and citation wiring, not recommendation quality"}), '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPlanningTopicPriorityUsesActualChapter(t *testing.T) {
	architecture := knowledge.PlanningChunk{RetrievedChunk: knowledge.RetrievedChunk{CanonicalURL: "https://docs.nvidia.com/ref/latest/dgx-superpod-architecture.html"}, Topic: "architecture"}
	components := architecture
	components.CanonicalURL = "https://docs.nvidia.com/ref/latest/components.html"
	if planningTopicPriority(architecture) <= planningTopicPriority(components) {
		t.Fatal("component keyword mention outranks architecture chapter")
	}
	fabric := architecture
	fabric.Topic = "compute"
	fabric.CanonicalURL = "https://docs.nvidia.com/ref/latest/network-fabrics.html"
	components.Topic = "compute"
	if planningTopicPriority(fabric) <= planningTopicPriority(components) {
		t.Fatal("component list hides network fabric")
	}
}

func TestMixedPlanningReferencesKeepTheirOwnEvidence(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("published knowledge pack required")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var pack uuid.UUID
	if err = pool.QueryRow(ctx, "SELECT revision_id FROM platform.knowledge_active WHERE singleton").Scan(&pack); err != nil {
		t.Fatal(err)
	}
	in := Input{ImportID: uuid.New(), ProjectID: uuid.New(), SourceID: uuid.New(), PackRevision: &pack, Authorized: true, AIAllowed: true, Context: map[string]any{"input": map[string]any{"network_technology": "roce"}}}
	in.Evidence = []Evidence{{ID: uuid.New(), ImportID: in.ImportID, ProjectID: in.ProjectID, SourceID: in.SourceID, Kind: "project_input", Text: "Mixed H200 and B300 QA"}}
	runner := Runner{Knowledge: &knowledge.Service{IAM: &iam.Service{Pool: pool}}}
	support, err := runner.addPlanningKnowledge(ctx, &in, []string{"h200", "b300"})
	if err != nil {
		t.Fatal(err)
	}
	first, second := "hgx-h100-h200-b200", "hgx-b300"
	if len(support.Support[first]) == 0 || len(support.Support[second]) == 0 {
		t.Fatal("mixed references lack their separate sources")
	}
	runner.Gateway = gatewayFunc(func(context.Context, Request) (Response, error) {
		return Response{JSON: marshal(c.KickoffEngineeringProposal{ReferenceId: first, ReferenceIds: &[]string{second}, PatternIds: []string{"roce-rail-leaf-spine"}, NetworkPlanes: []string{"compute"}, Rationale: "QA model cites only B300", Assumptions: []string{}, Warnings: []string{}, KnowledgeEvidenceRefs: support.Support[second][:1]})}, nil
	})
	in.Evidence = in.Evidence[:1]
	_, p, err := runner.Propose(ctx, in, []string{"h200", "b300"})
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{first, second} {
		matched := false
		for _, id := range support.Support[ref] {
			if containsUUID(p.KnowledgeEvidenceRefs, id) {
				matched = true
			}
		}
		if !matched {
			t.Fatal("one platform's citation incorrectly substituted for another", ref)
		}
	}
}

func TestDemandKnowledgeReviewUsesResolvedReferences(t *testing.T) {
	approved := knowledge.PlanningSource{Revision: uuid.New(), URL: "https://docs.nvidia.com/enterprise-reference-architectures/nvl72-ai-factory/latest/network-logical-architecture.html"}
	unrelated := knowledge.PlanningSource{Revision: uuid.New(), URL: "https://docs.nvidia.com/dgx-superpod/reference-architecture-scalable-infrastructure-gb200/latest/network-fabrics.html"}
	in := Input{Context: PlanningContext(c.KickoffInteractiveInput{}, nil)}
	in.Context["review_reference_ids"] = []string{"gb300-nvl72"}
	state, queries, err := planningKnowledgeQueries(in, []string{"gb200", "gb300"}, []knowledge.PlanningSource{approved, unrelated})
	if err != nil || len(state.Catalog.References) != 1 || state.Catalog.References[0].ReferenceId != "gb300-nvl72" || len(queries) == 0 {
		t.Fatalf("expected the resolved GB300 reference only: %v %v %v", state.Catalog.References, queries, err)
	}
	for _, query := range queries {
		if query.Source != approved.Revision {
			t.Fatalf("a different product source entered the review: %v", query)
		}
	}
	_, missing, _, _ := (EngineeringSkillRunner{}).DemandReferenceEvidence(context.Background(), in, []c.KickoffEffectiveComputeNetwork{
		{ReferenceId: "gb300-nvl72"},
	})
	if len(missing) != 1 || missing[0] != "gb300-nvl72" {
		t.Fatalf("missing knowledge pack must retain the known reference and report the gap: %v", missing)
	}
}

func TestPlanningRetrievalKeepsEachReviewedReferenceInScope(t *testing.T) {
	pack, ib, roce, other := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	sources := map[uuid.UUID]knowledge.PlanningSource{
		ib:   {URL: "https://docs.nvidia.com/dgx-superpod/reference-architecture-scalable-infrastructure-gb200/latest/network-fabrics.html"},
		roce: {URL: "https://docs.nvidia.com/enterprise-reference-architectures/nvl72-ai-factory/latest/network-logical-architecture.html"},
	}
	in := Input{PackRevision: &pack, Context: map[string]any{
		"reviewed_compute_networks": []c.KickoffEffectiveComputeNetwork{
			{NetworkGroup: "north", ReferenceId: "gb200-nvl72", PatternId: "ib-rail-leaf-spine"},
			{NetworkGroup: "south", ReferenceId: "gb300-nvl72", PatternId: "ethernet-dual-plane"},
		},
		"compute_review_complete": true,
	}}
	state := planningKnowledge{Support: map[string][]uuid.UUID{}}
	for _, ref := range EngineeringCatalog().References {
		if ref.ReferenceId == "gb200-nvl72" || ref.ReferenceId == "gb300-nvl72" {
			state.Catalog.References = append(state.Catalog.References, ref)
		}
	}
	runner := Runner{Retriever: retrieveFunc(func(_ context.Context, query ragflow.Query) (ragflow.Result, error) {
		id := ib
		if len(query.Profiles) != 1 {
			return ragflow.Result{}, errors.New("expected one product per lookup")
		}
		if query.Profiles[0] == "gb300" {
			id = roce
		}
		return ragflow.Result{ID: uuid.New(), Chunks: []ragflow.Chunk{
			{ID: "supported", Text: "Documented uplinks for this product.", Metadata: map[string]any{"keel_source_revision_id": id.String()}},
			{ID: "unapproved", Text: "Unrelated excerpt.", Metadata: map[string]any{"keel_source_revision_id": other.String()}},
		}}, nil
	})}
	audit := runner.addPlanningRAGFlow(context.Background(), &in, []string{"gb200", "gb300"}, sources, &state)
	if audit.Status != "retrieved" || len(audit.RelatedResults) != 3 || len(audit.Injected) != 2 {
		t.Fatalf("unexpected lookup outcome: %+v", audit)
	}
	var refs []uuid.UUID
	for _, id := range []string{"gb200-nvl72", "gb300-nvl72"} {
		if len(state.Support[id]) != 1 {
			t.Fatalf("source scope for %s: %+v", id, state.Support)
		}
		refs = append(refs, state.Support[id][0])
	}
	if len(audit.References(refs)) != 2 {
		t.Fatalf("could not trace citations from both lookups: %+v", audit.References(refs))
	}
}

func TestWiringRetrievalPrefersTheNetworkChapterWithinTheSelectedPublication(t *testing.T) {
	architecture, fabric, different := uuid.New(), uuid.New(), uuid.New()
	base := "https://docs.nvidia.com/dgx-superpod/reference-architecture/scalable-infrastructure-h200/latest/"
	pages := []string{base + "dgx-superpod-architecture.html", base + "network-fabrics.html"}
	sources := map[uuid.UUID]knowledge.PlanningSource{
		architecture: {URL: pages[0]}, fabric: {URL: pages[1]},
		different: {URL: "https://docs.nvidia.com/dgx-superpod/reference-architecture-scalable-infrastructure-b200/latest/network-fabrics.html"},
	}
	if got := referenceWiringSource(pages, sources); got != fabric {
		t.Fatalf("expected the H200 fabric chapter, got %v", got)
	}
	delete(sources, fabric)
	if got := referenceWiringSource(pages, sources); got != architecture {
		t.Fatalf("expected the published H200 architecture, got %v", got)
	}
}
