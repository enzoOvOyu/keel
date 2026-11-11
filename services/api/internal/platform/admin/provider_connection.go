package admin

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"keel/services/api/internal/iam"
	api "keel/services/api/internal/platform/httpapi"
)

// Connection probing uses unsaved credentials and sends no project evidence.
func (a *Admin) testProviderConnection(w http.ResponseWriter, r *http.Request) error {
	var in api.ProviderConnectionTest
	if iam.Decode(r, &in) != nil || (in.ApiKey == nil || strings.TrimSpace(*in.ApiKey) == "") || (in.Protocol != "openai_chat_completions" && in.Protocol != "openai_responses") || a.Policy.Validate(in.BaseUrl) != nil {
		return iam.Invalid
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	client := *a.Policy.Client(10 * time.Second)
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(in.BaseUrl, "/")+"/models", nil)
	if err != nil {
		return iam.Invalid
	}
	req.Header.Set("Authorization", "Bearer "+*in.ApiKey)
	response, err := client.Do(req)
	if err != nil {
		return &iam.Failure{Status: 503, Code: "AI_CONNECTION_FAILED", Message: "Unable to connect to the API address; check the address and network"}
	}
	defer response.Body.Close()
	if response.StatusCode == 401 || response.StatusCode == 403 {
		return &iam.Failure{Status: 503, Code: "AI_AUTHENTICATION_FAILED", Message: "API key was rejected or lacks access"}
	}
	if response.StatusCode != 200 {
		return &iam.Failure{Status: 503, Code: "AI_CONNECTION_FAILED", Message: "Models endpoint is unavailable; check the API base address"}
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
