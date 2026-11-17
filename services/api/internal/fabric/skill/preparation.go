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
