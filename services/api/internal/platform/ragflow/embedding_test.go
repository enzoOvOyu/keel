package ragflow

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestConfigureEmbeddingOnlySetsDefaultAfterVector(t *testing.T) {
	for _, tc := range []struct {
		name, vector string
	}{
		{"verified", `{"code":0,"data":[{"embedding":[0.25,0.75]}]}`},
		{"invalid vector", `{"code":0,"data":[]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var selected atomic.Bool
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
				case "GET " + instances + "/keel-test/models":
					reply = `{"code":0,"data":[{"id":"native-model-id","name":"text/model"}]}`
				case "POST /api/v1/embeddings":
					var body struct {
						ID    string   `json:"model_id"`
						Texts []string `json:"texts"`
					}
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ID != "native-model-id" || len(body.Texts) != 1 {
						t.Error("embedding probe did not select the native model")
					}
					reply = tc.vector
				case "PATCH /api/v1/models/default":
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
			got, err := client.ConfigureEmbedding(t.Context(), "keel-test", "https://provider.example/v1", "text/model", []byte("provider-key"), 1024)
			if tc.name == "verified" {
				if err != nil || got != 2 || !selected.Load() {
					t.Fatalf("expected verified default: got dimensions %d, error %v", got, err)
				}
			} else if !errors.Is(err, ErrEmbedding) || selected.Load() {
				t.Fatalf("invalid vector changed the default: %v", err)
			}
		})
	}
}
