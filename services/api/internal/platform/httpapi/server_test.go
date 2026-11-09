package httpapi

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealthReadinessAndSafeLogs(t *testing.T) {
	var logs bytes.Buffer
	s := &Server{Logger: slog.New(slog.NewJSONHandler(&logs, nil)), Database: func(context.Context) error { return nil }}
	req := httptest.NewRequest("GET", "/api/v1/readiness?password=never-log", nil)
	req.Header.Set("Authorization", "Bearer never-log")
	req.Header.Set("X-Tenant-ID", "untrusted")
	req.Header.Set("X-Request-ID", "acceptance-request")
	req.Header.Set("traceparent", "00-12345678901234567890123456789012-1234567890123456-01")
	out := httptest.NewRecorder()
	s.Handler().ServeHTTP(out, req)
	if out.Code != 200 || !strings.Contains(out.Body.String(), `"storage":"unavailable"`) || out.Header().Get("X-Request-ID") != "acceptance-request" {
		t.Fatal(out.Body.String())
	}
	if strings.Contains(logs.String(), "never-log") || strings.Contains(logs.String(), "untrusted") || !strings.Contains(logs.String(), "12345678901234567890123456789012") {
		t.Fatal("unsafe or missing logs")
	}
	out = httptest.NewRecorder()
	s.Handler().ServeHTTP(out, httptest.NewRequest("POST", "/api/v1/health", nil))
	if out.Code != 405 || !strings.Contains(out.Body.String(), "METHOD_NOT_ALLOWED") {
		t.Fatal("invalid method response")
	}
	s.Database = func(context.Context) error { return errors.New("private database error") }
	out = httptest.NewRecorder()
	s.Handler().ServeHTTP(out, req)
	if out.Code != 503 || strings.Contains(out.Body.String(), "private") {
		t.Fatal("unsafe readiness failure")
	}
	out = httptest.NewRecorder()
	s.Handler().ServeHTTP(out, httptest.NewRequest("GET", "/api/v1/health", nil))
	if out.Code != 200 {
		t.Fatal("liveness depends on database")
	}
}
