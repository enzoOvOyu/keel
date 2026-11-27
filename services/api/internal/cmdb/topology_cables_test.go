package cmdb

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/iam"
	api "keel/services/api/internal/platform/httpapi"
)

func TestTopologyCableEndpointOrder(t *testing.T) {
	revision := os.Getenv("TOPOLOGY_PLAN_REVISION")
	if revision == "" {
		t.Skip("representative read-only revision required")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var tenant, project uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT tenant_id,project_id FROM cmdb.revision WHERE revision_id=$1`, revision).Scan(&tenant, &project); err != nil {
		t.Fatal(err)
	}
	s := &Service{IAM: &iam.Service{Pool: pool}}
	r, _ := http.NewRequestWithContext(ctx, "GET", "http://localhost/topology/connections?view=cables&cable_order=endpoint", nil)
	read := topologyRead{Args: []any{tenant, uuid.MustParse(revision), "planned", uuid.Nil, ""},
		Context: api.TopologyContext{ProjectId: project}, Limit: 24}
	seen := map[uuid.UUID]bool{}
	for i := 0; i < 2; i++ {
		w := httptest.NewRecorder()
		if err := s.topologyCableWindow(w, r, read, uuid.Nil, uuid.Nil, uuid.Nil); err != nil {
			t.Fatal(err)
		}
		var body api.TopologyConnections
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.CableColumns == nil || len(*body.CableColumns) != 24 {
			t.Fatal("expected a full cable window")
		}
		for _, column := range *body.CableColumns {
			if seen[column.ColumnId] {
				t.Fatalf("duplicate cable %v", column.ColumnId)
			}
			seen[column.ColumnId] = true
		}
		if body.NextCursor == nil {
			t.Fatal("expected subsequent columns")
		}
		raw, err := base64.RawURLEncoding.DecodeString(*body.NextCursor)
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(raw, &read.Cursor); err != nil {
			t.Fatal(err)
		}
		if read.Cursor.Key == "" {
			t.Fatal("expected compound endpoint ordering key")
		}
	}
}
