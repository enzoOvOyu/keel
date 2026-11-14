package kickoff

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"testing"
)

// Read-only SQL fixtures exercise the production projection without creating
// tenants, imports or engineering facts.
func TestReviewTriage(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	cases := []struct {
		name, issue, entity, a, b, want string
		rules                           []string
	}{
		{"complete cable waits for binding", "CONNECTION_ENDPOINTS_REQUIRED", "physical_connection", "leaf/E1", "spine/E1", "dependency", []string{"CONNECTION_ENDPOINTS_REQUIRED"}},
		{"missing endpoint needs input", "CONNECTION_ENDPOINTS_REQUIRED", "physical_connection", "leaf/E1", "", "attention", []string{"CONNECTION_ENDPOINTS_REQUIRED"}},
		{"self connection is not a dependency", "CONNECTION_ENDPOINTS_REQUIRED", "physical_connection", "leaf/E1", "leaf/E1", "attention", []string{"CONNECTION_ENDPOINTS_REQUIRED"}},
		{"ambiguity is actionable", "CONNECTION_ENDPOINT_AMBIGUOUS", "physical_connection", "leaf/E1", "spine/E1", "attention", []string{"CONNECTION_ENDPOINT_AMBIGUOUS"}},
		{"model dependency cannot hide source warning", "MODEL_REVISION_REQUIRED", "device", "", "", "attention", []string{"source_review", "MODEL_REVISION_REQUIRED"}},
		{"model dependency", "MODEL_REVISION_REQUIRED", "device", "", "", "dependency", []string{"MODEL_REVISION_REQUIRED"}},
		{"unmapped optional reference columns do not require asset approval", "SCENARIO_INPUT_REQUIRED", "material_summary", "", "", "reference", []string{"unmapped_fields", "SCENARIO_INPUT_REQUIRED"}},
		{"reference conflict stays visible", "SCENARIO_INPUT_REQUIRED", "material_summary", "", "", "attention", []string{"source_review", "SCENARIO_INPUT_REQUIRED"}},
		{"material is reference", "SCENARIO_INPUT_REQUIRED", "material_summary", "", "", "reference", []string{"SCENARIO_INPUT_REQUIRED"}},
		{"other scenario gaps stay visible", "SCENARIO_INPUT_REQUIRED", "interface", "", "", "attention", []string{"SCENARIO_INPUT_REQUIRED"}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			rules := []map[string]string{}
			for _, r := range tt.rules {
				rules = append(rules, map[string]string{"rule_id": r})
			}
			row := map[string]any{"review_state": "needs_input", "issue_type": tt.issue, "rule_results": rules, "content": map[string]any{"entity_type": tt.entity, "attributes": map[string]string{"endpoint_a": tt.a, "endpoint_b": tt.b}, "field_evidence": []string{"evidence"}}}
			raw, _ := json.Marshal(row)
			var got string
			err := pool.QueryRow(ctx, `SELECT `+reviewLaneSQL+` FROM jsonb_to_record($1::jsonb) AS c(planning_generation_id uuid,committed_at timestamptz,review_state text,issue_type text,rule_results jsonb,content jsonb)`, raw).Scan(&got)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
		})
	}
}
