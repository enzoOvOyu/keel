package skill

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"slices"
)

const DocumentPromptVersion = "engineering-document-v16"

func EngineeringClassSchema() map[string]any {
	return map[string]any{"type": "string", "enum": []string{"gpu", "infrastructure", "other"}}
}

// EngineeringPlan interprets source structure, never grants permission to write facts.
// Paths describe source semantics; they are not CMDB column names.
type EngineeringPlan struct {
	Regions             []EngineeringRegion            `json:"regions"`
	Warnings            []string                       `json:"warnings"`
	UnresolvedPortTerms []string                       `json:"unresolved_port_terms,omitempty"`
	KnowledgeQuestions  []RecognitionKnowledgeQuestion `json:"knowledge_questions,omitempty"`
}
type NamingRule struct {
	Column      int    `json:"source_column"`
	Pattern     string `json:"pattern"`
	Description string `json:"description"`
}
type EngineeringRegion struct {
	NamingRules   []NamingRule         `json:"naming_rules,omitempty"`
	Name          string               `json:"name"`
	Kind          string               `json:"kind"`
	Class         string               `json:"engineering_class,omitempty"`
	Start         int                  `json:"start_row"`
	End           int                  `json:"end_row"`
	Required      []int                `json:"required_columns"`
	Groups        []int                `json:"group_columns"`
	Bindings      []EngineeringBinding `json:"bindings"`
	Knowledge     []RegionKnowledge    `json:"knowledge,omitempty"`
	ProjectRefs   []uuid.UUID          `json:"project_evidence_refs,omitempty"`
	KnowledgeRefs []uuid.UUID          `json:"knowledge_evidence_refs,omitempty"`
}
type EngineeringBinding struct {
	Column int    `json:"column"`
	Path   string `json:"path"`
	Unit   string `json:"unit,omitempty"`
}

func (r Runner) Understand(ctx context.Context, in Input) (Result, *EngineeringPlan, error) {
	in.Task = "document_semantics"
	in.promptVersion = DocumentPromptVersion
	in.EntityTypes = []string{"engineering_plan"}
	in.MaxCandidates = 1
	integer := map[string]any{"type": "integer", "minimum": 1}
	indexes := map[string]any{"type": "array", "items": integer}
	references := map[string]any{"type": "array", "maxItems": 8, "items": map[string]any{"type": "string", "format": "uuid"}}
	binding := map[string]any{"type": "object", "additionalProperties": false, "required": []string{"column", "path"}, "properties": map[string]any{
		"column": integer, "path": map[string]any{"type": "string", "pattern": `^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`}, "unit": map[string]any{"type": "string"},
	}}
	naming := map[string]any{"type": "object", "additionalProperties": false, "required": []string{"source_column", "pattern", "description"}, "properties": map[string]any{"source_column": integer, "pattern": map[string]any{"type": "string"}, "description": map[string]any{"type": "string"}}}
	region := map[string]any{"type": "object", "additionalProperties": false, "required": []string{"name", "kind", "start_row", "end_row", "required_columns", "group_columns", "bindings"}, "properties": map[string]any{
		"name": map[string]any{"type": "string"}, "kind": map[string]any{"type": "string", "enum": []string{"device", "physical_connection", "rack_placement", "component", "interface", "material_summary", "engineering_evidence"}},
		"engineering_class":     EngineeringClassSchema(),
		"project_evidence_refs": references, "knowledge_evidence_refs": references,
		"naming_rules": map[string]any{"type": "array", "items": naming}, "start_row": integer, "end_row": integer, "required_columns": indexes, "group_columns": indexes, "bindings": map[string]any{"type": "array", "items": binding, "minItems": 1},
	}}
	in.Attributes = map[string]any{
		"regions":               map[string]any{"type": "array", "items": region, "minItems": 1},
		"unresolved_port_terms": map[string]any{"type": "array", "maxItems": 3, "items": map[string]any{"type": "string", "maxLength": 40}},
		"knowledge_questions": map[string]any{"type": "array", "maxItems": 4, "items": map[string]any{
			"type": "object", "additionalProperties": false, "required": []string{"region", "topic", "terms"},
			"properties": map[string]any{"region": map[string]any{"type": "string"},
				"topic": map[string]any{"type": "string", "enum": []string{"port_notation", "device_identity", "network_purpose", "equipment_specification"}},
				"terms": map[string]any{"type": "array", "minItems": 1, "maxItems": 3, "items": map[string]any{"type": "string", "maxLength": 40}}},
		}},
	}
	var retained []EngineeringRegion
	if in.Context == nil {
		in.Context = map[string]any{}
	}
	in.validateOutput = func(v map[string]any, final bool) error {
		candidates := v["candidates"].([]any)
		if len(candidates) != 1 {
			return ErrInvalid
		}
		c := candidates[0].(map[string]any)
		var plan EngineeringPlan
		if err := json.Unmarshal(marshal(c["attributes"]), &plan); err != nil {
			return err
		}
		// Repair is local to this section and retains previously valid regions.
		if final {
			names := map[string]bool{}
			checked, _ := validateEngineeringPlan(plan, in.SourceBounds)
			for _, region := range checked.Regions {
				names[region.Name] = true
			}
			for _, region := range retained {
				if !names[region.Name] {
					plan.Regions = append(plan.Regions, region)
				}
			}
		}
		typed, semanticIssues := invalidTypedBindings(plan, in)
		valid, issues := validateEngineeringPlan(typed, in.SourceBounds)
		issues = append(semanticIssues, issues...)
		if len(issues) == 0 {
			c["attributes"].(map[string]any)["regions"] = valid.Regions
			return nil
		}
		diagnostic := engineeringPlanDiagnostic(issues)
		if !final {
			retained = valid.Regions
			in.Context["retained_regions"] = retained
		}
		if !final || len(valid.Regions) == 0 {
			return errors.New(diagnostic)
		}
		// Preserve valid interpretations after the single repair attempt. Uncovered
		// source candidates are retained by extraction, not silently deleted.
		c["attributes"].(map[string]any)["regions"] = valid.Regions
		v["warnings"] = append(v["warnings"].([]any), diagnostic)
		return nil
	}
	result, err := r.Run(ctx, in)
	if err != nil || len(result.Envelope) == 0 {
		return result, nil, err
	}
	var out struct {
		Candidates []struct {
			Attributes EngineeringPlan `json:"attributes"`
			References []uuid.UUID     `json:"knowledge_evidence_refs"`
			Fields     []struct {
				Ref *uuid.UUID `json:"knowledge_evidence_ref"`
			} `json:"field_evidence"`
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
	refs := out.Candidates[0].References
	for _, field := range out.Candidates[0].Fields {
		if field.Ref != nil {
			refs = append(refs, *field.Ref)
		}
	}
	for i := range plan.Regions {
		region := &plan.Regions[i]
		region.ProjectRefs = slices.DeleteFunc(region.ProjectRefs, func(ref uuid.UUID) bool {
			for _, e := range in.Evidence {
				if e.ID == ref && e.Kind == "project_file" {
					row, ok := e.Locator["row"].(int)
					return !ok || row < region.Start-2 || row > region.End
				}
			}
			return true
		})
		// Only attach chunks actually cited for this region. Legacy responses
		// can supply a plan-level citation for a single first-pass region.
		cited := region.KnowledgeRefs
		if len(cited) == 0 && in.RecognitionFocus == nil && len(plan.Regions) == 1 {
			cited = refs
		}
		region.Knowledge = result.Knowledge.References(cited)
	}
	return result, &plan, nil
}
