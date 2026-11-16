package skill

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestEngineeringPlanSourceValidation(t *testing.T) {
	bounds := &SourceBounds{Start: 20, End: 90, Columns: 5, Spans: []SourceSpan{{Start: 20, End: 90, Columns: []int{1, 2}}}}
	good := EngineeringRegion{Name: "left", Kind: "device", Start: 20, End: 90, Bindings: []EngineeringBinding{{Column: 1, Path: "device.name"}}, Required: []int{1}}
	right := good
	right.Name = "right"
	right.Bindings = []EngineeringBinding{{Column: 2, Path: "material.model"}}
	valid, issues := validateEngineeringPlan(EngineeringPlan{Regions: []EngineeringRegion{good, right}}, bounds)
	if len(valid.Regions) != 2 || len(issues) != 0 {
		t.Fatal("legal side-by-side regions rejected", issues)
	}
	for _, change := range []struct {
		name  string
		apply func(*EngineeringRegion)
	}{
		{"reversed", func(r *EngineeringRegion) { r.Start = 80; r.End = 30 }},
		{"outside_row", func(r *EngineeringRegion) { r.End = 91 }},
		{"outside_column", func(r *EngineeringRegion) { r.Bindings = []EngineeringBinding{{Column: 6, Path: "device.name"}} }},
		{"outside_required", func(r *EngineeringRegion) { r.Required = []int{6} }},
		{"invalid_naming", func(r *EngineeringRegion) { r.NamingRules = []NamingRule{{Column: 1, Pattern: "["}} }},
	} {
		t.Run(change.name, func(t *testing.T) {
			r := good
			change.apply(&r)
			v, err := validateEngineeringPlan(EngineeringPlan{Regions: []EngineeringRegion{r, right}}, bounds)
			if len(err) == 0 || len(v.Regions) != 1 {
				t.Fatal(v, err)
			}
		})
	}
	_, issues = validateEngineeringPlan(EngineeringPlan{Regions: []EngineeringRegion{good}}, bounds)
	if len(issues) == 0 || !strings.Contains(issues[0], "uncovered columns [2]") {
		t.Fatal(issues)
	}
}

func TestUnderstandRepairsCoordinatesOnceAndRetainsValidRegions(t *testing.T) {
	project, imp, source, ref := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	in := Input{Authorized: true, AIAllowed: true, ProjectID: project, ImportID: imp, SourceID: source, SourceBounds: &SourceBounds{Start: 20, End: 22, Columns: 2, Spans: []SourceSpan{{Start: 20, End: 22, Columns: []int{1, 2}}}}, Evidence: []Evidence{{ID: ref, ProjectID: project, ImportID: imp, SourceID: source, Kind: "project_file", Text: "original source rows", Locator: map[string]any{"row": 20}}}}
	for _, repairFails := range []bool{false, true} {
		t.Run(map[bool]string{false: "repair", true: "partial_retention"}[repairFails], func(t *testing.T) {
			calls := 0
			runner := Runner{Gateway: gatewayFunc(func(_ context.Context, req Request) (Response, error) {
				calls++
				if calls == 2 && (!req.Repair || !strings.Contains(string(req.Context), "retained_regions")) {
					t.Fatal("semantic repair context missing")
				}
				regions := []EngineeringRegion{{Name: "valid", Kind: "device", Start: 20, End: 22, Required: []int{1}, Groups: []int{}, Bindings: []EngineeringBinding{{Column: 1, Path: "device.name"}}}}
				col := 3
				if calls == 2 && !repairFails {
					col = 2
				}
				regions = append(regions, EngineeringRegion{Name: "repair", Kind: "material_summary", Start: 20, End: 22, Required: []int{}, Groups: []int{}, Bindings: []EngineeringBinding{{Column: col, Path: "material.quantity"}}})
				return Response{JSON: marshal(map[string]any{"candidates": []any{map[string]any{"entity_type": "engineering_plan", "attributes": map[string]any{"regions": regions}, "field_evidence": []any{map[string]any{"field_path": "regions", "source_kind": "project_file", "project_evidence_ref": ref}}, "unresolved_fields": []string{}, "warnings": []string{}}}, "warnings": []string{}})}, nil
			})}
			result, plan, err := runner.Understand(context.Background(), in)
			if err != nil || calls != 2 || result.Attempts != 2 || plan == nil {
				t.Fatal(calls, result, err)
			}
			want := 2
			if repairFails {
				want = 1
			}
			if len(plan.Regions) != want {
				t.Fatal(plan)
			}
			if repairFails && len(plan.Warnings) == 0 {
				t.Fatal("partial interpretation silently accepted")
			}
			var envelope map[string]any
			if err = json.Unmarshal(result.Envelope, &envelope); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestDocumentUnderstandingDeadlineDoesNotChangeOtherTasks(t *testing.T) {
	for _, doc := range []bool{false, true} {
		in := Input{Authorized: true, AIAllowed: true, ImportID: uuid.New(), ProjectID: uuid.New(), SourceID: uuid.New(), Task: "document_semantics", EntityTypes: []string{"asset"}, Attributes: map[string]any{"name": map[string]any{"type": "string"}}}
		in.Evidence = []Evidence{{ID: uuid.New(), ImportID: in.ImportID, ProjectID: in.ProjectID, SourceID: in.SourceID, Kind: "project_file", Locator: map[string]any{}}}
		if doc {
			in.promptVersion = DocumentPromptVersion
		}
		runner := Runner{Gateway: gatewayFunc(func(ctx context.Context, _ Request) (Response, error) {
			deadline, ok := ctx.Deadline()
			want := 30 * time.Second
			if doc {
				want = 90 * time.Second
			}
			if !ok || time.Until(deadline) > want || time.Until(deadline) < want-time.Second {
				t.Fatal("unexpected task deadline", doc, time.Until(deadline))
			}
			return Response{}, ErrDisabled
		})}
		_, _ = runner.Run(context.Background(), in)
	}
}

func TestEngineeringRegionUsesItsOwnColumnExtent(t *testing.T) {
	bounds := &SourceBounds{Start: 20, End: 40, Columns: 5, Spans: []SourceSpan{
		{Start: 20, End: 30, Width: 2, Columns: []int{1, 2}},
		{Start: 31, End: 40, Width: 5, Columns: []int{1, 2, 3, 4, 5}},
	}}
	plan := EngineeringPlan{Regions: []EngineeringRegion{{Name: "narrow", Start: 20, End: 30, Bindings: []EngineeringBinding{{Column: 3, Path: "device.model"}}}}}
	valid, issues := validateEngineeringPlan(plan, bounds)
	if len(valid.Regions) != 0 || len(issues) == 0 || !strings.Contains(issues[0], "column 3 outside") {
		t.Fatal(valid, issues)
	}
}
