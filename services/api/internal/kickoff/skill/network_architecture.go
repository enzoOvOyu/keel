package skill

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	c "keel/services/api/internal/kickoffclient"
	"keel/services/api/internal/platform/aigateway"
)

//go:embed network_architecture/SKILL.md
var networkArchitecturePrompt string

const NetworkArchitectureVersion = "network-architecture-v8"

type NetworkArchitecture struct {
	References []string
	Evidence   []Evidence
	Reviewed   bool
	Fabric     *FabricInterpretation
	Bindings   []PartitionBinding
	Designs    []NetworkDesignChoice
}

// 同一文档的产品介绍页不能代替当前方案的定容和配线条款。
func matchesDesignPage(candidate c.KickoffComputeArchitectureChoice, locator any) bool {
	page := fmt.Sprint(locator)
	if p, ok := locator.(*int); ok && p != nil {
		page = fmt.Sprint(*p)
	}
	if s := candidate.HgxNcpSizing; s != nil {
		return page == fmt.Sprint(s.Page)
	}
	if s := candidate.ReferenceSizing; s != nil && len(s.SourcePages) > 0 {
		return slices.ContainsFunc(s.SourcePages, func(p int) bool { return page == fmt.Sprint(p) })
	}
	return true
}

func (r EngineeringSkillRunner) SelectNetworkArchitecture(ctx context.Context, in Input, targets []c.KickoffEffectiveComputeNetwork, solve func([]string, *FabricInterpretation) ([]c.KickoffComputeArchitectureChoice, *c.KickoffProjectFabric)) NetworkArchitecture {
	if in.Context == nil {
		in.Context = map[string]any{}
	}
	in.Context["network_architecture_skill"] = true
	evidence, missing, _, _ := r.DemandReferenceEvidence(ctx, in, targets)
	result := NetworkArchitecture{Evidence: evidence}
	type citation struct {
		ID    uuid.UUID `json:"evidence_id"`
		Topic any       `json:"topic"`
		Page  any       `json:"page,omitempty"`
		Text  string    `json:"text"`
	}
	type referenceEvidence struct {
		ID      string     `json:"id"`
		Excerpt []citation `json:"excerpts"`
	}
	catalog := EngineeringCatalog().References
	var targetIDs []string
	for _, target := range targets {
		if !slices.Contains(targetIDs, target.ReferenceId) {
			targetIDs = append(targetIDs, target.ReferenceId)
		}
	}
	catalog = append(catalog, previewHardwareReferences(targetIDs)...)
	var choices []referenceEvidence
	for _, id := range targetIDs {
		if slices.Contains(missing, id) {
			continue
		}
		index := slices.IndexFunc(catalog, func(ref c.KickoffEngineeringReference) bool { return ref.ReferenceId == id })
		if index < 0 {
			continue
		}
		choice := referenceEvidence{ID: id}
		topics := []string{"scale_out", "compute_wiring", ""}
		if id == "vera-rubin-nvl72-ncp" {
			topics = []string{"nvlink_scale_up", "compute_wiring", "rubin_converged", "scale_out", ""}
		}
		seen := map[uuid.UUID]bool{}
		for _, item := range evidence {
			if item.Locator["topic"] == "reference_page" && EvidenceMatchesReference(catalog[index], item) {
				choice.Excerpt = append(choice.Excerpt, citation{item.ID, item.Locator["topic"], item.Locator["page"], item.Text})
				seen[item.ID] = true
			}
		}
		budget := len(choice.Excerpt) + len(topics)
		for _, topic := range topics {
			before := len(choice.Excerpt)
			// Prefer matched vector evidence, then approved excerpts from the same pack.
			for _, vector := range []bool{true, false} {
				for _, item := range evidence {
					if len(choice.Excerpt) >= budget {
						break
					}
					if seen[item.ID] || topic != "" && item.Locator["topic"] != topic ||
						(item.Locator["origin"] == "ragflow") != vector || !EvidenceMatchesReference(catalog[index], item) {
						continue
					}
					excerpt := []rune(redact(item.Text))
					choice.Excerpt = append(choice.Excerpt, citation{item.ID, item.Locator["topic"], item.Locator["page"], string(excerpt[:min(len(excerpt), 560)])})
					seen[item.ID] = true
					if topic != "" {
						break
					}
				}
				if topic != "" && len(choice.Excerpt) > before {
					break
				}
			}
		}
		if len(choice.Excerpt) > 0 {
			choices = append(choices, choice)
			result.References = append(result.References, id)
		}
	}
	result.Fabric = InterpretedFabric(result.References, evidence)
	programs, _ := in.Context["bound_fabric_programs"].([]BoundFabricProgram)
	for _, p := range programs {
		if !p.Rule.valid() {
			continue
		}
		for _, ref := range catalog {
			if slices.Contains(result.References, ref.ReferenceId) && slices.Contains(ref.SourceUrls, p.URL) {
				result.Fabric = &FabricInterpretation{Model: p.Model, Reference: ref.ReferenceId, Rule: &p.Rule, Source: p.Source, Evidence: p.Clause}
				if !slices.ContainsFunc(result.Evidence, func(e Evidence) bool { return e.ID == p.Clause }) {
					section := "Converged network fabric"
					result.Evidence = append(result.Evidence, Evidence{
						ID: p.Clause, Approved: true, Text: p.Rule.Anchor, Kind: "knowledge_pack",
						Locator: map[string]any{"canonical_url": p.URL, "source_revision_id": p.Source, "origin": "published_pack", "section": &section, "page": &p.Rule.Page, "topic": "converged_fabric"},
					})
				}
				break
			}
		}
		if result.Fabric != nil && result.Fabric.Model == p.Model {
			break
		}
	}
	var access []map[string]any
	for _, topic := range []string{HostAccessTopic, StorageAccessTopic, OutOfBandTopic, "dedicated_storage"} {
		count := 0
		for _, item := range evidence {
			if !AccessKnowledgeMatches(topic, item) {
				continue
			}
			excerpt := []rune(redact(item.Text))
			access = append(access, map[string]any{"topic": topic, "products": item.Locator["storage_products"],
				"excerpt": string(excerpt[:min(len(excerpt), 560)]), "evidence_id": item.ID})
			count++
			if count == 2 {
				break
			}
		}
	}
	// Retrieval decides which design families have evidence. Compute each one's actual
	// implementation using the current BOM and room before the model compares alternatives.
	candidates, portBudget := solve(result.References, result.Fabric)
	designs := make([]map[string]any, 0, len(candidates))
	for _, d := range candidates {
		designs = append(designs, networkDesignInput(d))
	}
	if len(designs) == 0 && len(access) == 0 || r.Gateway == nil {
		return result
	}
	input, _ := in.Context["input"].(map[string]any)
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	request := Request{
		TenantID: in.TenantID, ActorID: in.ActorID, ProjectID: in.ProjectID, PackRevision: in.PackRevision,
		OperationID: uuid.New(), Task: "kickoff.network_architecture", Prompt: networkArchitecturePrompt,
		PromptVersion: NetworkArchitectureVersion, SkillVersion: NetworkArchitectureVersion, SchemaVersion: "4.0.0",
		Schema:  networkRecommendationSchema,
		Context: marshal(map[string]any{"project": input, "models": in.Context["architecture_models"], "converged_fabric": result.Fabric, "project_port_budget": portBudget, "references": choices, "computed_designs": designs, "access_evidence": access}),
	}
	reply, err := r.Gateway.GenerateStructured(ctx, request)
	if errors.Is(err, aigateway.ErrInvalidOutput) && ctx.Err() == nil {
		request.Repair = true
		request.Prompt += "\nReturn all three required arrays. Copy exact IDs from the supplied lists. Use one concise sentence per language for each design. Preserve all supported options and port bindings."
		reply, err = r.Gateway.GenerateStructured(ctx, request)
	}
	var decision struct {
		Designs  []NetworkDesignChoice `json:"designs"`
		Bindings []PartitionBinding    `json:"partition_bindings"`
		Access   []string              `json:"access_evidence_ids"`
	}
	if err == nil {
		err = json.Unmarshal(reply.JSON, &decision)
	}
	if err != nil {
		slog.WarnContext(ctx, "network recommendation interpretation", "project", in.ProjectID, "error", err)
		return result
	}
	result.Bindings = projectBindings(decision.Bindings, input, result.Fabric)
	seenDesign := map[string]bool{}
	for _, d := range decision.Designs {
		idx := slices.IndexFunc(candidates, func(c c.KickoffComputeArchitectureChoice) bool {
			return c.ArchitectureId != nil && *c.ArchitectureId == d.ID
		})
		if idx < 0 || seenDesign[d.ID] || strings.TrimSpace(d.Reason) == "" || strings.TrimSpace(d.ReasonEN) == "" {
			continue
		}
		ref := candidates[idx].Reference.ReferenceId
		if !slices.ContainsFunc(choices, func(r referenceEvidence) bool {
			return r.ID == ref && slices.ContainsFunc(r.Excerpt, func(c citation) bool {
				if c.ID != d.EvidenceID {
					return false
				}
				return matchesDesignPage(candidates[idx], c.Page)
			})
		}) {
			continue
		}
		seenDesign[d.ID] = true
		result.Designs = append(result.Designs, d)
	}
	slog.InfoContext(ctx, "network architecture interpretation", "candidates", len(candidates), "proposed_designs", len(decision.Designs), "accepted_designs", len(result.Designs), "bound_ports", len(result.Bindings))
	result.Reviewed = len(result.Designs) > 0 || len(candidates) == 0 && len(decision.Designs) == 0
	slices.SortStableFunc(result.Evidence, func(a, b Evidence) int {
		rank := func(e Evidence) int {
			if n := slices.Index(decision.Access, e.ID.String()); n >= 0 {
				return n
			}
			return len(decision.Access)
		}
		return rank(a) - rank(b)
	})
	return result
}

func orderNetworkReferences(supported, ranked []string) []string {
	var result []string
	for _, id := range append(slices.Clone(ranked), supported...) {
		if slices.Contains(supported, id) && !slices.Contains(result, id) {
			result = append(result, id)
		}
	}
	return result
}
