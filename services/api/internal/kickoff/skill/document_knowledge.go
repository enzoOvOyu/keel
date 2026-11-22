package skill

import (
	"context"
	"regexp"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"keel/services/api/internal/kickoff/knowledge"
)

var documentPageMarker = regexp.MustCompile(`(?i)^[ivxlcdm0-9.\s–-]+$`)
var documentPart = regexp.MustCompile(`\b[A-Z]{1,8}[0-9][A-Z0-9-]{1,24}\b`)

type documentKnowledgeNeed struct{ term, topic string }

func documentKnowledgeNeeds(in Input) []documentKnowledgeNeed {
	if in.KnowledgeQuery != "" {
		return []documentKnowledgeNeed{{in.KnowledgeQuery, "explicit"}}
	}
	if focus := in.RecognitionFocus; focus != nil {
		topic := strings.ReplaceAll(focus.Topic, "_", " ")
		needs := make([]documentKnowledgeNeed, 0, len(focus.Terms))
		for _, term := range focus.Terms {
			needs = append(needs, documentKnowledgeNeed{term, topic})
		}
		return needs
	}
	selected := []string{}
	parts := []string{}
	seen := map[string]bool{}
	for _, term := range in.EquipmentProfiles {
		term = strings.ToUpper(strings.TrimSpace(term))
		if term != "" && !seen[term] {
			seen[term] = true
			selected = append(selected, term)
		}
	}
	var text strings.Builder
	for _, ev := range in.Evidence {
		if ev.Kind != "project_file" {
			continue
		}
		text.WriteByte(' ')
		text.WriteString(ev.Text)
		for _, term := range documentPart.FindAllString(ev.Text, -1) {
			if !seen[term] && len(parts) < 4 {
				seen[term] = true
				parts = append(parts, term)
			}
		}
	}
	// Task topics supplement literal source terms; they never assert a device's capabilities.
	topics := []string{}
	lower := strings.ToLower(text.String() + " " + string(marshal(in.Context)))
	for _, topic := range []struct {
		name  string
		words []string
	}{
		{"ports", []string{"port", "端口", "breakout", "接口"}},
		{"cabling", []string{"cable", "线缆", "光模块", "端接", "transceiver", "optic"}},
		{"rack", []string{"rack", "机柜", "u位", "geometry"}},
		{"power", []string{"power", "功率", "电力"}},
		{"architecture", []string{"fabric", "spine", "leaf", "架构", "nvlink", "infiniband"}},
	} {
		for _, word := range topic.words {
			if strings.Contains(lower, word) {
				topics = append(topics, topic.name)
				break
			}
		}
	}
	if len(topics) == 0 {
		topics = []string{"architecture"}
	}
	needs := []documentKnowledgeNeed{}
	add := func(term, topic string) {
		need := documentKnowledgeNeed{term, topic}
		if len(needs) >= 8 {
			return
		}
		for _, existing := range needs {
			if existing == need {
				return
			}
		}
		needs = append(needs, need)
	}
	for _, term := range selected {
		if term == "GB200" || term == "GB300" {
			add(term, "architecture")
			add(term, "rack")
		}
	}
	if len(parts) > 0 {
		add(parts[0], topics[0])
	}
	for _, term := range selected {
		add(term, "architecture")
	}
	for _, term := range parts {
		add(term, topics[0])
	}
	for _, topic := range topics {
		for _, term := range append(selected, parts...) {
			add(term, topic)
		}
	}

	return needs
}

func approvedPackReferences(in Input) []RegionKnowledge {
	var out []RegionKnowledge
	for _, ev := range in.Evidence {
		matched, _ := ev.Locator["topic_match"].(bool)
		if !matched || ev.Kind != "knowledge_pack" || !ev.Approved || ev.externalKnowledge {
			continue
		}
		source, _ := ev.Locator["source_revision_id"].(uuid.UUID)
		title, _ := ev.Locator["title"].(string)
		url, _ := ev.Locator["canonical_url"].(string)
		out = append(out, RegionKnowledge{Ref: ev.ID, DocumentID: source.String(), ChunkID: ev.ID.String(), Title: title, Version: ev.PackRevision.String(), SourceURL: url})
	}
	return out
}

