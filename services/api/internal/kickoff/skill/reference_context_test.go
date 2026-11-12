package skill

import (
	"context"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/knowledge"
	"os"
	"strings"
	"testing"
)

// Reads the published development pack; no provider calls or engineering writes.
func TestEquipmentHintsRetrievePublishedKnowledge(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("published PostgreSQL knowledge pack required")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var pack *uuid.UUID
	if err = pool.QueryRow(ctx, "SELECT revision_id FROM platform.knowledge_active WHERE singleton").Scan(&pack); err != nil {
		t.Fatal(err)
	}
	if pack == nil {
		t.Skip("no active reference pack")
	}
	source := Evidence{ID: uuid.New(), Kind: "project_file", Text: "Actual equipment: DGX H200. Port leaf01/1 connects gpu01/1."}
	in := Input{PackRevision: pack, EquipmentProfiles: []string{"b300"}, Evidence: []Evidence{source}}
	runner := Runner{Knowledge: &knowledge.Service{IAM: &iam.Service{Pool: pool}}}
	if err = runner.addReferenceKnowledge(ctx, &in); err != nil {
		t.Fatal(err)
	}
	if len(in.Evidence) < 2 || in.Evidence[0].Text != source.Text || in.Evidence[0].ID != source.ID {
		t.Fatal("source was replaced or references absent")
	}
	seen := map[uuid.UUID]bool{}
	for _, ev := range in.Evidence[1:] {
		if seen[ev.ID] || !ev.Approved || ev.PackRevision != *pack || ev.Locator["source_revision_id"] == nil || strings.TrimSpace(ev.Text) == "" {
			t.Fatal("invalid reference provenance")
		}
		seen[ev.ID] = true
	}
}
