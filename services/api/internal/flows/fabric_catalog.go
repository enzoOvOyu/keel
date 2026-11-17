package flows

import (
	"embed"
	"encoding/json"
	f "keel/services/api/internal/flowsclient"
)

//go:embed collect-input-schema.json collect-output-schema.json fabric-switch-collect.yaml fabric-switch-configure.yaml fabric-switch-commands.yaml configuration-input-schema.json configuration-output-schema.json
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

func fabricConfigurationDefinition() f.AutoJobDefinition {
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
	required := true
	return f.AutoJobDefinition{TaskKey: "fabric.switch_configure.v1", DisplayName: "Network configuration and readback (Cumulus NVUE5.16)", Domain: "fabric", InputSchemaVersion: "fabric.configuration.input.v1", OutputSchemaVersion: "fabric.configuration.output.v1", TargetTypes: []string{"switch", "router"}, RequiredPermissions: []string{"fabric.deploy", "autojobs.execution.launch"}, RequiresConfigArtifact: &required, Capabilities: f.FlowCapabilities{SupportsCancel: true, SupportsDryRun: true}, DocumentationRef: "contracts/FABRIC-API-BASELINE.md", InputSchema: schema("configuration-input-schema.json"), OutputSchema: schema("configuration-output-schema.json")}
}

func fabricReviewedCommandsDefinition() f.AutoJobDefinition {
	d := fabricConfigurationDefinition()
	d.TaskKey = "fabric.switch_commands.v1"
	d.DisplayName = "Reviewed NVUE commands and actual readback"
	return d
}
