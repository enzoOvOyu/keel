// Package telemetry 将同一条脱敏日志写入 JSON stdout 和 OTLP；不记录请求头、正文或原始依赖错误。
package telemetry

import (
	"context"
	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/resource"
	"log/slog"
	"os"
	"strings"
)

type handler struct{ handlers []slog.Handler }

func (h handler) Enabled(c context.Context, l slog.Level) bool { return h.handlers[0].Enabled(c, l) }
func sensitive(k string) bool {
	k = strings.ToLower(k)
	for _, part := range []string{"password", "secret", "token", "authorization", "cookie", "credential", "private_key", "master_key"} {
		if strings.Contains(k, part) {
			return true
		}
	}
	return false
}
func redact(a slog.Attr) slog.Attr {
	if sensitive(a.Key) {
		return slog.String(a.Key, "[REDACTED]")
	}
	if a.Value.Kind() == slog.KindGroup {
		items := a.Value.Group()
		for i := range items {
			items[i] = redact(items[i])
		}
		a.Value = slog.GroupValue(items...)
	}
	return a
}
func (h handler) Handle(c context.Context, r slog.Record) error {
	safe := slog.NewRecord(r.Time, r.Level, r.Message, r.PC)
	r.Attrs(func(a slog.Attr) bool { safe.AddAttrs(redact(a)); return true })
	for _, sink := range h.handlers {
		if err := sink.Handle(c, safe.Clone()); err != nil {
			return err
		}
	}
	return nil
}
func (h handler) WithAttrs(a []slog.Attr) slog.Handler {
	v := make([]slog.Attr, len(a))
	for i := range a {
		v[i] = redact(a[i])
	}
	out := handler{}
	for _, s := range h.handlers {
		out.handlers = append(out.handlers, s.WithAttrs(v))
	}
	return out
}
func (h handler) WithGroup(g string) slog.Handler {
	out := handler{}
	for _, s := range h.handlers {
		out.handlers = append(out.handlers, s.WithGroup(g))
	}
	return out
}
func New(ctx context.Context, environment string) (*slog.Logger, func(context.Context) error, error) {
	stdout := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
		switch a.Key {
		case slog.TimeKey:
			a.Key = "timestamp"
			a.Value = slog.TimeValue(a.Value.Time().UTC())
		case slog.LevelKey:
			a.Key = "severity"
		}
		return a
	}})
	h := handler{handlers: []slog.Handler{stdout}}
	shutdown := func(context.Context) error { return nil }
	if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") != "" {
		exp, err := otlploghttp.New(ctx)
		if err != nil {
			return nil, nil, err
		}
		p := sdklog.NewLoggerProvider(sdklog.WithProcessor(sdklog.NewBatchProcessor(exp)), sdklog.WithResource(resource.NewSchemaless(attribute.String("service.name", "keel-api"), attribute.String("deployment.environment", environment))))
		h.handlers = append(h.handlers, otelslog.NewHandler("keel-api", otelslog.WithLoggerProvider(p)))
		shutdown = p.Shutdown
	}
	return slog.New(h).With("service", "keel-api", "environment", environment), shutdown, nil
}
