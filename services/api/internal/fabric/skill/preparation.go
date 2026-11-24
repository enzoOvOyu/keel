// Package skill contains bounded Fabric task definitions; execution stays in Go and the shared AI Gateway.
package skill

import (
	_ "embed"
	"encoding/json"
)

const Version = "fabric-preparation.v1"

//go:embed PREPARATION-SKILL.md
var PreparationPrompt string

func PreparationSchema(groups, chunks []string) json.RawMessage {
	citations := map[string]any{"type": "array", "maxItems": 3, "items": map[string]any{"type": "string"}}
	if len(chunks) == 0 {
		citations["maxItems"] = 0
	} else {
		citations["items"] = map[string]any{"type": "string", "enum": chunks}
	}
	schema := map[string]any{"type": "object", "additionalProperties": false, "required": []string{"summary", "advice"}, "properties": map[string]any{
		"summary": map[string]any{"type": "string", "maxLength": 160},
		"advice": map[string]any{"type": "array", "maxItems": 8, "items": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"group_ref", "finding", "recommendation", "knowledge_chunk_ids"}, "properties": map[string]any{
			"group_ref": map[string]any{"type": "string", "enum": groups}, "finding": map[string]any{"type": "string", "maxLength": 100}, "recommendation": map[string]any{"type": "string", "maxLength": 240}, "knowledge_chunk_ids": citations,
		}}}}}
	raw, _ := json.Marshal(schema)
	return raw
}

const NetworkPlanVersion = "fabric-network-plan.v7"

//go:embed NETWORK-PLAN-SKILL.md
var NetworkPlanPrompt string

func NetworkPlanSchema(keys, profiles, chunks, findings []string, configuration map[string]any) json.RawMessage {
	id := map[string]any{"type": []string{"string", "null"}}
	if len(profiles) > 0 {
		values := []any{nil}
		for _, v := range profiles {
			values = append(values, v)
		}
		id["enum"] = values
	} else {
		id["type"] = "null"
	}
	cites := map[string]any{"type": "array", "maxItems": 3, "items": map[string]any{"type": "string"}}
	if len(chunks) > 0 {
		cites["items"] = map[string]any{"type": "string", "enum": chunks}
	} else {
		cites["maxItems"] = 0
	}
	findingCodes := map[string]any{"type": "array", "uniqueItems": true, "maxItems": min(10, len(findings)), "items": map[string]any{"type": "string"}}
	if len(findings) > 0 {
		findingCodes["items"] = map[string]any{"type": "string", "enum": findings}
	}
	fields := map[string]any{
		"decision_key":        map[string]any{"type": "string", "enum": keys},
		"applicability":       map[string]any{"type": "string", "enum": []string{"applicable", "requires_input", "not_applicable"}},
		"profile_id":          id,
		"profile_revision":    map[string]any{"type": []string{"integer", "null"}},
		"recommendation":      map[string]any{"type": "string", "maxLength": 300},
		"knowledge_chunk_ids": cites,
		"finding_codes":       findingCodes,
	}
	decision := map[string]any{
		"type": "object", "additionalProperties": false,
		"required":   []string{"decision_key", "applicability", "profile_id", "profile_revision", "recommendation", "knowledge_chunk_ids"},
		"properties": fields,
	}
	schema := map[string]any{
		"type": "object", "additionalProperties": false, "required": []string{"decisions"},
		"properties": map[string]any{
			"decisions": map[string]any{"type": "array", "minItems": len(keys), "maxItems": len(keys), "items": decision},
		},
	}
	if configuration["components"] != nil {
		schema["components"] = configuration["components"]
		fields["hostname_from_device_name"] = map[string]any{"type": "boolean"}
		fields["port_selection_source"] = map[string]any{"type": []string{"string", "null"}, "enum": []any{"confirmed_connections", nil}}
		fields["configuration"] = map[string]any{"anyOf": []any{map[string]any{"type": "null"}, map[string]any{"$ref": "#/components/schemas/FabricNetworkConfiguration"}}}
		fields["port_defaults"] = map[string]any{"anyOf": []any{map[string]any{"type": "null"}, map[string]any{"$ref": "#/components/schemas/FabricPortSettings"}}}
	}
	raw, _ := json.Marshal(schema)
	return raw
}
