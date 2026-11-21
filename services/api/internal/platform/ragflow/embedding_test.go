package ragflow

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestConfigureEmbeddingOnlySetsDefaultAfterNativeVerification(t *testing.T) {
	for _, tc := range []struct {
		name, verification string
	}{
		{"verified", `{"code":0,"message":"success"}`},
		{"model not allowed", `{"code":500,"message":"403 Forbidden, body: {\"error\":{\"code\":\"model_not_allowed\"}}"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var created, selected atomic.Bool
			const instances = "/api/v1/providers/OpenAI-API-Compatible/instances"
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer service-key" {
					t.Error("service authentication was missing")
				}
				reply := `{"code":0,"message":"success"}`
				switch r.Method + " " + r.URL.Path {
				case "PUT /api/v1/providers":
				case "GET " + instances:
					reply = `{"code":0,"data":[]}`
					if created.Load() {
						reply = `{"code":0,"data":[{"id":"native-instance-id","instance_name":"keel-test"}]}`
					}
				case "POST " + instances:
					var body struct {
						BaseURL string `json:"base_url"`
						Key     string `json:"api_key"`
						Models  []struct {
							Name string   `json:"model_name"`
							Type []string `json:"model_type"`
						} `json:"model_info"`
					}
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.BaseURL != "https://provider.example/v1" ||
						body.Key != "provider-key" || len(body.Models) != 1 || body.Models[0].Name != "text/model" ||
						len(body.Models[0].Type) != 1 || body.Models[0].Type[0] != "embedding" {
						t.Error("incorrect native provider configuration")
					}
					created.Store(true)
				case "GET " + instances + "/native-instance-id/models":
					reply = `{"code":0,"data":[{"id":"native-model-id","name":"text/model"}]}`
				case "POST " + verifyEmbeddingPath:
					var body struct {
						ID    string `json:"instance_id"`
						Saved bool   `json:"use_saved_credentials"`
						Info  []struct {
							Name string   `json:"model_name"`
							Type []string `json:"model_type"`
						} `json:"model_info"`
					}
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ID != "native-instance-id" ||
						!body.Saved || len(body.Info) != 1 || body.Info[0].Name != "text/model" ||
						len(body.Info[0].Type) != 1 || body.Info[0].Type[0] != "embedding" {
						t.Error("embedding probe did not use the saved provider and exact native model")
					}
					reply = tc.verification
				case "PATCH /api/v1/models/default":
					var body map[string]string
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["model_id"] != "native-model-id" || body["model_type"] != "embedding" {
						t.Error("native default did not use the verified model")
					}
					selected.Store(true)
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				_, _ = w.Write([]byte(reply))
			}))
			defer server.Close()
			client, err := NewManagement(server.URL, "service-key")
			if err != nil {
				t.Fatal(err)
			}
			err = client.ConfigureEmbedding(t.Context(), "keel-test", "https://provider.example/v1", "text/model", []byte("provider-key"), 1024)
			if tc.name == "verified" {
				if err != nil || !selected.Load() {
					t.Fatalf("expected verified default: %v", err)
				}
			} else if !errors.Is(err, ErrEmbeddingModelDenied) || selected.Load() {
				t.Fatalf("expected provider denial and unchanged default: %v", err)
			}
		})
	}
}
