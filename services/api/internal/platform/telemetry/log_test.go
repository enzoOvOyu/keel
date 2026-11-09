package telemetry

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestRedaction(t *testing.T) {
	var b bytes.Buffer
	l := slog.New(handler{handlers: []slog.Handler{slog.NewJSONHandler(&b, nil)}}).With("password", "do-not-log")
	l.Info("operation", slog.Group("payload", "access_token", "do-not-log", "request_id", "visible"))
	if strings.Contains(b.String(), "do-not-log") || !strings.Contains(b.String(), "visible") {
		t.Fatal("redaction failed")
	}
}
