package fabric

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"keel/services/api/internal/iam"
)

// A malformed device result is local to that target. The protocol-wide Flows
// validation remains visible, while Fabric independently validates each canonical
// device record before accepting its facts. Raw optional evidence is not a gate.
func decodeDeviceResults[T any](outputs *map[string]any, version, schema string, assets []uuid.UUID) (map[uuid.UUID]T, map[uuid.UUID]string) {
	result := map[uuid.UUID]T{}
	issues := map[uuid.UUID]string{}
	allowed := map[uuid.UUID]bool{}
	for _, id := range assets {
		allowed[id] = true
		issues[id] = "Device did not return a result"
	}
	if outputs == nil || (*outputs)["schema_version"] != version {
		for id := range issues {
			issues[id] = "Unsupported or missing output schema version"
		}
		return result, issues
	}
	var records []json.RawMessage
	if json.Unmarshal(jsonBytes((*outputs)["targets"]), &records) != nil {
		for id := range issues {
			issues[id] = "Device results are not an array"
		}
		return result, issues
	}
	seen := map[uuid.UUID]string{}
	for _, raw := range records {
		var header struct {
			Asset uuid.UUID `json:"asset_id"`
		}
		if json.Unmarshal(raw, &header) != nil || !allowed[header.Asset] {
			continue
		}
		var value any
		if json.Unmarshal(raw, &value) != nil {
			continue
		}
		canonical := string(jsonBytes(value))
		if previous, ok := seen[header.Asset]; ok {
			if previous != canonical {
				delete(result, header.Asset)
				issues[header.Asset] = "Conflicting duplicate results for the same original CI"
			}
			continue
		}
		seen[header.Asset] = canonical
		if e := validateConfiguration(schema, value); e != nil {
			message := e.Error()
			var failure *iam.Failure
			if errors.As(e, &failure) {
				message = failure.Message
			}
			issues[header.Asset] = fmt.Sprintf("Device output: %s", message)
			continue
		}
		var item T
		if e := json.Unmarshal(raw, &item); e != nil {
			issues[header.Asset] = "Invalid canonical device result: " + e.Error()
			continue
		}
		result[header.Asset] = item
		delete(issues, header.Asset)
	}
	return result, issues
}
