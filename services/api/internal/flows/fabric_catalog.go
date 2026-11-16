package flows

import (
	"embed"
	"encoding/json"
	f "keel/services/api/internal/flowsclient"
)

//go:embed collect-input-schema.json collect-output-schema.json fabric-switch-collect.yaml
var fabricResources embed.FS

func fabricCollectionDefinition() f.AutoJobDefinition {
	schema := func(name string) map[string]any {
		raw, e := fabricResources.ReadFile(name)
		if e != nil {
			panic(e)
		}
		var v map[string]any
		if e = json.Unmarshal(raw, &v); e != nil {
			panic(e)
		}
		return v
	}
	return f.AutoJobDefinition{TaskKey: "fabric.switch_collect.v1", DisplayName: "Network device discovery (Cumulus Linux)", Domain: "fabric", InputSchemaVersion: "fabric.collection.input.v1", OutputSchemaVersion: "fabric.collection.output.v1", TargetTypes: []string{"switch", "router"}, RequiredPermissions: []string{"fabric.deploy", "autojobs.execution.launch"}, Capabilities: f.FlowCapabilities{SupportsCancel: true}, DocumentationRef: "contracts/FABRIC-API-BASELINE.md", InputSchema: schema("collect-input-schema.json"), OutputSchema: schema("collect-output-schema.json")}
}
