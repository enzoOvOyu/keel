package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLokiPlainBodyAndStructuredMetadata(t *testing.T) {
	loki := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/loki/api/v1/query_range" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"result":[{"stream":{"service_name":"keel-api","severity_text":"INFO"},"values":[["1700000000123000000","http_request",{"request_id":"request-one","trace_id":"trace-one"}],["1700000000100000000","{\"msg\":\"server_started\",\"severity_text\":\"INFO\"}"]] }]}}`))
	}))
	defer loki.Close()
	a := &Admin{LokiURL: loki.URL}
	w := httptest.NewRecorder()
	err := a.logs(w, httptest.NewRequest("GET", "http://keel.test/api/v1/admin/platform-logs", nil))
	if err != nil {
		t.Fatal(err)
	}
	var page struct {
		Items []struct {
			Message, Severity string
			RequestID         string `json:"request_id"`
		}
		HasMore bool `json:"has_more"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 || page.Items[0].Message != "http_request" || page.Items[0].RequestID != "request-one" || page.Items[0].Severity != "INFO" || page.Items[1].Message != "server_started" || page.HasMore {
		t.Fatalf("incorrect Loki projection: %s", w.Body.String())
	}
}
