package aigateway

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/secretstore"
	"time"
)

// TestModel uses synthetic text only and records capabilities against the exact
// provider/model revisions. It never enables a model, provider or tenant.
func (s *Service) TestModel(ctx context.Context, actor, model uuid.UUID) error {
	if !s.Enabled {
		return ErrDisabled
	}
	if !s.IAM.Allowed(ctx, actor, "platform.ai.providers.manage", nil, nil, nil) {
		return ErrUnavailable
	}
	var m route
	e := s.IAM.Pool.QueryRow(ctx, `SELECT p.provider_id,m.model_id,p.secret_ref,p.secret_owner,p.base_url,p.protocol,m.provider_model_name,p.revision,m.revision,LEAST(m.output_limit,2048),p.timeout_seconds FROM platform.ai_model m JOIN platform.ai_provider p USING(provider_id) WHERE model_id=$1 AND p.protocol IN ('openai_chat_completions','openai_responses')`, model).Scan(&m.ProviderID, &m.ModelID, &m.SecretID, &m.Owner, &m.URL, &m.Protocol, &m.Model, &m.ProviderRevision, &m.ModelRevision, &m.Tokens, &m.Timeout)
	if e != nil {
		return e
	}
	if s.Policy.Validate(m.URL) != nil {
		return ErrUnavailable
	}
	key, e := s.Secrets.Get(ctx, m.SecretID, secretstore.Identity{Purpose: "ai_api_key", Scope: "platform", Owner: m.Owner})
	if e != nil {
		return e
	}
	defer func() {
		for i := range key {
			key[i] = 0
		}
	}()
	m.Timeout = min(m.Timeout, 30)
	r := Request{Prompt: `Reply with JSON {"ok":true}.`, Context: json.RawMessage(`{"synthetic":true}`), Schema: json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{"ok":{"const":true}},"required":["ok"]}`)}
	passed := false
	var lastErr error
	mode := "json_object"
	for _, jsonMode := range []bool{true, false} {
		callCtx, cancel := context.WithTimeout(ctx, time.Duration(m.Timeout)*time.Second)
		response, err := call(callCtx, s.Policy.Client(time.Duration(m.Timeout)*time.Second), m, r, key, jsonMode)
		cancel()
		lastErr = err
		var result map[string]any
		if err == nil && json.Unmarshal(response.JSON, &result) == nil && len(result) == 1 && result["ok"] == true {
			passed = true
			if !jsonMode {
				mode = "text"
			}
			break
		}
	}
	state := "failed"
	if passed {
		state = "passed"
	}
	tx, e := s.IAM.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if !s.IAM.AllowedWithDB(ctx, tx, actor, "platform.ai.providers.manage", nil, nil, nil) {
		return ErrUnavailable
	}
	tag, e := tx.Exec(ctx, `UPDATE platform.ai_provider SET test_status=$2,last_test_at=now() WHERE provider_id=$1 AND revision=$3`, m.ProviderID, state, m.ProviderRevision)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != 1 {
		return ErrUnavailable
	}
	tag, e = tx.Exec(ctx, `UPDATE platform.ai_model SET test_status=$2,tested_provider_revision=$3,structured_output_mode=$4,revision=revision+1 WHERE model_id=$1 AND revision=$5`, m.ModelID, state, m.ProviderRevision, mode, m.ModelRevision)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != 1 {
		return ErrUnavailable
	}
	if _, e = tx.Exec(ctx, `INSERT INTO platform.audit_event(event_id,actor_user_id,action,target_type,target_id,scope,request_id,outcome,after_summary) VALUES($1,$2,'ai.model.capability_test','ai_model',$3,'platform',$4,$5,$6)`, uuid.New(), actor, model.String(), uuid.NewString(), state, json.RawMessage(`{"synthetic_only":true}`)); e != nil {
		return e
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	if !passed {
		if lastErr != nil {
			return lastErr
		}
		return &iam.Failure{Status: 503, Code: "AI_MODEL_OUTPUT_INVALID", Message: "模型未返回完整且符合要求的 JSON，请检查模型名称、输出上限或重试"}
	}
	return nil
}
