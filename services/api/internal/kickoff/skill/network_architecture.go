package skill

import (
	"context"
	_ "embed"
	"encoding/json"
	"slices"
	"time"

	"github.com/google/uuid"
	c "keel/services/api/internal/kickoffclient"
)

//go:embed network_architecture/SKILL.md
var networkArchitecturePrompt string

type NetworkArchitecture struct {
	References []string
	Evidence   []Evidence
}

func (r EngineeringSkillRunner) SelectNetworkArchitecture(ctx context.Context, in Input, targets []c.KickoffEffectiveComputeNetwork) NetworkArchitecture {
	in.Context["network_architecture_skill"] = true
	evidence, missing, _, _ := r.DemandReferenceEvidence(ctx, in, targets)
	result := NetworkArchitecture{Evidence: evidence}
	type referenceEvidence struct {
		ID      string   `json:"id"`
		Excerpt []string `json:"excerpts"`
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
		topics := []string{""}
		if id == "vera-rubin-nvl72-ncp" {
			topics = []string{"nvlink_scale_up", "compute_wiring", "rubin_converged", ""}
		}
		seen := map[uuid.UUID]bool{}
		for _, topic := range topics {
			before := len(choice.Excerpt)
			// Prefer matched vector evidence, then approved excerpts from the same pack.
			for _, vector := range []bool{true, false} {
				for _, item := range evidence {
					if len(choice.Excerpt) >= 3 {
						break
					}
					if seen[item.ID] || topic != "" && item.Locator["topic"] != topic ||
						(item.Locator["origin"] == "ragflow") != vector || !EvidenceMatchesReference(catalog[index], item) {
						continue
					}
					excerpt := []rune(redact(item.Text))
					choice.Excerpt = append(choice.Excerpt, string(excerpt[:min(len(excerpt), 560)]))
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
	if len(choices) == 0 && len(access) == 0 || r.Gateway == nil {
		return result
	}
	input, _ := in.Context["input"].(map[string]any)
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	reply, err := r.Gateway.GenerateStructured(ctx, Request{
		TenantID: in.TenantID, ActorID: in.ActorID, ProjectID: in.ProjectID,
		PackRevision: in.PackRevision, OperationID: uuid.New(), MaxOutputTokens: 256, Task: "kickoff.network_architecture",
		Prompt: networkArchitecturePrompt, PromptVersion: "network-architecture-v1", SkillVersion: "network-architecture-v1", SchemaVersion: "1.0.0",
		Schema:  json.RawMessage(`{"type":"object","additionalProperties":false,"required":["reference_ids","access_evidence_ids"],"properties":{"reference_ids":{"type":"array","items":{"type":"string"}},"access_evidence_ids":{"type":"array","items":{"type":"string"}}}}`),
		Context: marshal(map[string]any{"compute_targets": targets, "device_groups": input["device_groups"], "references": choices, "access_evidence": access}),
	})
	var order struct {
		IDs    []string `json:"reference_ids"`
		Access []string `json:"access_evidence_ids"`
	}
	if err == nil && json.Unmarshal(reply.JSON, &order) == nil {
		result.References = orderNetworkReferences(result.References, order.IDs)
		slices.SortStableFunc(result.Evidence, func(a, b Evidence) int {
			aRank, bRank := slices.Index(order.Access, a.ID.String()), slices.Index(order.Access, b.ID.String())
			if aRank < 0 {
				aRank = len(order.Access)
			}
			if bRank < 0 {
				bRank = len(order.Access)
			}
			return aRank - bRank
		})
	}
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
