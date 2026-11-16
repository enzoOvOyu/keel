package knowledge

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/iam"
)

func TestFabricBatchRetrieval(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("PostgreSQL required; read only")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	s := &Service{IAM: &iam.Service{Pool: pool}}
	absent, err := s.SearchBatch(ctx, uuid.New(), []string{"ethernet", "RoCE"})
	if err != nil || len(absent) != 0 {
		t.Fatal("unpublished pack leaked knowledge", err)
	}
	pack, err := s.ActiveRevision(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if pack == nil {
		return
	}
	chunks, err := s.SearchBatch(ctx, *pack, []string{"ethernet compute", "RoCE PFC ECN"})
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) > 12 {
		t.Fatal("batch unbounded")
	}
	seen := map[uuid.UUID]bool{}
	for _, v := range chunks {
		if seen[v.ChunkId] || v.ContentHash == "" || v.SourceRevisionId == uuid.Nil {
			t.Fatal("missing or duplicate source identity")
		}
		seen[v.ChunkId] = true
	}
	t.Logf("pinned approved reference chunks: %d", len(chunks))
}
