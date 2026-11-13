package cmdb

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Opt-in, read-only execution plans over a representative captured revision.
// This checks the actual response SQL, including page-first evidence enrichment.
func TestTopologyOverviewReadPlans(t *testing.T) {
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
	var tenant uuid.UUID
	if err = pool.QueryRow(ctx, `SELECT tenant_id FROM cmdb.revision WHERE revision_id=$1`, revision).Scan(&tenant); err != nil {
		t.Fatal(err)
	}
	scope := topologyRead{Args: []any{tenant, uuid.MustParse(revision), "planned", uuid.Nil, ""}}
	checks := []struct {
		name, sql string
		args      []any
	}{
		{"global", overviewLocationSummarySQL, append(append([]any{}, scope.Args...), "", 49)},
		{"network", overviewNetworkResponseSQL(scope, "network", "role_summary"), append(append([]any{}, scope.Args...), "", 81, "", 33)},
		{"network-racks", overviewNetworkResponseSQL(scope, "network", "architecture"), append(append([]any{}, scope.Args...), "", 81, "", 33)},
	}
	for _, c := range checks {
		t.Run(c.name, func(t *testing.T) {
			var raw []byte
			if err := pool.QueryRow(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+c.sql, c.args...).Scan(&raw); err != nil {
				t.Fatal(err)
			}
			var plans []map[string]any
			if err := json.Unmarshal(raw, &plans); err != nil {
				t.Fatal(err)
			}
			if c.name == "global" {
				var inspect func(any)
				inspect = func(v any) {
					switch v := v.(type) {
					case map[string]any:
						if table, _ := v["Relation Name"].(string); table == "network_port_period" || table == "connection_period" || table == "physical_connection" {
							t.Errorf("location summary scanned %s", table)
						}
						for _, value := range v {
							inspect(value)
						}
					case []any:
						for _, value := range v {
							inspect(value)
						}
					}
				}
				inspect(plans[0])
			}
			t.Logf("actual response SQL execution: %.2f ms", plans[0]["Execution Time"])
			if dir := os.Getenv("TOPOLOGY_PLAN_OUTPUT"); dir != "" {
				if err := os.WriteFile(filepath.Join(dir, c.name+"-plan.json"), raw, 0600); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
