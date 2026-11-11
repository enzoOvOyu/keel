package skill

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
)

func TestDocumentMappingIsCandidateOnly(t *testing.T) {
	imp, project, source, ref := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	input := Input{ImportID: imp, ProjectID: project, SourceID: source, Authorized: true, AIAllowed: true,
		Evidence: []Evidence{{ID: ref, ImportID: imp, ProjectID: project, SourceID: source, Kind: "project_file", Column: "Node label", Text: `{"source_column":"Node label","value":"leaf-1"}`, Raw: "leaf-1", Locator: map[string]any{"kind": "csv", "row": 2, "column": "1"}}}}
	calls := 0
	runner := EngineeringSkillRunner{Gateway: gatewayFunc(func(_ context.Context, req Request) (Response, error) {
		calls++
		attrs := map[string]any{"source_column": "Node label", "target_field_path": "endpoint_a_device", "intent": "physical_connectivity", "normalizer": "trim"}
		refs := []any{}
		for k := range attrs {
			refs = append(refs, map[string]any{"field_path": k, "source_kind": "project_file", "project_evidence_ref": ref})
		}
		return Response{JSON: marshal(map[string]any{"candidates": []any{map[string]any{"entity_type": "field_mapping", "attributes": attrs, "field_evidence": refs, "unresolved_fields": []string{}, "warnings": []string{}}}, "warnings": []string{}})}, nil
	})}
	result, suggestion, err := runner.SuggestMapping(context.Background(), input, []string{"Node label"}, []string{"endpoint_a_device"})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || len(suggestion.Fields) != 1 || suggestion.Fields[0].TargetFieldPath != "endpoint_a_device" || suggestion.Intent != "physical_connectivity" {
		t.Fatal(suggestion, calls)
	}
	var envelope map[string]any
	json.Unmarshal(result.Envelope, &envelope)
	if envelope["knowledge_pack_revision"] != nil || envelope["candidates"].([]any)[0].(map[string]any)["entity_type"] != "field_mapping" {
		t.Fatal("project mapping became vendor/asset fact")
	}
	input.Task = "model_variant_disambiguation"
	if _, err = runner.Run(context.Background(), input); err == nil || calls != 1 {
		t.Fatal("vendor task bypassed knowledge gate")
	}
}

func TestCrossFileEvidenceScope(t *testing.T) {
	imp, project, first, second, ref := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	in := Input{ImportID: imp, ProjectID: project, SourceID: first, AuthorizedSources: []uuid.UUID{second}, Task: "cross_file_resolution", Authorized: true, AIAllowed: true, EntityTypes: []string{"resolution_advice"}, Attributes: map[string]any{"message": map[string]any{"type": "string"}}, Evidence: []Evidence{{ID: ref, ImportID: imp, ProjectID: project, SourceID: second, Kind: "project_file", Text: "project alias", Locator: map[string]any{"row": 2}}}}
	calls := 0
	runner := Runner{Gateway: gatewayFunc(func(context.Context, Request) (Response, error) {
		calls++
		return Response{JSON: marshal(map[string]any{"candidates": []any{map[string]any{"entity_type": "resolution_advice", "attributes": map[string]any{"message": "Alias requires human confirmation"}, "field_evidence": []any{map[string]any{"field_path": "message", "source_kind": "project_file", "project_evidence_ref": ref}}, "warnings": []string{}, "unresolved_fields": []string{}}}, "warnings": []string{}})}, nil
	})}
	if _, err := runner.Run(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	in.AuthorizedSources = nil
	if _, err := runner.Run(context.Background(), in); err == nil || calls != 1 {
		t.Fatal("unapproved source sent to model")
	}
}
