package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/aigateway"
	api "keel/services/api/internal/platform/httpapi"
)

// Connection probing uses unsaved credentials and sends no project evidence.
func (a *Admin) testProviderConnection(w http.ResponseWriter, r *http.Request) error {
	var in api.ProviderConnectionTest
	if iam.Decode(r, &in) != nil || (in.ApiKey == nil || strings.TrimSpace(*in.ApiKey) == "") || (in.Protocol != "openai_chat_completions" && in.Protocol != "openai_responses") {
		return iam.Invalid
	}
	if err := a.Policy.Validate(in.BaseUrl); err != nil {
		return &iam.Failure{Status: 400, Code: "AI_ENDPOINT_INVALID", Message: "API 地址无效：请填写不含查询参数或凭据的 HTTPS 基础地址"}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	client := *a.Policy.Client(10 * time.Second)
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, aigateway.BaseURL(in.BaseUrl)+"/models", nil)
	if err != nil {
		return iam.Invalid
	}
	req.Header.Set("Authorization", "Bearer "+*in.ApiKey)
	response, err := client.Do(req)
	if err != nil {
		return &iam.Failure{Status: 503, Code: "AI_CONNECTION_FAILED", Message: "连接失败：" + safeProviderError(err.Error(), *in.ApiKey)}
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		raw, _ := io.ReadAll(io.LimitReader(response.Body, 16<<10))
		var upstream struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(raw, &upstream)
		reason := upstream.Error.Message
		if reason == "" {
			reason = upstream.Message
		}
		if reason == "" {
			reason = http.StatusText(response.StatusCode)
		}
		code := "AI_CONNECTION_FAILED"
		if response.StatusCode == 401 || response.StatusCode == 403 {
			code = "AI_AUTHENTICATION_FAILED"
		}
		return &iam.Failure{Status: 503, Code: code, Message: fmt.Sprintf("连接测试失败（HTTP %d）：%s", response.StatusCode, safeProviderError(reason, *in.ApiKey))}
	}
	var body struct {
		Data *[]json.RawMessage `json:"data"`
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil || json.Unmarshal(raw, &body) != nil || body.Data == nil {
		return &iam.Failure{Status: 503, Code: "AI_RESPONSE_INVALID", Message: "API returned an unexpected models response"}
	}
	iam.JSON(w, 200, map[string]string{"status": "ok"})
	return nil
}

func safeProviderError(message, key string) string {
	if key != "" {
		message = strings.ReplaceAll(message, key, "[REDACTED]")
	}
	message = strings.Join(strings.Fields(message), " ")
	runes := []rune(message)
	if len(runes) > 512 {
		message = string(runes[:512]) + "…"
	}
	return message
}
