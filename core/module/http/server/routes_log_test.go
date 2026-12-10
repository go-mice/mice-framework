package server

import (
	"strings"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestLogRouteRegisteredAlignsVerbs(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	log := zap.New(core).Named("auto-registry")

	for _, method := range []string{"GET", "POST", "DELETE", "PATCH"} {
		LogRouteRegistered(log, method,
			zap.String("handler", "H"),
			zap.String("version", "v1"),
			zap.String("path", "/x"),
		)
	}

	entries := logs.All()
	if len(entries) != 4 {
		t.Fatalf("expected 4 entries, got %d", len(entries))
	}
	wantIdx := strings.Index(entries[0].Message, "route registered")
	for _, e := range entries {
		if e.LoggerName != "auto-registry" {
			t.Errorf("logger name = %q", e.LoggerName)
		}
		if idx := strings.Index(e.Message, "route registered"); idx != wantIdx {
			t.Errorf("message %q misaligned: column %d, want %d", e.Message, idx, wantIdx)
		}
		if len(e.Message) != len(entries[0].Message) {
			t.Errorf("message %q has different width", e.Message)
		}
		ctx := e.ContextMap()
		if ctx["handler"] != "H" || ctx["version"] != "v1" || ctx["path"] != "/x" {
			t.Errorf("structured fields broken: %+v", ctx)
		}
	}
	if entries[2].Message != "delete  route registered" {
		t.Errorf("unexpected message %q", entries[2].Message)
	}
}

func TestRouteRegisteredMessageLongMethodNotTruncated(t *testing.T) {
	if got := RouteRegisteredMessage("OPTIONS"); got != "options route registered" {
		t.Errorf("got %q", got)
	}
	if got := RouteRegisteredMessage("get"); got != "get     route registered" {
		t.Errorf("got %q", got)
	}
}
