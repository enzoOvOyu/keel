// Package aigateway owns bounded OpenAI-compatible text calls. External calls are opt-in.
package aigateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"io"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/egress"
	"keel/services/api/internal/platform/secretstore"
	"net/http"
	"strings"
	"time"
)

var ErrDisabled = errors.New("AI_DISABLED")
var ErrUnavailable = errors.New("AI_UNAVAILABLE")
var ErrInvalidOutput = errors.New("AI_OUTPUT_INVALID")
var ErrBudget = errors.New("AI_BUDGET_EXCEEDED")
var ErrContext = errors.New("AI_CONTEXT_LIMIT")

// ContextLimitError reports the estimated input and the selected route's available input.
type ContextLimitError struct{ Estimated, Available int }

func (e *ContextLimitError) Error() string { return ErrContext.Error() }
func (e *ContextLimitError) Unwrap() error { return ErrContext }

var ErrBusy = errors.New("AI_PROVIDER_BUSY")

type Request struct {
	TenantID, ProjectID, ImportID, ActorID                   uuid.UUID
	OperationID                                              uuid.UUID
	Task, Prompt, PromptVersion, SkillVersion, SchemaVersion string
	PackRevision                                             *uuid.UUID
	Schema, Context                                          json.RawMessage
	Repair                                                   bool
	MaxOutputTokens                                          int
}
type Response struct {
	JSON                json.RawMessage
	ProviderID, ModelID uuid.UUID
	Tokens              int
}
type Gateway interface {
	GenerateStructured(context.Context, Request) (Response, error)
}
type DisabledGateway struct{}

func (DisabledGateway) GenerateStructured(context.Context, Request) (Response, error) {
	return Response{}, ErrDisabled
}

type Service struct {
	IAM     *iam.Service
	Secrets secretstore.SecretStore
	Policy  egress.Policy
	Enabled bool
}
type route struct {
	ProviderID, ModelID, SecretID                      uuid.UUID
	Owner, URL, Model, Mode, Protocol                  string
	Tokens, Timeout, Concurrency, ContextLimit, Budget int
	ProviderRevision, ModelRevision, ProfileRevision   int64
}

func payload(r Request, m route, jsonMode bool) []byte {
	prompt := r.Prompt + "\nReturn JSON matching this schema: " + string(r.Schema)
	if r.Repair {
		prompt += "\nThe prior response was invalid. Produce a corrected JSON object using only the original evidence."
	}
	body := map[string]any{"model": m.Model, "messages": []map[string]string{{"role": "system", "content": prompt}, {"role": "user", "content": string(r.Context)}}, "max_completion_tokens": m.Tokens, "stream": false}
	if jsonMode {
		body["response_format"] = map[string]string{"type": "json_object"}
	}
	if m.Protocol == "openai_responses" {
		body = map[string]any{"model": m.Model, "instructions": prompt, "input": string(r.Context), "max_output_tokens": m.Tokens, "stream": false, "store": false}
		if jsonMode {
			body["text"] = map[string]any{"format": map[string]string{"type": "json_object"}}
		}
	}
	b, _ := json.Marshal(body)
	return b
}

