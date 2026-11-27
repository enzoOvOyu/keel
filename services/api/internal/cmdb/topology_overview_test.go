package cmdb

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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
			tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			if c.name != "global" {
				if _, err = tx.Exec(ctx, "SET LOCAL jit=off"); err != nil {
					t.Fatal(err)
				}
			}
			var raw []byte
			if err := tx.QueryRow(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+c.sql, c.args...).Scan(&raw); err != nil {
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

// This fixture is an existing immutable import, never a seeded or rewritten project.
func TestTopologyNvl72OverviewSnapshot(t *testing.T) {
	revision := os.Getenv("TOPOLOGY_NVL72_REVISION")
	if revision == "" {
		t.Skip("read-only NVL72 import revision required")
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
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SET LOCAL jit=off"); err != nil {
		t.Fatal(err)
	}
	scope := topologyRead{Args: []any{tenant, uuid.MustParse(revision), "planned", uuid.Nil, ""}}
	var total, groupTotal, unplacedTotal int
	var raw []byte
	if err = tx.QueryRow(ctx, overviewLocationSummarySQL, append(append([]any{}, scope.Args...), "", 1000)...).Scan(&total, &groupTotal, &unplacedTotal, &raw); err != nil {
		t.Fatal(err)
	}
	var groups []struct {
		Kind       string `json:"kind"`
		Assets     int    `json:"asset_count"`
		Systems    int    `json:"rack_scale_system_count"`
		Trays      int    `json:"compute_tray_count"`
		Management int    `json:"management_server_count"`
		Storage    int    `json:"storage_count"`
		Servers    int    `json:"server_count"`
		GPU        *int   `json:"expected_gpu_count"`
	}
	if err = json.Unmarshal(raw, &groups); err != nil {
		t.Fatal(err)
	}
	var systems, trays, servers, management, storage, unplaced int
	for _, g := range groups {
		if g.Kind == "unplaced" {
			unplaced += g.Assets
		}
		systems += g.Systems
		trays += g.Trays
		servers += g.Servers
		management += g.Management
		storage += g.Storage
		if g.Systems > 0 && (g.Trays != 18*g.Systems || g.GPU == nil || *g.GPU != 72*g.Systems) {
			t.Fatalf("NVL72 root GPU or tray count duplicated/lost: %+v", g)
		}
	}
	if groupTotal != len(groups) || unplaced != unplacedTotal {
		t.Fatalf("location totals: groups=%d/%d, unplaced=%d/%d", len(groups), groupTotal, unplaced, unplacedTotal)
	}
	if systems != 18 || trays != 324 || servers != 0 || management != 28 || storage != 84 {
		t.Fatalf("canonical inventory counts: systems=%d trays=%d servers=%d management=%d storage=%d", systems, trays, servers, management, storage)
	}
	var catalog []struct {
		Key         string `json:"key"`
		Connections int    `json:"connections"`
	}
	if err = tx.QueryRow(ctx, topologyNetworkScopesSQL, scope.Args...).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &catalog); err != nil {
		t.Fatal(err)
	}
	connectionsByScope := make(map[string]int, len(catalog))
	for _, scope := range catalog {
		connectionsByScope[scope.Key] = scope.Connections
	}
	for _, plane := range []string{"compute_pa", "compute_pb"} {
		selected := scope
		selected.NetworkScope = "reviewed:nvl72:" + plane
		var links int
		if err := tx.QueryRow(ctx, topologyQueryCTE(selected)+` SELECT count(*) FROM links WHERE integrity='complete'`, selected.Args...).Scan(&links); err != nil {
			t.Fatal(err)
		}
		if count := connectionsByScope[selected.NetworkScope]; count != 2592 || links != count {
			t.Fatalf("%s must identify the same 2592 complete connections in catalogue and point queries, got %d and %d", selected.NetworkScope, count, links)
		}
	}
	t.Logf("inventory: systems=%d trays=%d standalone servers=%d", systems, trays, servers)
	for _, grouping := range []string{"role_summary", "architecture"} {
		var key string
		var included, links, complete, n int
		var gr, br, sr, ids []byte
		var hardware bool
		args := append(append([]any{}, scope.Args...), "", 81, "", 33)
		if err = tx.QueryRow(ctx, overviewNetworkResponseSQL(scope, "network", grouping), args...).Scan(&key, &total, &included, &links, &complete, &n, &gr, &br, &sr, &hardware, &ids); err != nil {
			t.Fatal(err)
		}
		var scopes []struct {
			Key   string `json:"key"`
			Count int    `json:"count"`
		}
		if err = json.Unmarshal(sr, &scopes); err != nil {
			t.Fatal(err)
		}
		found := map[string]int{}
		for _, s := range scopes {
			found[s.Key] = s.Count
		}
		for key, expected := range map[string]int{"compute_pa": 2592, "compute_pb": 2592, "north_south": 1416, "oob": 398, "power_management": 152} {
			if found["reviewed:nvl72:"+key] != expected {
				t.Fatalf("reviewed NVL72 scope %s: want %d, got %s", key, expected, sr)
			}
		}
		if hardware {
			t.Fatal("assembly must not fabricate NVLink hardware relationships")
		}
		if grouping == "architecture" {
			var hostGroups []struct {
				Type  string     `json:"asset_type"`
				Rack  *uuid.UUID `json:"parent_ci_id"`
				Count int        `json:"compute_tray_count"`
			}
			if err = json.Unmarshal(gr, &hostGroups); err != nil {
				t.Fatal(err)
			}
			var trayCount int
			for _, g := range hostGroups {
				if g.Type == "compute_tray" {
					if g.Rack == nil {
						t.Fatal("tray group lost explicit parent rack context")
					}
					trayCount += g.Count
				}
			}
			if trayCount != 324 {
				t.Fatalf("tray directory must stay separate from ordinary servers: %d", trayCount)
			}
		}
		t.Logf("%s scopes: %s", grouping, sr)
	}
}
