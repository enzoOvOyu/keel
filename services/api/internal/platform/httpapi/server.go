// Package httpapi 暴露 Phase 0 公共探针；不接受客户端 tenant header 作为授权上下文。
package httpapi

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"log/slog"
	"net/http"
	"regexp"
	"time"
)

type Probe func(context.Context) error
type Server struct {
	Logger                  *slog.Logger
	Database, Storage, Logs Probe
	Secrets                 bool
	Register                func(*http.ServeMux)
}
type requestKey struct{}

var validID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
var traceParent = regexp.MustCompile(`^00-([0-9a-f]{32})-([0-9a-f]{16})-[0-9a-f]{2}$`)

func requestID(r *http.Request) string { v, _ := r.Context().Value(requestKey{}).(string); return v }
func write(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func errorResponse(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	write(w, status, Error{Code: code, Message: message, Details: map[string]interface{}{}, RequestId: requestID(r)})
}
func (s *Server) GetHealth(w http.ResponseWriter, r *http.Request) {
	write(w, 200, Health{Status: Ok, RequestId: requestID(r)})
}
func probe(ctx context.Context, p Probe) bool { return p != nil && p(ctx) == nil }
func (s *Server) GetReadiness(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if !probe(ctx, s.Database) {
		errorResponse(w, r, 503, "DEPENDENCY_UNAVAILABLE", "Service unavailable")
		return
	}
	caps := map[string]ReadinessCapabilities{"database": ReadinessCapabilities("available"), "storage": ReadinessCapabilities("unavailable"), "secrets": ReadinessCapabilities("unavailable"), "logs": ReadinessCapabilities("unavailable")}
	if probe(ctx, s.Storage) {
		caps["storage"] = ReadinessCapabilities("available")
	}
	if s.Secrets {
		caps["secrets"] = ReadinessCapabilities("available")
	}
	if probe(ctx, s.Logs) {
		caps["logs"] = ReadinessCapabilities("available")
	}
	write(w, 200, Readiness{Status: ReadinessStatusReady, RequestId: requestID(r), Capabilities: caps})
}

type responseWriter struct {
	http.ResponseWriter
	status int
}

func (w *responseWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *responseWriter) WriteHeader(code int)        { w.status = code; w.ResponseWriter.WriteHeader(code) }
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", s.GetHealth)
	mux.HandleFunc("GET /api/v1/readiness", s.GetReadiness)
	if s.Register != nil {
		s.Register(mux)
	}
	mux.HandleFunc("GET /healthz", s.GetHealth)
	mux.HandleFunc("GET /readyz", s.GetReadiness)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/health" || r.URL.Path == "/api/v1/readiness" || r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			w.Header().Set("Allow", "GET, HEAD")
			errorResponse(w, r, 405, "METHOD_NOT_ALLOWED", "Method not allowed")
			return
		}
		errorResponse(w, r, 404, "NOT_FOUND", "Not found")
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := r.Header.Get("X-Request-ID")
		if !validID.MatchString(id) {
			id = uuid.NewString()
		}
		traceID := ""
		if m := traceParent.FindStringSubmatch(r.Header.Get("traceparent")); m != nil && m[1] != "00000000000000000000000000000000" && m[2] != "0000000000000000" {
			traceID = m[1]
		}
		w.Header().Set("X-Request-ID", id)
		rw := &responseWriter{ResponseWriter: w, status: 200}
		r = r.WithContext(context.WithValue(r.Context(), requestKey{}, id))
		defer func() {
			if recover() != nil {
				errorResponse(rw, r, 500, "INTERNAL_ERROR", "Internal error")
			}
			result := "success"
			if rw.status >= 400 {
				result = "error"
			}
			s.Logger.InfoContext(r.Context(), "http_request", "module", "platform", "operation", r.Method, "request_id", id, "trace_id", traceID, "duration_ms", time.Since(start).Milliseconds(), "status", rw.status, "result", result)
		}()
		mux.ServeHTTP(rw, r)
	})
}
