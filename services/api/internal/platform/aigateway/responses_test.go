package aigateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestResponsesProtocol(t *testing.T) {
	for _, status := range []string{"completed", "incomplete"} {
		t.Run(status, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
				json.NewDecoder(r.Body).Decode(&body)
				if r.URL.Path != "/v1/responses" || r.Header.Get("Authorization") != "Bearer fixture" || body["store"] != false || body["max_output_tokens"] != float64(128) || body["messages"] != nil || body["text"] == nil {
					t.Errorf("incorrect Responses request: %v", body)
				}
				json.NewEncoder(w).Encode(map[string]any{"status": status, "output": []any{map[string]any{"type": "reasoning"}, map[string]any{"type": "message", "role": "assistant", "content": []any{map[string]any{"type": "output_text", "text": `{"ok":true}`}}}}, "usage": map[string]int{"total_tokens": 50}})
			}))
			defer server.Close()
			result, err := call(context.Background(), server.Client(), route{Protocol: "openai_responses", URL: server.URL + "/v1/responses", Tokens: 128}, Request{Prompt: "Return JSON", Context: json.RawMessage(`{}`)}, []byte("fixture"), true)
			if (err == nil) != (status == "completed") {
				t.Fatal(err)
			}
			if err == nil && result.Tokens != 50 {
				t.Fatal(result)
			}
		})
	}
	for _, kind := range []string{"function_call", "refusal"} {
		if _, err := decodeResponses([]byte(`{"status":"completed","output":[{"type":"`+kind+`"}]}`), Response{}); err == nil {
			t.Fatal("accepted " + kind)
		}
	}
}
