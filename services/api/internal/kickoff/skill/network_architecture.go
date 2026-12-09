package skill

import (
	"context"
	_ "embed"
	"encoding/json"
	"maps"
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
		PackRevision: in.PackRevision, OperationID: uuid.New(), MaxOutputTokens: 850, Task: "kickoff.network_architecture",
		Prompt: networkArchitecturePrompt, PromptVersion: "network-architecture-v2", SkillVersion: "network-architecture-v2", SchemaVersion: "2.0.0",
		Schema:  json.RawMessage(`{"type":"object","additionalProperties":false,"required":["reference_matches","access_evidence_ids"],"properties":{"reference_matches":{"type":"array","items":{"type":"object","additionalProperties":false,"required":["reference_id","evidence_id"],"properties":{"reference_id":{"type":"string"},"evidence_id":{"type":"string"}}}},"access_evidence_ids":{"type":"array","items":{"type":"string"}}}}`),
		Context: marshal(map[string]any{"compute_targets": targets, "device_groups": input["device_groups"], "references": choices, "access_evidence": access, "rack_count": input["rack_count"], "matched_models": architectureModelScope(in.Context)}),
	})
	var order struct {
		Matches []struct {
			ReferenceID string `json:"reference_id"`
			EvidenceID  string `json:"evidence_id"`
		} `json:"reference_matches"`
		Access []string `json:"access_evidence_ids"`
	}
	if err == nil && json.Unmarshal(reply.JSON, &order) == nil {
		var ranked []string
		for _, match := range order.Matches {
			if slices.ContainsFunc(choices, func(choice referenceEvidence) bool {
				return choice.ID == match.ReferenceID && slices.ContainsFunc(choice.Excerpt, func(c citation) bool { return c.ID.String() == match.EvidenceID })
			}) {
				ranked = append(ranked, match.ReferenceID)
			}
		}
		result.References = orderNetworkReferences(result.References, ranked)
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

// The model compares BOM identities and port capabilities; the solver owns individual lanes.
func architectureModelScope(ctx map[string]any) map[string]any {
	models, _ := ctx["matched_model_revisions"].(map[string]any)
	result := make(map[string]any)
	for id, entry := range models {
		m, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		ports, _ := m["ports_by_capability"].(map[string]map[string]any)
		var capability []map[string]any
		for _, key := range slices.Sorted(maps.Keys(ports)) {
			p := ports[key]
			capability = append(capability, map[string]any{"purpose": p["purpose"], "connector": p["connector"], "speeds_bps": p["supported_speed_bps"], "count": p["count"]})
		}
		result[id] = map[string]any{"label": m["label"], "category": m["category"], "compute_platform": m["compute_platform"], "ports": capability}
	}
	return result
}