// Format only the model excerpt. Immutable source bytes/hash and exact chunk ID
// remain untouched; PDF page separators are whitespace, not table punctuation.
func documentKnowledgeExcerpt(text, query string, budget int) (string, int, int) {
	runes := []rune(text)
	start, end := 0, len(runes)
	if end > budget {
		needle := []rune(strings.ToLower(query))
		hay := []rune(strings.ToLower(text))
		for i := 0; i+len(needle) <= len(hay); i++ {
			if string(hay[i:i+len(needle)]) == string(needle) {
				start = max(0, i-budget/3)
				break
			}
		}
		end = min(len(runes), start+budget)
	}
	excerpt := string(runes[start:end])
	excerpt = strings.ReplaceAll(excerpt, "\r\n", "\n")
	excerpt = strings.ReplaceAll(excerpt, "\f", "\n\n")
	excerpt = strings.Map(func(r rune) rune {
		if r == '\u00ad' || r == '\ufeff' || (unicode.IsControl(r) && r != '\n' && r != '\t') {
			return -1
		}
		return r
	}, excerpt)
	return strings.TrimSpace(excerpt), start, end
}

type documentKnowledgeSearch func(context.Context, uuid.UUID, string, knowledge.Filter, int) ([]knowledge.RetrievedChunk, error)

func addDocumentReferenceKnowledge(ctx context.Context, in *Input, search documentKnowledgeSearch) error {
	needs := documentKnowledgeNeeds(*in)
	used := map[uuid.UUID]bool{}
	for _, ev := range in.Evidence {
		used[ev.ID] = true
	}
	covered, missing := []string{}, []string{}
	remaining := 16000 // task-level character budget, not one arbitrary prefix per document
	fallback := map[string][]knowledge.RetrievedChunk{}
	for index, need := range needs {
		budget := remaining / (len(needs) - index)
		query := need.term
		if need.topic != "explicit" {
			query += " " + need.topic
		}
		chunks, err := search(ctx, *in.PackRevision, query, in.KnowledgeFilter, 3)
		if err != nil {
			return err
		}
		chunks = usableDocumentKnowledge(chunks)
		matched := len(chunks) > 0
		if !matched {
			var exists bool
			chunks, exists = fallback[need.term]
			if !exists {
				chunks, err = search(ctx, *in.PackRevision, need.term, in.KnowledgeFilter, 2)
				if err != nil {
					return err
				}
				chunks = usableDocumentKnowledge(chunks)
				fallback[need.term] = chunks
			}
		}
		included := false
		for _, chunk := range chunks {
			if used[chunk.ChunkId] {
				included = true
				continue
			}
			if budget <= 0 {
				break
			}
			text, start, end := documentKnowledgeExcerpt(chunk.Text, need.term, min(2400, budget))
			if text == "" {
				continue
			}
			used[chunk.ChunkId] = true
			included = true
			size := len([]rune(text))
			remaining -= size
			budget -= size
			in.Evidence = append(in.Evidence, Evidence{ID: chunk.ChunkId, Kind: "knowledge_pack", PackRevision: *in.PackRevision, Approved: true, Text: text, Locator: map[string]any{
				"source_revision_id": chunk.SourceRevisionId, "page": chunk.Page, "section": chunk.Section, "content_hash": chunk.ContentHash, "title": chunk.Title, "publisher": chunk.Publisher, "canonical_url": chunk.CanonicalURL, "document_version": chunk.DocumentVersion,
				"excerpt": start > 0 || end < len([]rune(chunk.Text)), "excerpt_start_rune": start, "excerpt_end_rune": end, "display_normalized": true, "retrieval_query": query, "topic_match": matched,
			}})
		}
		if matched && included {
			covered = append(covered, query)
		} else {
			missing = append(missing, query)
		}
	}
	if in.Context == nil {
		in.Context = map[string]any{}
	}
	in.Context["knowledge_coverage"] = map[string]any{"retrieved_topics": covered, "missing_topics": missing, "note": "Retrieval coverage is not proof of a vendor capability. Missing reference topics must not block explicit project-file extraction."}
	return nil
}

func usableDocumentKnowledge(chunks []knowledge.RetrievedChunk) []knowledge.RetrievedChunk {
	out := make([]knowledge.RetrievedChunk, 0, len(chunks))
	for _, chunk := range chunks {
		text := strings.TrimSpace(chunk.Text)
		if text != "" && !documentPageMarker.MatchString(text) {
			out = append(out, chunk)
		}
	}
	return out
}
