package flows

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	f "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/aigateway"
	"net/http"
	"strings"
	"unicode/utf8"
)

func (s *Service) assist(w http.ResponseWriter, r *http.Request) error {
	project, err := s.scope(r, "flows.manage", true)
	if err != nil {
		return err
	}
	var in f.FlowAssistantRequest
	if iam.Decode(r, &in) != nil || strings.TrimSpace(in.Prompt) == "" || utf8.RuneCountInString(in.Prompt) > 16000 || utf8.RuneCountInString(in.Source) > 131072 {
		return iam.Invalid
	}
	if s.Gateway == nil {
		return iam.Unavailable
	}
	// The assistant drafts only. Native validation and explicit human save/execute remain authoritative.
	schema := json.RawMessage(`{"type":"object","additionalProperties":false,"required":["explanation","yaml"],"properties":{"explanation":{"type":"string"},"yaml":{"type":"string"}}}`)
	context, _ := json.Marshal(map[string]any{"request": in.Prompt, "current_yaml": in.Source, "namespace": namespace(project), "kestra_version": "2.0.7"})
	actor := iam.Current(r)
	result, err := s.Gateway.GenerateStructured(r.Context(), aigateway.Request{TenantID: *actor.TenantID, ProjectID: project, ActorID: actor.UserID, OperationID: uuid.New(), Task: "flows.authoring", Prompt: "You assist Keel Flow authoring. Explain, draft or repair Kestra 2.0.7 YAML using the supplied namespace. Preserve existing semantics unless asked to change them. Never execute tools, save, launch or access external URLs. Never invent successful validation or installed plugins. For explanation-only requests yaml may be empty. Output an explanation and candidate yaml.", PromptVersion: "flows-authoring.v1", SkillVersion: "flows-authoring.v1", SchemaVersion: "flows-authoring-output.v1", Schema: schema, Context: context})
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
	}
	if json.Unmarshal(result.JSON, &candidate) != nil {
		return iam.Unavailable
	}
	valid := false
	var validation any = map[string]any{}
	if candidate.YAML != "" {
		if err = validateNativeSources([]byte(candidate.YAML), namespace(project)); err != nil {
			message := "Draft namespace must match this project"
			if errors.Is(err, iam.Invalid) {
				message = "Draft YAML is invalid; review and correct it in the editor"
			}
			validation = map[string]string{"constraints": message}
		} else {
			data, _, e := s.Adapter.Do(r.Context(), "POST", "/api/v1/main/flows/validate", "application/x-yaml", []byte(candidate.YAML))
			if e != nil {
				return dependency(e)
			}
			if json.Unmarshal(data, &validation) != nil {
				return iam.Unavailable
			}
			valid = validFlowValidation(validation)
		}
	}
	iam.JSON(w, 200, f.FlowAssistantResponse{Explanation: candidate.Explanation, Yaml: candidate.YAML, Valid: valid, Validation: validation, ProviderId: result.ProviderID, ModelId: result.ModelID})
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
