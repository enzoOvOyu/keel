package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/egress"
)

func TestUnsavedProviderConnection(t *testing.T) {
	for _, status := range []int{200, 401, 404} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer synthetic-key" {
				t.Error("bad probe")
			}
			w.WriteHeader(status)
			if status == 200 {
				w.Write([]byte(`{"data":[]}`))
			} else {
				w.Write([]byte(`{"error":{"message":"Rejected synthetic-key by upstream"}}`))
			}
		}))
		a := Admin{Policy: egress.Policy{TrustedHosts: map[string]bool{"127.0.0.1": true}}}
		for _, protocol := range []string{"openai_chat_completions", "openai_responses"} {
			body, _ := json.Marshal(map[string]string{"base_url": server.URL + "/v1/chat/completions", "api_key": "synthetic-key", "protocol": protocol})
			w := httptest.NewRecorder()
			err := a.testProviderConnection(w, httptest.NewRequest("POST", "/", strings.NewReader(string(body))))
			if status != 200 && err != nil {
				failure, ok := err.(*iam.Failure)
				if !ok || !strings.Contains(failure.Message, "HTTP") || !strings.Contains(failure.Message, "Rejected") || strings.Contains(failure.Message, "synthetic-key") {
					t.Fatalf("missing or unsafe error detail: %v", err)
				}
			}
			if (err == nil) != (status == 200) {
				t.Fatalf("status %d: %v", status, err)
			}
		}
		server.Close()
	}
}
