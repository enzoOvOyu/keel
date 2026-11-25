package flows

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/santhosh-tekuri/jsonschema/v6"
	f "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
)

func definitions() []f.AutoJobDefinition {
	out := []f.AutoJobDefinition{}
	for _, domain := range []string{"fabric", "provision"} {
		field := "message"
		if domain == "provision" {
			field = "note"
		}
		out = append(out, f.AutoJobDefinition{TaskKey: domain + ".adapter_check.v1", DisplayName: strings.Title(domain) + " adapter check", Domain: f.AutoJobDefinitionDomain(domain), InputSchemaVersion: domain + ".adapter-check.input.v1", OutputSchemaVersion: domain + ".adapter-check.output.v1", TargetTypes: []string{}, RequiredPermissions: []string{"autojobs.execution.launch"}, Capabilities: f.FlowCapabilities{SupportsCancel: true, SupportsDryRun: true}, DocumentationRef: "09-future-modules/KESTRA-ADOPTION-AND-INTEGRATION.md#8-implementation-order", InputSchema: map[string]any{"type": "object", "additionalProperties": false, "required": []string{field}, "properties": map[string]any{field: map[string]any{"type": "string", "minLength": 1, "maxLength": 2000}}}, OutputSchema: map[string]any{"type": "object", "required": []string{"domain", field}, "properties": map[string]any{"domain": map[string]any{"const": domain}, field: map[string]any{"type": "string"}}}})
	}
	return append(out, fabricCollectionDefinition(), fabricConfigurationDefinition(), fabricReviewedCommandsDefinition(), deliveryTestDefinition(), specialistTaskDefinition())
}
func validate(schema map[string]any, value any) error {
	data, e := json.Marshal(schema)
	if e != nil {
		return e
	}
	var resource any
	if e = json.Unmarshal(data, &resource); e != nil {
		return e
	}
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	if e := c.AddResource("urn:keel:job", resource); e != nil {
		return e
	}
	s, e := c.Compile("urn:keel:job")
	if e != nil {
		return e
	}
	return s.Validate(value)
}
func (s *Service) Bootstrap(ctx context.Context) error {
	for _, d := range definitions() {
		b, _ := json.Marshal(d)
		conflict := " ON CONFLICT(task_key) DO NOTHING"
		if d.TaskKey == "fabric.switch_collect.v1" || d.TaskKey == "fabric.switch_configure.v1" || d.TaskKey == "fabric.switch_commands.v1" {
			conflict = " ON CONFLICT(task_key) DO UPDATE SET definition=excluded.definition WHERE flows.job_definition.domain=excluded.domain"
		}
		_, e := s.IAM.Pool.Exec(ctx, `INSERT INTO flows.job_definition(task_key,domain,definition) VALUES($1,$2,$3)`+conflict, d.TaskKey, d.Domain, b)
		if e != nil {
			return e
		}
	}
	return nil
}
func (s *Service) definition(ctx context.Context, key string) (out f.AutoJobDefinition, e error) {
	var b []byte
	e = s.IAM.Pool.QueryRow(ctx, `SELECT definition FROM flows.job_definition WHERE task_key=$1`, key).Scan(&b)
	if e == nil {
		e = json.Unmarshal(b, &out)
	}
	return
}
func namespace(project uuid.UUID) string {
	return "keel.p" + strings.ReplaceAll(project.String(), "-", "")
}
func (s *Service) context(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "flows.read", false)
	if e != nil {
		return e
	}
	var config struct {
		Version string `json:"version"`
	}
	if e = s.Adapter.JSON(r.Context(), "GET", "/api/v1/configs", nil, &config); e != nil {
		return dependency(e)
	}
	ns := namespace(p)
	var found struct {
		Results []struct {
			Namespace string `json:"namespace"`
		}
	}
	query := "/api/v1/main/flows/search?size=1&filters[namespace][EQUALS]=" + ns
	if e = s.Adapter.JSON(r.Context(), "GET", query, nil, &found); e != nil {
		return dependency(e)
	}
	verified := len(found.Results) > 0 && found.Results[0].Namespace == ns
	iam.JSON(w, 200, f.FlowsContext{ProjectId: p, Namespace: ns, Version: config.Version, Authenticated: true, NamespaceVerified: verified, NativeBase: fmt.Sprintf("/api/v1/flows/native/%s/", p)})
	return nil
}