// Byte length is not token count: it rejected valid Chinese engineering context
// before making any request. Keep a conservative estimate for admission; the
// configured model and provider enforce their actual context window.
func estimateTokens(text string) int {
	ascii, other := 0, 0
	for _, r := range text {
		if r < 128 {
			ascii++
		} else {
			other++
		}
	}
	return (ascii+2)/3 + other*2
}
func (s *Service) reserve(ctx context.Context, r Request, fallback bool) (route, uuid.UUID, int, error) {
	var m route
	tx, e := s.IAM.Pool.Begin(ctx)
	if e != nil {
		return m, uuid.Nil, 0, e
	}
	defer tx.Rollback(ctx)
	permission := "kickoff.import.create"
	if r.Task == "provision.command_assistance" {
		permission = "provision.execute"
	}
	if r.Task == "flows.authoring" {
		permission = "flows.manage"
	}
	if r.Task == "fabric.planning" {
		permission = "fabric.blueprint.write"
	}
	if r.Task == "fabric.diagnostics" {
		permission = "fabric.read"
	}
	if !s.IAM.AllowedWithDB(ctx, tx, r.ActorID, permission, &r.TenantID, &r.ProjectID, nil) {
		return m, uuid.Nil, 0, ErrUnavailable
	}
	// Resolve every attempt afresh, including the fallback. Import scope and policy
	// are server-owned; provider/model test results must match the current revision.

	profile := r.Task
	if r.Task == "provision.command_assistance" {
		profile = "flows.authoring"
	}
	if r.Task == "kickoff.device_demand_check" || r.Task == "kickoff.room_drawing" || r.Task == "kickoff.customer_bom" || r.Task == "kickoff.network_architecture" || r.Task == "kickoff.architecture_document" {
		profile = "kickoff.interactive_engineering_plan"
	}

	if operationTask(r.Task) {
		e = tx.QueryRow(ctx, `SELECT p.provider_id,m.model_id,p.secret_ref,p.secret_owner,p.base_url,p.protocol,m.provider_model_name,m.structured_output_mode,LEAST(t.max_tokens,m.output_limit),CASE WHEN t.task_profile='fabric.planning' OR $6::text='kickoff.architecture_document' THEN t.timeout_seconds ELSE LEAST(t.timeout_seconds,p.timeout_seconds) END,p.concurrency_limit,m.context_limit,t.per_import_budget,p.revision,m.revision,t.revision
 FROM platform.ai_task_profile t JOIN platform.ai_model m ON m.model_id=CASE WHEN $2 THEN t.fallback_model_id ELSE t.primary_model_id END JOIN platform.ai_provider p USING(provider_id)
 WHERE t.task_profile=$4 AND p.enabled AND m.enabled AND p.test_status='passed' AND m.test_status='passed' AND m.tested_provider_revision=p.revision
 AND ARRAY['project_evidence','canonical_rules']::text[] <@ t.allowed_data_classes
 AND ($5::uuid IS NULL OR 'approved_knowledge'=ANY(t.allowed_data_classes)) AND EXISTS(SELECT 1 FROM project.project WHERE project_id=$1 AND tenant_id=$3 AND status<>'archived')`, r.ProjectID, fallback, r.TenantID, profile, r.PackRevision, r.Task).Scan(&m.ProviderID, &m.ModelID, &m.SecretID, &m.Owner, &m.URL, &m.Protocol, &m.Model, &m.Mode, &m.Tokens, &m.Timeout, &m.Concurrency, &m.ContextLimit, &m.Budget, &m.ProviderRevision, &m.ModelRevision, &m.ProfileRevision)
	} else {
		e = tx.QueryRow(ctx, `SELECT p.provider_id,m.model_id,p.secret_ref,p.secret_owner,p.base_url,p.protocol,m.provider_model_name,m.structured_output_mode,LEAST(t.max_tokens,m.output_limit),CASE WHEN t.task_profile='kickoff.interactive_engineering_plan' THEN t.timeout_seconds ELSE LEAST(t.timeout_seconds,p.timeout_seconds) END,p.concurrency_limit,m.context_limit,t.per_import_budget,p.revision,m.revision,t.revision
 FROM platform.ai_task_profile t JOIN platform.ai_model m ON m.model_id=CASE WHEN $5 THEN t.fallback_model_id ELSE t.primary_model_id END
 JOIN platform.ai_provider p USING(provider_id)
 JOIN kickoff.import_job i ON i.import_id=$2 AND i.tenant_id=$1 AND i.project_id=$3
 WHERE t.task_profile=$4 AND ($4<>'kickoff.interactive_engineering_plan' OR (i.origin_mode='interactive_engineering' AND EXISTS(SELECT 1 FROM kickoff.project_mode pm WHERE pm.project_id=i.project_id AND pm.mode='interactive_engineering'))) AND p.enabled AND m.enabled AND p.protocol IN ('openai_chat_completions','openai_responses')
 AND p.test_status='passed' AND m.test_status='passed' AND m.tested_provider_revision=p.revision
 AND ARRAY['project_evidence','canonical_rules']::text[] <@ t.allowed_data_classes
 AND (t.task_profile='kickoff.document_semantics' OR NOT t.requires_knowledge_pack OR (i.versions->>'knowledge_pack_revision')::uuid=$6)
 AND (i.versions->>'knowledge_pack_revision')::uuid IS NOT DISTINCT FROM $6::uuid`, r.TenantID, r.ImportID, r.ProjectID, "kickoff."+r.Task, fallback, r.PackRevision).Scan(&m.ProviderID, &m.ModelID, &m.SecretID, &m.Owner, &m.URL, &m.Protocol, &m.Model, &m.Mode, &m.Tokens, &m.Timeout, &m.Concurrency, &m.ContextLimit, &m.Budget, &m.ProviderRevision, &m.ModelRevision, &m.ProfileRevision)
	}
	if e == pgx.ErrNoRows {
		return m, uuid.Nil, 0, ErrUnavailable
	}
	if e != nil {
		return m, uuid.Nil, 0, e
	}
	if r.PackRevision != nil {
		var valid bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM platform.knowledge_pack p WHERE revision_id=$1 AND state='passed' AND NOT EXISTS(SELECT 1 FROM platform.knowledge_source s WHERE s.source_revision_id=ANY(p.source_revision_ids) AND s.state NOT IN ('approved','superseded')))`, r.PackRevision).Scan(&valid); e != nil {
			return m, uuid.Nil, 0, e
		}
		if !valid {
			return m, uuid.Nil, 0, ErrUnavailable
		}
	}
	if s.Policy.Validate(m.URL) != nil {
		return m, uuid.Nil, 0, ErrUnavailable
	}
	if r.MaxOutputTokens > 0 {
		m.Tokens = min(m.Tokens, r.MaxOutputTokens)
	}
	reserve, e := requestReservation(m, r)
	if e != nil {
		return m, uuid.Nil, 0, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "ai-tenant:"+r.TenantID.String()); e != nil {
		return m, uuid.Nil, 0, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "ai-provider:"+m.ProviderID.String()); e != nil {
		return m, uuid.Nil, 0, e
	}
	var spent, providerActive int
	var usageImport any = r.ImportID
	var usageOperation any
	usageProfile := "kickoff." + r.Task
	if operationTask(r.Task) {
		usageImport = nil
		usageOperation = r.OperationID
		usageProfile = profile
	}
	if e = tx.QueryRow(ctx, `SELECT COALESCE(sum(tokens+reserved_tokens),0) FROM platform.ai_usage WHERE tenant_id=$1 AND (($2::uuid IS NOT NULL AND import_id=$2) OR ($3::uuid IS NOT NULL AND operation_id=$3 AND project_id=$4))`, r.TenantID, usageImport, usageOperation, r.ProjectID).Scan(&spent); e != nil {
		return m, uuid.Nil, 0, e
	}
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM platform.ai_usage WHERE provider_id=$1 AND status='reserved' AND lease_until>now()`, m.ProviderID).Scan(&providerActive); e != nil {
		return m, uuid.Nil, 0, e
	}
	if providerActive >= m.Concurrency {
		return m, uuid.Nil, 0, ErrBusy
	}
	if spent+reserve > m.Budget {
		return m, uuid.Nil, 0, ErrBudget
	}
	id := uuid.New()
	var knowledge any
	if r.PackRevision != nil {
		knowledge = r.PackRevision.String()
	}
	_, e = tx.Exec(ctx, `INSERT INTO platform.ai_usage(usage_id,tenant_id,import_id,provider_id,model_id,task_profile,status,tokens,reserved_tokens,request_id,lease_until,profile_revision,model_revision,provider_revision,schema_version,prompt_version,skill_version,knowledge_revision,project_id,operation_id) VALUES($1,$2,$3,$4,$5,$6,'reserved',0,$7,$8,now()+$9*interval '1 second',$10,$11,$12,$13,$14,$15,$16,$17,$18)`, id, r.TenantID, usageImport, m.ProviderID, m.ModelID, usageProfile, reserve, id.String(), m.Timeout+10, m.ProfileRevision, m.ModelRevision, m.ProviderRevision, r.SchemaVersion, r.PromptVersion, r.SkillVersion, knowledge, r.ProjectID, usageOperation)
	if e != nil {
		return m, id, 0, e
	}
	return m, id, reserve, tx.Commit(ctx)
}
func (s *Service) GenerateStructured(ctx context.Context, r Request) (Response, error) {
	if !s.Enabled {
		return Response{}, ErrDisabled
	}
	if len(r.Schema) > 64<<10 || !json.Valid(r.Context) || !json.Valid(r.Schema) {
		return Response{}, ErrUnavailable
	}
	var schemaValue any
	json.Unmarshal(r.Schema, &schemaValue)
	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	if e := compiler.AddResource("https://keel.invalid/ai-output", schemaValue); e != nil {
		return Response{}, e
	}
	schema, e := compiler.Compile("https://keel.invalid/ai-output")
	if e != nil {
		return Response{}, e
	}
	var last error = ErrUnavailable
	// At most primary + configured fallback. Runner owns the single schema-repair retry.
	for _, fallback := range []bool{false, true} {
		m, id, reserved, e := s.reserve(ctx, r, fallback)
		if e != nil {
			last = e
			if errors.Is(e, ErrUnavailable) {
				continue
			}
			return Response{}, e
		}
		started := time.Now()
		key, e := s.Secrets.Get(ctx, m.SecretID, secretstore.Identity{Purpose: "ai_api_key", Scope: "platform", Owner: m.Owner})
		result := Response{ProviderID: m.ProviderID, ModelID: m.ModelID}
		if e == nil {
			callCtx, cancel := context.WithTimeout(ctx, time.Duration(m.Timeout)*time.Second)
			result, e = call(callCtx, s.Policy.Client(time.Duration(m.Timeout)*time.Second), m, r, key, m.Mode == "json_object")
			cancel()
		}
		for i := range key {
			key[i] = 0
		}
		if e == nil {
			var value any
			value, e = jsonschema.UnmarshalJSON(bytes.NewReader(result.JSON))
			if e != nil || schema.Validate(value) != nil {
				e = ErrInvalidOutput
			}
		}
		status := "succeeded"
		if e != nil {
			status = "failed"
		}
		remaining := reserved
		if result.Tokens > 0 {
			remaining = 0
		}
		// Record only bounded usage/version metadata, never prompts, responses or keys.
		auditCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		_, auditErr := s.IAM.Pool.Exec(auditCtx, `UPDATE platform.ai_usage SET status=$2,tokens=$3,reserved_tokens=$4,duration_ms=$5,lease_until=now() WHERE usage_id=$1`, id, status, result.Tokens, remaining, time.Since(started).Milliseconds())
		cancel()
		if auditErr != nil {
			return Response{}, auditErr
		}
		if e == nil {
			return result, nil
		}
		if errors.Is(e, ErrInvalidOutput) {
			return result, e
		}
		last = e
		if ctx.Err() != nil {
			return Response{}, ctx.Err()
		}
	}
	return Response{}, last
}
func call(ctx context.Context, client *http.Client, m route, r Request, key []byte, jsonMode bool) (Response, error) {
	out := Response{ProviderID: m.ProviderID, ModelID: m.ModelID}
	path := "/chat/completions"
	if m.Protocol == "openai_responses" {
		path = "/responses"
	}
	req, e := http.NewRequestWithContext(ctx, "POST", BaseURL(m.URL)+path, bytes.NewReader(payload(r, m, jsonMode)))
	if e != nil {
		return out, ErrUnavailable
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+string(key))
	// Provider redirects must never receive credentials or project evidence.
	copyClient := *client
	copyClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, e := copyClient.Do(req)
	if e != nil {
		return out, ErrUnavailable
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(response.Body, 16<<10))
		var detail struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &detail)
		message := detail.Error.Message
		if message == "" {
			message = http.StatusText(response.StatusCode)
		}
		if len(key) > 0 {
			message = strings.ReplaceAll(message, string(key), "[REDACTED]")
		}
		chars := []rune(message)
		if len(chars) > 512 {
			message = string(chars[:512])
		}
		return out, &iam.Failure{Status: 503, Code: "AI_MODEL_REQUEST_FAILED", Message: fmt.Sprintf("模型测试/调用失败（HTTP %d）：%s", response.StatusCode, message)}
	}
	raw, e := io.ReadAll(io.LimitReader(response.Body, (256<<10)+1))
	if e != nil || len(raw) > 256<<10 {
		return out, ErrInvalidOutput
	}
	if m.Protocol == "openai_responses" {
		return decodeResponses(raw, out)
	}
	var body struct {
		Choices []struct {
			Finish  string `json:"finish_reason"`
			Message struct {
				Content      *string           `json:"content"`
				Refusal      *string           `json:"refusal"`
				ToolCalls    []json.RawMessage `json:"tool_calls"`
				FunctionCall json.RawMessage   `json:"function_call"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			Total int `json:"total_tokens"`
		} `json:"usage"`
	}
	if json.Unmarshal(raw, &body) != nil {
		return out, ErrInvalidOutput
	}
	out.Tokens = body.Usage.Total
	if out.Tokens < 0 {
		out.Tokens = 0
		return out, ErrInvalidOutput
	}
	if len(body.Choices) != 1 {
		return out, ErrInvalidOutput
	}
	choice := body.Choices[0]
	if choice.Finish != "stop" || choice.Message.Content == nil || choice.Message.Refusal != nil || len(choice.Message.ToolCalls) > 0 || (len(choice.Message.FunctionCall) > 0 && string(choice.Message.FunctionCall) != "null") {
		return out, ErrInvalidOutput
	}
	out.JSON = json.RawMessage(*choice.Message.Content)
	if !json.Valid(out.JSON) {
		return out, ErrInvalidOutput
	}
	return out, nil
}

// One configured token window governs source evidence, schema and output together.
func requestReservation(m route, r Request) (int, error) {
	input := estimateTokens(r.Prompt + string(r.Schema) + string(r.Context))
	reserve := input + m.Tokens + 256 // Provider usage reconciles the estimate.
	if m.Tokens < 1 || m.Timeout < 1 {
		return 0, ErrUnavailable
	}
	if reserve > m.ContextLimit {
		return 0, &ContextLimitError{Estimated: input, Available: max(0, m.ContextLimit-m.Tokens-256)}
	}
	if reserve > m.Budget {
		return 0, ErrBudget
	}

	return reserve, nil
}

func operationTask(task string) bool {
	switch task {
	case "provision.command_assistance", "flows.authoring", "fabric.planning", "fabric.diagnostics", "kickoff.device_demand_check", "kickoff.room_drawing", "kickoff.customer_bom", "kickoff.network_architecture", "kickoff.architecture_document":
		return true
	default:
		return false
	}
}
