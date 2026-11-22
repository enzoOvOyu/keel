package kickoff

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"slices"
	"strings"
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
			err := pool.QueryRow(ctx, `SELECT `+baseReviewLaneSQL+` FROM jsonb_to_record($1::jsonb) AS c(planning_generation_id uuid,committed_at timestamptz,review_state text,issue_type text,rule_results jsonb,content jsonb)`, raw).Scan(&got)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestSourceEndpointReviewMatchesCandidateFilters(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	const importID = "00000000-0000-0000-0000-000000000001"
	const fixture = `WITH test_candidates AS (
 SELECT n,('00000000-0000-0000-0000-'||lpad(n::text,12,'0'))::uuid candidate_id,
   import_id::uuid, import_id::uuid source_document_id,NULL::uuid chunk_id,
   CASE WHEN kind='device' THEN 'suggested' ELSE 'needs_input' END review_state, issue_type,
   NULL::timestamptz committed_at, NULL::uuid planning_generation_id, NULL::jsonb domain_plan,
   jsonb_build_array(jsonb_build_object('rule_id',issue_type)) rule_results,
   jsonb_build_object('entity_type',kind,'field_evidence','["sheet evidence"]'::jsonb,
     'attributes',jsonb_build_object('display_name',name,'endpoint_a',a,'endpoint_b',b)) content
 FROM (VALUES
   (1,'00000000-0000-0000-0000-000000000001','device','leaf','','',''),
   (2,'00000000-0000-0000-0000-000000000001','device','spine','','',''),
   (3,'00000000-0000-0000-0000-000000000002','device','isp','','',''),
   (4,'00000000-0000-0000-0000-000000000001','physical_connection','','leaf/E1','spine/E1','CONNECTION_ENDPOINTS_REQUIRED'),
   (5,'00000000-0000-0000-0000-000000000001','physical_connection','','leaf/E2','isp/E1','CONNECTION_ENDPOINTS_REQUIRED'),
   (6,'00000000-0000-0000-0000-000000000001','physical_connection','','peer/E1','isp/E2','CONNECTION_ENDPOINTS_REQUIRED')
 ) inputs(n,import_id,kind,name,a,b,issue_type)
), `
	// Two missing endpoints share one cable without sharing one decision.
	var groups []string
	members := strings.ReplaceAll(sourceEndpointReviewCTE, "kickoff.candidate", "test_candidates")
	if err := pool.QueryRow(ctx, fixture+`review_imports(import_id) AS (VALUES ($1::uuid)), `+members+
		` SELECT array_agg(DISTINCT group_id ORDER BY group_id) FROM source_owner_members`, importID).Scan(&groups); err != nil {
		t.Fatal(err)
	}
	if len(groups) != 2 {
		t.Fatalf("got %d independent endpoint groups, want 2", len(groups))
	}
	for _, tt := range []struct {
		group, lane string
		want        []int32
	}{
		{"", "dependency", []int32{4}},
		{"", "attention", []int32{5, 6}},
		{missingSourceEndpointGroup, "attention", []int32{5, 6}},
		{importID + ":" + missingSourceEndpointGroup, "attention", []int32{5, 6}},
		{missingSourceEndpointGroup, "dependency", nil},
	} {
		prefix, filter := recognitionCandidateFilter(tt.group)
		query := fixture + strings.ReplaceAll(strings.TrimPrefix(prefix, "WITH ")+`SELECT array_agg(c.n ORDER BY c.n)`+filter, "kickoff.candidate", "test_candidates")
		var got []int32
		if err := pool.QueryRow(ctx, query, importID, "", tt.group, tt.lane).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, tt.want) {
			t.Fatalf("group %q lane %q selected %v, want %v", tt.group, tt.lane, got, tt.want)
		}
	}
	for _, group := range groups {
		prefix, filter := recognitionCandidateFilter(group)
		query := fixture + strings.ReplaceAll(strings.TrimPrefix(prefix, "WITH ")+`SELECT array_agg(c.n ORDER BY c.n)`+filter, "kickoff.candidate", "test_candidates")
		var got []int32
		if err := pool.QueryRow(ctx, query, importID, "", group, "attention").Scan(&got); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, []int32{5, 6}) && !slices.Equal(got, []int32{6}) {
			t.Fatalf("expected a stable group for isp or peer, got %v", got)
		}
	}
}
