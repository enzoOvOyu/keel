package flows

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"gopkg.in/yaml.v3"
	f "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/aigateway"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"
)

func (s *Service) assist(w http.ResponseWriter, r *http.Request) error {
	var in f.FlowAssistantRequest
	if iam.Decode(r, &in) != nil {
		return iam.Invalid
	}
	mode := "ask"
	if in.Mode != nil {
		mode = string(*in.Mode)
	}
	if mode != "ask" && mode != "edit" && mode != "plan" && mode != "fix" {
		return iam.Invalid
	}
	permission := "flows.manage"
	if mode == "ask" {
		permission = "flows.read"
	}
	project, err := s.scope(r, permission, false)
	if err != nil {
		return err
	}
	if strings.TrimSpace(in.Prompt) == "" || utf8.RuneCountInString(in.Prompt) > 16000 || utf8.RuneCountInString(in.Source) > 131072 {
		return iam.Invalid
	}
	if s.Gateway == nil {
		return iam.Unavailable
	}
	// The assistant drafts only. Native validation and explicit human save/execute remain authoritative.
	schema := json.RawMessage(`{"type":"object","additionalProperties":false,"required":["explanation","yaml","script"],"properties":{"explanation":{"type":"string"},"yaml":{"type":"string"},"script":{"type":"string"}}}`)
	domainContext := map[string]any{"request": in.Prompt, "mode": mode, "current_yaml": in.Source, "namespace": namespace(project), "kestra_version": "2.0.7", "task_path": in.TaskPath}
	if in.Messages != nil {
		for _, message := range *in.Messages {
			if message.Role != "user" && message.Role != "assistant" {
				return iam.Invalid
			}
		}
		domainContext["conversation_history"] = in.Messages
	}
	var selected map[string]any
	var document map[string]any
	if in.TaskPath != nil {
		var path []any
		var flow map[string]any
		if json.Unmarshal([]byte(*in.TaskPath), &path) == nil && yaml.Unmarshal([]byte(in.Source), &flow) == nil {
			var node any = flow
			for _, part := range path {
				switch value := node.(type) {
				case map[string]any:
					node = value[fmt.Sprint(part)]
				case []any:
					index, ok := part.(float64)
					if !ok || int(index) < 0 || int(index) >= len(value) {
						node = nil
					} else {
						node = value[int(index)]
					}
				default:
					node = nil
				}
			}
			if task, ok := node.(map[string]any); ok {
				selected = task
				document = flow
				domainContext["selected_task"] = task
				if pluginType, ok := task["type"].(string); ok {
					if plugin, e := s.wbMeta(r.Context(), "/api/v1/plugins/"+url.PathEscape(pluginType)); e == nil {
						domainContext["plugin_schema"] = plugin["schema"]
					}
				}
			}
		}
	}
	if in.ExecutionId != nil {
		execution, e := s.wbGet(r.Context(), "/api/v1/main/executions/"+url.PathEscape(*in.ExecutionId))
		if e != nil {
			return e
		}
		if execution["namespace"] != namespace(project) {
			return iam.Missing
		}
		domainContext["execution"] = map[string]any{"execution_id": execution["id"], "flow_id": execution["flowId"], "flow_revision": execution["flowRevision"], "state": execution["state"]}
		q := url.Values{"size": {"30"}, "filters[executionId][EQUALS]": {*in.ExecutionId}, "sort": {"timestamp:desc"}}
		if in.TaskRunId != nil {
			found := false
			for _, v := range wbArray(execution["taskRunList"]) {
				if wbMap(v)["id"] == *in.TaskRunId {
					found = true
					domainContext["task_run"] = v
				}
			}
			if !found {
				return iam.Missing
			}
			q.Set("filters[taskRunId][EQUALS]", *in.TaskRunId)
		}
		logs, e := s.wbGet(r.Context(), "/api/v1/main/logs/search?"+q.Encode())
		if e != nil {
			return e
		}
		domainContext["logs"] = logs["results"]
	}
	context, _ := json.Marshal(domainContext)
	actor := iam.Current(r)
	result, err := s.Gateway.GenerateStructured(r.Context(), aigateway.Request{TenantID: *actor.TenantID, ProjectID: project, ActorID: actor.UserID, OperationID: uuid.New(), Task: "flows.authoring", Prompt: "You are the Keel Flow Studio Copilot, not an execution Agent. Obey mode: ask explains only (yaml and script empty); edit modifies the selected task script using script output whenever possible; plan proposes engineering steps and a valid Flow candidate; fix explains the authorized failing task/logs and proposes a script or Flow correction. Use only supplied installed plugin schemas and Kestra 2.0.7 capabilities. Loop uses io.kestra.plugin.core.flow.Loop with item.value. Prior conversation proposals are not facts; current_yaml is the current editor state. Use script output only for the selected task; without a selected task return a full YAML candidate. Preserve all unknown fields and expressions; keep namespace/id unchanged for existing flows. Never retrieve secrets, execute tools, access devices/URLs, save, or launch. Return explanation, yaml and script strings; use an empty string for unused outputs. No invented successful validation. Respond in the language of the user request.", PromptVersion: "flows-authoring.v2", SkillVersion: "flows-authoring.v2", SchemaVersion: "flows-authoring-output.v1", Schema: schema, Context: context})
	if err != nil {
		message := fmt.Sprintf("Flows AI: %v", err)
		if errors.Is(err, aigateway.ErrDisabled) || errors.Is(err, aigateway.ErrUnavailable) {
			message = "Flows AI 暂不可用，请在 AI Provider 的模块接入中选择并启用 Flows 模型；流程编辑、保存和执行仍可继续。"
		}
		return &iam.Failure{Status: 503, Code: "FLOWS_AI_UNAVAILABLE", Message: message}
	}
	var candidate struct {
		Explanation string `json:"explanation"`
		YAML        string `json:"yaml"`
		Script      string `json:"script"`
	}
	if json.Unmarshal(result.JSON, &candidate) != nil {
		return iam.Unavailable
	}
	valid := false
	var validation any = map[string]any{}
	if mode == "ask" {
		candidate.YAML = ""
		candidate.Script = ""
	}
	validationSource := candidate.YAML
	if validationSource == "" && candidate.Script != "" && selected != nil {
		field := ""
		switch selected["type"] {
		case "io.kestra.plugin.scripts.shell.Commands":
			field = "commands"
		case "io.kestra.plugin.scripts.shell.Script", "io.kestra.plugin.scripts.python.Script":
			field = "script"
		}
		if field != "" {
			if field == "commands" {
				selected[field] = []string{candidate.Script}
			} else {
				selected[field] = candidate.Script
			}
			// 只校验副本；前端仍用原文 AST 局部应用，不用 Go 重排后的 YAML 覆盖草稿。
			encoded, e := yaml.Marshal(document)
			if e != nil {
				return e
			}
			validationSource = string(encoded)
		}
	}
	if validationSource != "" {
		if err = validateNativeSources([]byte(validationSource), namespace(project)); err != nil {
			validation = map[string]string{"constraints": "Draft YAML must be valid and belong to this project"}
		} else {
			data, _, e := s.Adapter.Do(r.Context(), "POST", "/api/v1/main/flows/validate", "application/x-yaml", []byte(validationSource))
			if e != nil {
				return dependency(e)
			}
			if json.Unmarshal(data, &validation) != nil {
				return iam.Unavailable
			}
			valid = validFlowValidation(validation)
		}
	}

	iam.JSON(w, 200, f.FlowAssistantResponse{Explanation: candidate.Explanation, Yaml: candidate.YAML, Valid: valid, Validation: validation, ProviderId: result.ProviderID, ModelId: result.ModelID, Mode: &mode, Script: &candidate.Script, TaskPath: in.TaskPath, SourceHash: ptrString(wbSourceHash(in.Source))})
	return nil
}
func validFlowValidation(v any) bool {
	switch x := v.(type) {
	case []any:
		for _, item := range x {
			if !validFlowValidation(item) {
				return false
			}
		}
		return true
	case map[string]any:
		for _, key := range []string{"constraints", "error", "errors"} {
			if v := x[key]; v != nil && v != "" {
				if a, ok := v.([]any); !ok || len(a) > 0 {
					return false
				}
			}
		}
		return true
	}
	return false
}

func ptrString(value string) *string { return &value }
