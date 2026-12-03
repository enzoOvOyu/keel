package skill

import (
	"slices"

	"github.com/google/uuid"
	c "keel/services/api/internal/kickoffclient"
)

// Once exact hardware, compute networks and typed site inputs are settled, the
// remaining model decision is architectural advice. The port-level solver still
// receives the original input and every catalog revision.
func reviewedAdvice(in *Input, state *planningKnowledge) (map[string]any, bool) {
	project, _ := in.Context["input"].(map[string]any)
	groups, _ := project["device_groups"].([]c.KickoffInteractiveDeviceGroup)
	networks, _ := in.Context["reviewed_compute_networks"].([]c.KickoffEffectiveComputeNetwork)
	complete, _ := in.Context["compute_review_complete"].(bool)
	notes, _ := project["site_notes"].([]string)
	if !complete || len(groups) == 0 || len(networks) == 0 || len(notes) != 0 || len(state.Support) == 0 {
		return nil, false
	}
	// An unsupplied switch family still requires the full model-selection task.
	computeSwitches := map[string]bool{}
	selectedPlanes := map[string]bool{}
	for _, g := range groups {
		if g.ModelRevisionId == nil {
			return nil, false
		}
		if g.AssetType == "switch" {
			selectedPlanes[g.Purpose] = true
			if g.Purpose == "compute" {
				group := ""
				if g.NetworkGroup != nil {
					group = *g.NetworkGroup
				}
				computeSwitches[group] = true
			}
		}
	}
	for _, n := range networks {
		if !computeSwitches[n.NetworkGroup] {
			return nil, false
		}
	}
	for purpose, flag := range map[string]string{"storage": "include_storage", "oob": "include_oob"} {
		if enabled, _ := project[flag].(bool); enabled && !selectedPlanes[purpose] {
			return nil, false
		}
	}
	byID := make(map[uuid.UUID]Evidence, len(in.Evidence))
	kept := make(map[uuid.UUID]bool)
	for _, ev := range in.Evidence {
		byID[ev.ID] = ev
		kept[ev.ID] = ev.Kind == "project_input"
	}
	// Each design gets its own retrieved paragraph and an independently
	// published sizing paragraph when available. Keep their real citation IDs.
	selectEvidence := func(ids []uuid.UUID) []uuid.UUID {
		var selected []uuid.UUID
		for _, fromRAG := range []bool{true, false} {
			var best uuid.UUID
			for _, id := range ids {
				ev, exists := byID[id]
				if !exists || (ev.Locator["origin"] == "ragflow") != fromRAG {
					continue
				}
				if best == uuid.Nil || ev.Locator["topic"] == "scale_out" {
					best = id
				}
			}
			if best != uuid.Nil {
				kept[best] = true
				selected = append(selected, best)
			}
		}
		return selected
	}
	references := make([]map[string]any, 0, len(state.Catalog.References))
	for _, ref := range state.Catalog.References {
		state.Support[ref.ReferenceId] = selectEvidence(state.Support[ref.ReferenceId])
		references = append(references, map[string]any{
			"reference_id": ref.ReferenceId, "nodes_per_su": ref.ScalableUnitSize,
			"node_kind": ref.ScalableUnitKind, "patterns": ref.PatternIds,
		})
	}
	storageSupport := map[string][]uuid.UUID{}
	if storage, ok := in.Context["storage_knowledge_support"].(map[string][]uuid.UUID); ok {
		for name, ids := range storage {
			storageSupport[name] = selectEvidence(ids)
		}
	}
	// BasePOD is a second wiring source, independent of the SU sizing source.
	for _, ev := range in.Evidence {
		if source, ok := ev.Locator["canonical_url"].(string); ok && sameReferenceDocument(BasePODNDRWiringSource, source) && ev.Locator["origin"] == "ragflow" {
			kept[ev.ID] = true
			break
		}
	}
	evidence := make([]Evidence, 0, len(byID))
	for _, ev := range in.Evidence {
		if !kept[ev.ID] {
			continue
		}
		ev.Text, _, _ = documentKnowledgeExcerpt(ev.Text, "scalable unit", 740)
		ev.Locator = map[string]any{"title": ev.Locator["title"], "origin": ev.Locator["origin"], "topic": ev.Locator["topic"]}
		evidence = append(evidence, ev)
	}
	in.Evidence = evidence
	if audit := state.Retrieval; audit != nil {
		audit.Injected = slices.DeleteFunc(audit.Injected, func(i KnowledgeInjection) bool { return !kept[i.Ref] })
		if audit.Storage != nil {
			count, ragCount := 0, 0
			for _, ids := range storageSupport {
				for _, id := range ids {
					count++
					if byID[id].Locator["origin"] == "ragflow" {
						ragCount++
					}
				}
			}
			audit.Storage["used_in_context"], audit.Storage["rag_used_in_context"] = count, ragCount
			audit.Storage["product_support"] = storageSupport
		}
	}
	scope, _ := project["site_scope"].(map[string]any)
	return map[string]any{
		"device_groups": groups, "compute_networks": networks, "engineering_catalog": references,
		"reference_knowledge_support": state.Support, "knowledge_gaps": state.Missing,
		"include_oob": project["include_oob"], "include_host_management": project["include_host_management"],
		"storage_groups": scope["storage_groups"], "storage_support": storageSupport,
		"network_requirements": scope["network_requirements"], "allowed_cable_media": scope["allowed_cable_media"],
	}, true
}

const reviewedAdvicePrompt = `Review the supplied, already selected project hardware and compute networks against their approved architecture excerpts. Return the primary reference_id and additional reference_ids from compute_networks, and their compute pattern_ids. Use only eligible patterns for this project's separate storage, in-band and out-of-band networks. Cite the exact knowledge evidence_ref for each selected compute architecture (prefer the approved retrieved source when relevant). Use storage references only for storage. Distinguish vendor nodes per SU, actually populated servers or integral NVL72 racks, and project-specific cabling blocks. For an additional eligible architecture explain the real tradeoff without changing the selected primary design. Compare fault scope and one-way bandwidth only when the sources support it. The solver expands actual ports, quantities and failure impacts. Keep rationale and any material warnings short, in Chinese, without claiming a cable or deployment was verified.`
