package skill

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/google/uuid"
	"keel/services/api/internal/kickoff/knowledge"
	c "keel/services/api/internal/kickoffclient"
)

type planningKnowledge struct {
	Catalog c.KickoffEngineeringCatalog
	Support map[string][]uuid.UUID
	Missing []string
	Topics  []string
}

func sameReferenceDocument(reference, source string) bool {
	a, err := url.Parse(reference)
	if err != nil {
		return false
	}
	b, err := url.Parse(source)
	if err != nil {
		return false
	}
	if a.Hostname() != b.Hostname() || a.Scheme != "https" || b.Scheme != "https" {
		return false
	}
	if a.Path == b.Path {
		return true
	}
	// Exact versioned documentation family; never match by GPU substring/title.
	if i := strings.Index(a.Path, "/latest/"); i >= 0 {
		return strings.HasPrefix(b.Path, a.Path[:i+len("/latest/")])
	}
	return false
}

func planningKnowledgeQueries(in Input, platforms []string, sources []knowledge.PlanningSource) (planningKnowledge, []knowledge.PlanningQuery) {
	catalog := EngineeringCatalog()
	state := planningKnowledge{Catalog: catalog, Support: map[string][]uuid.UUID{}}
	state.Catalog.References = nil
	input, _ := in.Context["input"].(map[string]any)
	technology := fmt.Sprint(input["network_technology"])
	requested := ""
	if p, ok := input["compute_pattern"].(*c.KickoffInteractiveInputComputePattern); ok && p != nil {
		requested = string(*p)
	}
	// Context also accepts JSON-normalized values in focused evaluations.
	if value, ok := input["compute_pattern"].(string); ok {
		requested = value
	}
	topics := map[string]string{"architecture": `"network architecture" OR "network fabric" OR "leaf" OR "spine" OR "rail" OR "dual plane"`}
	if technology == "infiniband" {
		topics["compute"] = `InfiniBand OR NDR OR Quantum`
	} else if technology == "roce" {
		topics["compute"] = `RoCE OR Spectrum OR Ethernet`
	} else {
		topics["compute"] = `InfiniBand OR RoCE OR Ethernet OR NVLink`
	}
	enabled := func(key string) bool {
		switch v := input[key].(type) {
		case *bool:
			return v != nil && *v
		case bool:
			return v
		}
		return false
	}
	if enabled("include_oob") {
		topics["oob"] = `"out of band" OR "out-of-band" OR BMC OR IPMI`
	}
	if enabled("include_host_management") {
		topics["host_management"] = `"in-band management" OR "inband network" OR "host management"`
	}
	if enabled("include_storage") {
		topics["storage"] = `"storage network" OR "storage fabric" OR storage`
	}
	topics["ports"] = `ports OR interfaces OR breakout OR transceiver OR ConnectX OR BlueField`
	for topic := range topics {
		state.Topics = append(state.Topics, topic)
	}
	sort.Strings(state.Topics)
	queries := []knowledge.PlanningQuery{}
	seen := map[string]bool{}
	for _, ref := range catalog.References {
		applicable := false
		for _, family := range platforms {
			if contains(ref.Platforms, family) {
				applicable = true
			}
		}
		if !applicable {
			continue
		}
		compatible := requested == "" || contains(ref.PatternIds, requested)
		if requested == "" && (technology == "infiniband" || technology == "roce" || technology == "ethernet") {
			compatible = false
			for _, pattern := range catalog.Patterns {
				if pattern.NetworkPlane == "compute" && contains(ref.PatternIds, pattern.PatternId) && (contains(pattern.Technologies, technology) || (technology == "ethernet" && contains(pattern.Technologies, "roce"))) {
					compatible = true
				}
			}
		}
		if !compatible {
			continue
		}
		state.Catalog.References = append(state.Catalog.References, ref)
		for _, source := range sources {
			matches := false
			for _, u := range ref.SourceUrls {
				if sameReferenceDocument(u, source.URL) {
					matches = true
					break
				}
			}
			if !matches {
				continue
			}
			for topic, query := range topics {
				key := source.Revision.String() + topic
				if !seen[key] {
					seen[key] = true
					queries = append(queries, knowledge.PlanningQuery{Source: source.Revision, Query: query, Topic: topic})
				}
			}
		}
	}
	sort.Slice(queries, func(i, j int) bool {
		if queries[i].Topic != queries[j].Topic {
			return queries[i].Topic < queries[j].Topic
		}
		return queries[i].Source.String() < queries[j].Source.String()
	})
	return state, queries
}

