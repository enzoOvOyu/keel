package skill

import (
	"context"
	"github.com/google/uuid"
	"regexp"
	"strings"
)

var engineeringFamilyTerm = regexp.MustCompile(`(?i)\b(?:GB200|GB300|B200|B300|H100|H200|SN[0-9]{4})\b`)

func (r EngineeringSkillRunner) addReferenceKnowledge(ctx context.Context, in *Input) error {
	if in.PackRevision == nil || r.Knowledge == nil {
		return nil
	}
	documentPlan := in.Task == "document_semantics" && len(in.EntityTypes) == 1 && in.EntityTypes[0] == "engineering_plan"
	sourceRoles := in.Task == "cross_file_resolution" && len(in.EntityTypes) == 1 && in.EntityTypes[0] == "engineering_role"
	// First establish what the workbook actually says. Use the pinned pack for
	// typed interpretation questions and role inference, rather than attaching
	// the same equipment excerpts to every structural range and repair attempt.
	if documentPlan && in.RecognitionFocus == nil && in.KnowledgeQuery == "" && in.SourceBounds != nil {
		return nil
	}
	if documentPlan || sourceRoles {
		return addDocumentReferenceKnowledge(ctx, in, r.Knowledge.Search)
	}
	queries := []string{}
	seen := map[string]bool{}
	add := func(q string) {
		q = strings.TrimSpace(q)
		if q != "" && !seen[q] && len(queries) < 6 {
			seen[q] = true
			queries = append(queries, q)
		}
	}
	if in.KnowledgeQuery != "" {
		add(in.KnowledgeQuery)
	} else {
		// Source terminology is the strongest retrieval hint; selected families provide
		// additional context, not a restriction that hides mixed-project evidence.
		for _, ev := range in.Evidence {
			if ev.Kind == "project_file" {
				for _, term := range engineeringFamilyTerm.FindAllString(ev.Text, -1) {
					add(strings.ToUpper(term))
				}
			}
		}
		for _, family := range in.EquipmentProfiles {
			add(strings.ToUpper(family))
		}
	}
	used := map[uuid.UUID]bool{}
	for _, ev := range in.Evidence {
		used[ev.ID] = true
	}
	limit := 1
	if in.KnowledgeQuery != "" {
		limit = 4
	}
	for _, query := range queries {
		chunks, err := r.Knowledge.Search(ctx, *in.PackRevision, query, in.KnowledgeFilter, limit)
		if err != nil {
			return err
		}
		for _, chunk := range chunks {
			if used[chunk.ChunkId] {
				continue
			}
			used[chunk.ChunkId] = true
			text := []rune(chunk.Text)
			// A bounded excerpt supplements the source rows; never replace the project
			// evidence with a full hardware manual in the model context.
			excerpt := len(text) > 1000
			if excerpt {
				text = text[:1000]
			}
			in.Evidence = append(in.Evidence, Evidence{ID: chunk.ChunkId, Kind: "knowledge_pack", PackRevision: *in.PackRevision, Approved: true, Text: string(text), Locator: map[string]any{"source_revision_id": chunk.SourceRevisionId, "page": chunk.Page, "section": chunk.Section, "content_hash": chunk.ContentHash, "title": chunk.Title, "publisher": chunk.Publisher, "canonical_url": chunk.CanonicalURL, "document_version": chunk.DocumentVersion, "excerpt": excerpt}})
		}
	}
	return nil
}
