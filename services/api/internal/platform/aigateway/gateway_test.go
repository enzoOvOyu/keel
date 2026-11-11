package aigateway

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestChatProtocol(t *testing.T) {
	for _, tc := range []struct {
		name, finish, content string
		tools                 bool
		wantErr               bool
	}{
		{"json", "stop", `{"ok":true}`, false, false}, {"broken", "stop", "{broken", false, true}, {"truncated", "length", `{"ok":true}`, false, true}, {"tool_call", "tool_calls", `{"ok":true}`, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer synthetic-test-key" {
					t.Error("bad request")
				}
				var in map[string]any
				json.NewDecoder(r.Body).Decode(&in)
				if in["tools"] != nil || in["stream"] != false || in["model"] != "fixture-model" || in["max_completion_tokens"] != float64(64) {
					t.Error(in)
				}
				message := map[string]any{"content": tc.content}
				if tc.tools {
					message["tool_calls"] = []any{map[string]any{"name": "exec"}}
				}
				json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": tc.finish, "message": message}}, "usage": map[string]int{"total_tokens": 42}})
			}))
			defer srv.Close()
			out, e := call(context.Background(), srv.Client(), route{URL: srv.URL + "/v1/chat/completions", Model: "fixture-model", Tokens: 64}, Request{Prompt: "JSON only", Schema: json.RawMessage(`{"type":"object"}`), Context: json.RawMessage(`{"synthetic":true}`)}, []byte("synthetic-test-key"), true)
			if (e != nil) != tc.wantErr {
				t.Fatal(e)
			}
			if !tc.wantErr && out.Tokens != 42 {
				t.Fatal(out)
			}
		})
	}
}
func TestDisabledAndRedirect(t *testing.T) {
	_, e := (&Service{}).GenerateStructured(context.Background(), Request{})
	if !errors.Is(e, ErrDisabled) {
		t.Fatal(e)
	}
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("redirect leaked credentials") }))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, 307) }))
	defer redirect.Close()
	_, e = call(context.Background(), redirect.Client(), route{URL: redirect.URL, Model: "fixture", Tokens: 64}, Request{}, []byte("secret"), false)
	if e == nil || strings.Contains(e.Error(), "secret") {
		t.Fatal(e)
	}
}
func TestTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(100 * time.Millisecond):
		}
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, e := call(ctx, srv.Client(), route{URL: srv.URL}, Request{}, nil, true)
	if e == nil {
		t.Fatal("timeout ignored")
	}
}
