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

const NetworkPlanVersion = "fabric-network-plan.v6"

//go:embed NETWORK-PLAN-SKILL.md
var NetworkPlanPrompt string

func NetworkPlanSchema(keys, profiles, chunks []string, configurations ...map[string]any) json.RawMessage {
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
	schema := map[string]any{"type": "object", "additionalProperties": false, "required": []string{"summary", "decisions"}, "properties": map[string]any{"summary": map[string]any{"type": "string", "maxLength": 300}, "decisions": map[string]any{"type": "array", "minItems": len(keys), "maxItems": len(keys), "items": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"decision_key", "profile_id", "profile_revision", "recommendation", "knowledge_chunk_ids"}, "properties": map[string]any{"decision_key": map[string]any{"type": "string", "enum": keys}, "profile_id": id, "profile_revision": map[string]any{"type": []string{"integer", "null"}}, "recommendation": map[string]any{"type": "string", "maxLength": 300}, "knowledge_chunk_ids": cites}}}}}
	if len(configurations) > 0 {
		schema["components"] = configurations[0]["components"]
		decision := schema["properties"].(map[string]any)["decisions"].(map[string]any)["items"].(map[string]any)
		fields := decision["properties"].(map[string]any)
		fields["applicability"] = map[string]any{"type": "string", "enum": []string{"applicable", "requires_input", "not_applicable"}}
		decision["required"] = append(decision["required"].([]string), "applicability")
		fields["hostname_from_device_name"] = map[string]any{"type": "boolean"}
		fields["port_selection_source"] = map[string]any{"type": []string{"string", "null"}, "enum": []any{"confirmed_connections", nil}}
		fields["configuration"] = map[string]any{"anyOf": []any{map[string]any{"type": "null"}, map[string]any{"$ref": "#/components/schemas/FabricNetworkConfiguration"}}}
		fields["port_defaults"] = map[string]any{"anyOf": []any{map[string]any{"type": "null"}, map[string]any{"$ref": "#/components/schemas/FabricPortSettings"}}}
	}
	raw, _ := json.Marshal(schema)
	return raw
}
