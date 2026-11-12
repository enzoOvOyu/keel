package skill

import (
	"context"
	"encoding/json"
)

// EngineeringPlan interprets source structure, never grants permission to write facts.
// Paths describe source semantics; they are not CMDB column names.
type EngineeringPlan struct {
	Regions  []EngineeringRegion `json:"regions"`
	Warnings []string            `json:"warnings"`
}
type NamingRule struct {
	Column      int    `json:"source_column"`
	Pattern     string `json:"pattern"`
	Description string `json:"description"`
}
type EngineeringRegion struct {
	NamingRules []NamingRule         `json:"naming_rules,omitempty"`
	Name        string               `json:"name"`
	Kind        string               `json:"kind"`
	Start       int                  `json:"start_row"`
	End         int                  `json:"end_row"`
	Required    []int                `json:"required_columns"`
	Groups      []int                `json:"group_columns"`
	Bindings    []EngineeringBinding `json:"bindings"`
}
type EngineeringBinding struct {
	Column int    `json:"column"`
	Path   string `json:"path"`
	Unit   string `json:"unit,omitempty"`
}

func (r Runner) Understand(ctx context.Context, in Input) (Result, *EngineeringPlan, error) {
	in.Task = "document_semantics"
	in.EntityTypes = []string{"engineering_plan"}
	in.MaxCandidates = 1
	integer := map[string]any{"type": "integer", "minimum": 1}
	indexes := map[string]any{"type": "array", "items": integer}
	binding := map[string]any{"type": "object", "additionalProperties": false, "required": []string{"column", "path"}, "properties": map[string]any{
		"column": integer, "path": map[string]any{"type": "string", "pattern": `^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`}, "unit": map[string]any{"type": "string"},
	}}
	naming := map[string]any{"type": "object", "additionalProperties": false, "required": []string{"source_column", "pattern", "description"}, "properties": map[string]any{"source_column": integer, "pattern": map[string]any{"type": "string"}, "description": map[string]any{"type": "string"}}}
	region := map[string]any{"type": "object", "additionalProperties": false, "required": []string{"name", "kind", "start_row", "end_row", "required_columns", "group_columns", "bindings"}, "properties": map[string]any{
		"name": map[string]any{"type": "string"}, "kind": map[string]any{"type": "string", "enum": []string{"device", "physical_connection", "rack_placement", "component", "material_summary", "engineering_evidence"}},
		"naming_rules": map[string]any{"type": "array", "items": naming}, "start_row": integer, "end_row": integer, "required_columns": indexes, "group_columns": indexes, "bindings": map[string]any{"type": "array", "items": binding, "minItems": 1},
	}}
	in.Attributes = map[string]any{"regions": map[string]any{"type": "array", "items": region, "minItems": 1}}
	result, err := r.Run(ctx, in)
	if err != nil {
		return result, nil, err
	}
	var out struct {
		Candidates []struct {
			Attributes EngineeringPlan `json:"attributes"`
		} `json:"candidates"`
		Warnings []string `json:"warnings"`
	}
	if err = json.Unmarshal(result.Envelope, &out); err != nil {
		return result, nil, err
	}
	if len(out.Candidates) != 1 {
		return result, nil, ErrInvalid
	}
	plan := out.Candidates[0].Attributes
	plan.Warnings = out.Warnings
	return result, &plan, nil
}