func (r Runner) addPlanningKnowledge(ctx context.Context, in *Input, platforms []string) (planningKnowledge, error) {
	sources, err := r.Knowledge.PlanningSources(ctx, *in.PackRevision)
	if err != nil {
		return planningKnowledge{}, err
	}
	sourceMetadata := map[uuid.UUID]knowledge.PlanningSource{}
	for _, source := range sources {
		sourceMetadata[source.Revision] = source
	}
	state, queries := planningKnowledgeQueries(*in, platforms, sources)
	chunks, err := r.Knowledge.PlanningSearch(ctx, *in.PackRevision, queries)
	if err != nil {
		return state, err
	}
	sort.SliceStable(chunks, func(i, j int) bool {
		if chunks[i].Topic != chunks[j].Topic {
			return chunks[i].Topic < chunks[j].Topic
		}
		return planningTopicPriority(chunks[i]) > planningTopicPriority(chunks[j])
	})
	remaining := 32000
	used := map[uuid.UUID]bool{}
	// Guarantee a fair opportunity for every applicable reference before filling topics.
	for _, ref := range state.Catalog.References {
		topics := map[string]bool{}
		refBudget := 32000 / max(1, len(state.Catalog.References))
		for _, chunk := range chunks {
			matches := false
			for _, u := range ref.SourceUrls {
				if sameReferenceDocument(u, chunk.CanonicalURL) {
					matches = true
					break
				}
			}
			if !matches {
				continue
			}
			key := chunk.Topic
			if topics[key] {
				continue
			}
			if documentPageMarker.MatchString(strings.TrimSpace(chunk.Text)) {
				continue
			}
			if used[chunk.ChunkId] {
				topics[key] = true
				if !containsUUID(state.Support[ref.ReferenceId], chunk.ChunkId) {
					state.Support[ref.ReferenceId] = append(state.Support[ref.ReferenceId], chunk.ChunkId)
				}
				continue
			}
			text, start, end := documentKnowledgeExcerpt(chunk.Text, "", min(2400, min(remaining, refBudget)))
			if text == "" {
				continue
			}
			if !used[chunk.ChunkId] {
				if remaining <= 0 {
					continue
				}
				remaining -= len([]rune(text))
				refBudget -= len([]rune(text))
				used[chunk.ChunkId] = true
				in.Evidence = append(in.Evidence, Evidence{ID: chunk.ChunkId, Kind: "knowledge_pack", PackRevision: *in.PackRevision, Approved: true, Text: text, Locator: map[string]any{"source_revision_id": chunk.SourceRevisionId, "page": chunk.Page, "section": chunk.Section, "content_hash": chunk.ContentHash, "title": chunk.Title, "publisher": chunk.Publisher, "canonical_url": chunk.CanonicalURL, "applicability": sourceMetadata[chunk.SourceRevisionId].Applicability, "document_version": chunk.DocumentVersion, "topic": chunk.Topic, "excerpt_start_rune": start, "excerpt_end_rune": end}})
			}
			topics[key] = true
			state.Support[ref.ReferenceId] = append(state.Support[ref.ReferenceId], chunk.ChunkId)
		}
		for _, topic := range state.Topics {
			if !topics[topic] {
				state.Missing = append(state.Missing, ref.ReferenceId+":"+topic)
			}
		}
	}
	// Missing knowledge is a scoped planning gap, not a new adoption/CMDB gate.
	available := state.Catalog.References[:0]
	for _, ref := range state.Catalog.References {
		if len(state.Support[ref.ReferenceId]) > 0 {
			available = append(available, ref)
		} else {
			state.Missing = append(state.Missing, ref.ReferenceId+":no applicable published source")
		}
	}
	state.Catalog.References = available
	if in.Context == nil {
		in.Context = map[string]any{}
	}
	in.Context["reference_knowledge_support"] = state.Support
	in.Context["knowledge_gaps"] = state.Missing
	return state, nil
}

func containsUUID(values []uuid.UUID, id uuid.UUID) bool {
	for _, value := range values {
		if value == id {
			return true
		}
	}
	return false
}

// Prefer the actual chapter for the question, rather than a component-list
// mention of the same word crowding out architecture/fabric chapters.
func planningTopicPriority(chunk knowledge.PlanningChunk) int {
	u, _ := url.Parse(chunk.CanonicalURL)
	chapter := u.Path[strings.LastIndex(u.Path, "/")+1:]
	if chunk.Section != nil {
		chapter += " " + strings.ToLower(*chunk.Section)
	}
	choices := map[string][]string{
		"architecture":    {"network-logical-architecture", "dgx-superpod-architecture", "architecture overview"},
		"compute":         {"network-fabrics", "networking-physical-topologies", "compute fabric"},
		"ports":           {"networking-hardware", "components", "interface", "port"},
		"storage":         {"storage-architecture", "storage fabric"},
		"oob":             {"out-of-band", "bmc", "network-fabrics"},
		"host_management": {"in-band management", "network-fabrics", "network segmentation"},
	}
	for i, term := range choices[chunk.Topic] {
		if strings.Contains(chapter, term) {
			return 100 - i
		}
	}
	return 0
}
