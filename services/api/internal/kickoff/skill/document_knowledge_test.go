package skill

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"keel/services/api/internal/kickoff/knowledge"
	c "keel/services/api/internal/kickoffclient"
)

func TestDocumentKnowledgeUsesTopicsAndPreservesFormatAndRefs(t *testing.T) {
	pack, source, id := uuid.New(), uuid.New(), uuid.New()
	in := Input{PackRevision: &pack, EquipmentProfiles: []string{"b300"}, Evidence: []Evidence{{ID: uuid.New(), Kind: "project_file", Text: "SN5610 端口 线缆"}}}
	calls := []string{}
	search := func(_ context.Context, rev uuid.UUID, q string, _ knowledge.Filter, limit int) ([]knowledge.RetrievedChunk, error) {
		if rev != pack || limit < 2 {
			t.Fatal("lost pinned revision or multiple fragments")
		}
		calls = append(calls, q)
		text := strings.Repeat("Introduction. ", 100) + "\nSN5610 port breakout\r\nA\tB\f400G\u00ad transceiver"
		return []knowledge.RetrievedChunk{{KickoffKnowledgeChunk: c.KickoffKnowledgeChunk{ChunkId: id, SourceRevisionId: source, Text: text, ContentHash: "immutable-source-hash"}, Title: "Official switch manual"}}, nil
	}
	if err := addDocumentReferenceKnowledge(context.Background(), &in, search); err != nil {
		t.Fatal(err)
	}
	if len(in.Evidence) != 2 || len(calls) < 2 || !strings.Contains(calls[0], "ports") {
		t.Fatal(calls, in.Evidence)
	}
	ev := in.Evidence[1]
	if !strings.Contains(ev.Text, "port breakout") || strings.ContainsAny(ev.Text, "\f\r\u00ad") || !strings.Contains(ev.Text, "A\tB") {
		t.Fatal("damaged engineering table format", ev.Text)
	}
	if ev.ID != id || ev.PackRevision != pack || ev.Locator["content_hash"] != "immutable-source-hash" {
		t.Fatal("reference rewritten")
	}
	if in.Context["knowledge_coverage"] == nil {
		t.Fatal("missing retrieval coverage")
	}
}

func TestDocumentKnowledgeMissingTopicsDoesNotBlockExtraction(t *testing.T) {
	pack := uuid.New()
	in := Input{PackRevision: &pack, EquipmentProfiles: []string{"h200"}}
	err := addDocumentReferenceKnowledge(context.Background(), &in, func(context.Context, uuid.UUID, string, knowledge.Filter, int) ([]knowledge.RetrievedChunk, error) {
		return nil, nil
	})
	if err != nil || in.Context["knowledge_coverage"] == nil {
		t.Fatal(err)
	}
	text := strings.Repeat("前言", 1600) + "\nH200 端口接口说明\n" + strings.Repeat("附录", 1000)
	excerpt, start, end := documentKnowledgeExcerpt(text, "H200", 1000)
	if start == 0 || end-start > 1000 || !strings.Contains(excerpt, "端口接口说明") {
		t.Fatal(start, end)
	}
}

func TestDocumentKnowledgeSkipsOrphanPDFPageNumbers(t *testing.T) {
	chunks := []knowledge.RetrievedChunk{}
	for _, text := range []string{"27", "vi", "  ", "SN5610 Ethernet ports", "800G QSFP-DD"} {
		chunks = append(chunks, knowledge.RetrievedChunk{KickoffKnowledgeChunk: c.KickoffKnowledgeChunk{Text: text}})
	}
	if got := usableDocumentKnowledge(chunks); len(got) != 2 {
		t.Fatal(got)
	}
}

func TestSelectedGB300RetainsArchitectureAndRackQueries(t *testing.T) {
	in := Input{EquipmentProfiles: []string{"gb300"}, Evidence: []Evidence{
		{Kind: "project_file", Text: "SN5610 ports SN5400 SN2201 MFP7E30 MMS4X00-NM-T cabling rack"},
	}}
	needs := documentKnowledgeNeeds(in)
	if len(needs) > 8 || needs[0] != (documentKnowledgeNeed{"GB300", "architecture"}) || needs[1] != (documentKnowledgeNeed{"GB300", "rack"}) {
		t.Fatal(needs)
	}
}
