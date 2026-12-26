package logger_test

import (
	"context"
	"testing"
	"time"

	"github.com/go-mice/mice-framework/core/module/logger"
)

type customLogger struct {
	fields []logger.Field
}

func (*customLogger) Debug(context.Context, string, ...logger.Field) {}
func (*customLogger) Info(context.Context, string, ...logger.Field)  {}
func (*customLogger) Warn(context.Context, string, ...logger.Field)  {}
func (l *customLogger) Error(_ context.Context, _ string, fields ...logger.Field) {
	l.fields = append([]logger.Field(nil), fields...)
}
func (l *customLogger) Named(string) logger.Logger         { return l }
func (l *customLogger) With(...logger.Field) logger.Logger { return l }
func (l *customLogger) WithoutCaller() logger.Logger       { return l }
func (l *customLogger) WithoutStacktrace() logger.Logger   { return l }
func (*customLogger) Sync() error                          { return nil }

func TestFieldsCanBeImplementedByAnotherProvider(t *testing.T) {
	custom := &customLogger{}
	var log logger.Logger = custom
	log.Error(context.Background(), "failed",
		logger.String("component", "orders"),
		logger.Duration("elapsed", 2*time.Second),
	)

	if len(custom.fields) != 2 {
		t.Fatalf("fields = %d, want 2", len(custom.fields))
	}
	if custom.fields[0].Kind() != logger.StringField ||
		custom.fields[0].Key() != "component" ||
		custom.fields[0].Value() != "orders" {
		t.Fatalf("unexpected string field: %+v", custom.fields[0])
	}
	if custom.fields[1].Kind() != logger.DurationField ||
		custom.fields[1].Value() != 2*time.Second {
		t.Fatalf("unexpected duration field: %+v", custom.fields[1])
	}
}

func TestContextMethodsUseContextLoggerAndApplyFallbackTransforms(t *testing.T) {
	base, baseLogs := logger.NewObserver(logger.DebugLevel)
	request, requestLogs := logger.NewObserver(logger.DebugLevel)
	ctx := logger.WithContext(
		context.Background(),
		request.With(logger.String("request_id", "req-1")),
	)

	base.Named("ping-service").
		With(logger.String("component", "ping")).
		Debug(ctx, "building ping response")

	entries := requestLogs.FilterMessage("building ping response").All()
	if len(entries) != 1 {
		t.Fatalf("context log entries = %d, want 1", len(entries))
	}
	entry := entries[0]
	if entry.LoggerName != "ping-service" {
		t.Fatalf("logger name = %q, want ping-service", entry.LoggerName)
	}
	fields := entry.ContextMap()
	if fields["request_id"] != "req-1" {
		t.Fatalf("request_id = %v, want req-1", fields["request_id"])
	}
	if fields["component"] != "ping" {
		t.Fatalf("component = %v, want ping", fields["component"])
	}
	if baseLogs.Len() != 0 {
		t.Fatalf("base logger received %d entries, want 0", baseLogs.Len())
	}
}

func TestContextMethodsFallbackAndDirectMethods(t *testing.T) {
	base, logs := logger.NewObserver(logger.DebugLevel)
	named := base.Named("worker")

	named.Info(context.Background(), "context fallback", logger.Int("attempt", 1))
	named.Info(context.Background(), "direct log", logger.Int("attempt", 2))

	entries := logs.All()
	if len(entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(entries))
	}
	for _, entry := range entries {
		if entry.LoggerName != "worker" {
			t.Fatalf("logger name = %q, want worker", entry.LoggerName)
		}
	}
	if entries[0].ContextMap()["attempt"] != int64(1) {
		t.Fatalf("context fallback attempt = %v, want 1", entries[0].ContextMap()["attempt"])
	}
	if entries[1].ContextMap()["attempt"] != int64(2) {
		t.Fatalf("direct attempt = %v, want 2", entries[1].ContextMap()["attempt"])
	}
}
