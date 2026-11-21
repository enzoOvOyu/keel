package ragflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRAGFlowRetrievalContract(t *testing.T) {
	calls := map[string]int{}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Error("missing RAGFlow bearer")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/api/v1/datasets" {
			fmt.Fprint(w, `{"code":0,"data":[{"id":"kb1","chunk_count":12}]}`)
			return
		}
		if r.URL.Path == "/api/v1/datasets/kb1/documents" {
			if r.URL.Query().Get("ids") != "d1" {
				t.Error("source metadata must use the exact matched document IDs")
			}
			fmt.Fprint(w, `{"code":0,"data":{"docs":[{"id":"d1","meta_fields":{"title":"B300 approved manual","approval_status":"approved","effective_version":"2026-11","source_url":"https://example.com/manual"}}]}}`)
			return
		}
		var request struct {
			Question string          `json:"question"`
			Datasets []string        `json:"dataset_ids"`
			Metadata json.RawMessage `json:"metadata_condition"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || r.URL.Path != "/api/v1/retrieval" ||
			len(request.Datasets) != 1 || request.Datasets[0] != "kb1" ||
			!strings.Contains(string(request.Metadata), "approved") || !strings.Contains(string(request.Metadata), "2026-11") {
			t.Errorf("unexpected upstream request: %+v, %v", request, err)
		}
		calls[request.Question]++
		switch request.Question {
		case "retry":
			if calls["retry"] == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
		case "denied":
			fmt.Fprint(w, `{"code":109}`)
			return
		case "missing":
			fmt.Fprint(w, `{"code":0,"data":{"chunks":[]}}`)
			return
		case "stale":
			fmt.Fprint(w, `{"code":0,"data":{"chunks":[{"id":"c1","document_id":"d1","dataset_id":"kb1","document_keyword":"Manual","content":"old","document_metadata":{"effective_version":"2026-10"}}]}}`)
			return
		}
		fmt.Fprint(w, `{"code":0,"data":{"chunks":[{"id":"c1","document_id":"d1","dataset_id":"kb1","document_keyword":"Manual","content":"B300 port label","similarity":0.84}]}}`)
	}))
	defer upstream.Close()
	client, err := New(Config{URL: upstream.URL, Key: "test-key", KnowledgeVersion: "2026-11", Datasets: map[string]string{"gpu-platform": "kb1"}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	health, err := client.Check(ctx)
	if err != nil || health["gpu-platform"] != 12 {
		t.Fatalf("health %v %v", health, err)
	}
	query := func(question string) (Result, error) {
		return client.Retrieve(ctx, Query{Question: question, Domains: []string{"gpu-platform"}, Limit: 4})
	}
	for _, cases := range []struct {
		question       string
		err            error
		hits, attempts int
	}{
		{"retry", nil, 1, 2}, {"denied", ErrAuthentication, 0, 1}, {"missing", nil, 0, 1}, {"stale", ErrKnowledgeVersion, 0, 1},
	} {
		result, err := query(cases.question)
		if !errors.Is(err, cases.err) || len(result.Chunks) != cases.hits || result.Attempts != cases.attempts {
			t.Fatalf("%s: got %+v, %v", cases.question, result, err)
		}
	}
	cached, err := query("retry")
	if err != nil || !cached.Cached || cached.Chunks[0].RerankScore != nil || cached.Chunks[0].Similarity == nil ||
		cached.Chunks[0].Title != "B300 approved manual" || cached.Chunks[0].Metadata["source_url"] != "https://example.com/manual" {
		t.Fatalf("unexpected cached result %+v %v", cached, err)
	}
	for profile, want := range map[string]int{"h100": 0, "b300": 1} {
		got, err := client.Retrieve(ctx, Query{Question: "placement", Domains: []string{"gpu-platform"}, Profiles: []string{profile}, Limit: 4})
		if err != nil || len(got.Chunks) != want {
			t.Fatalf("%s: got %+v, %v", profile, got.Chunks, err)
		}
	}
}
