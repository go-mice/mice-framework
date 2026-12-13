package core

import (
	"fmt"
	"testing"

	"go.uber.org/fx/fxevent"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
)

func TestBootEventLoggerReportsRouteConfigErrorOnce(t *testing.T) {
	const want = `cannot register OrdersHandler: invalid route version "v2-beta" (expected a numeric version like "v1", "v1.0", or "v1.0.1" without tags or wildcards)`
	routeErr := &httpserver.RouteConfigError{HandlerName: "OrdersHandler", Version: "v2-beta"}
	innerCore, innerLogs := observer.New(zap.DebugLevel)
	routeCore, routeLogs := observer.New(zap.DebugLevel)
	logger := &bootEventLogger{
		inner:    &fxevent.ZapLogger{Logger: zap.New(innerCore)},
		routeLog: zap.New(routeCore),
	}

	logger.LogEvent(&fxevent.Run{Err: fmt.Errorf("fx provide failed: %w", routeErr)})
	logger.LogEvent(&fxevent.Invoked{Err: fmt.Errorf("fx invoke failed: %w", routeErr)})

	entries := routeLogs.FilterLevelExact(zap.ErrorLevel).All()
	if len(entries) != 1 {
		t.Fatalf("route error logs = %+v, want exactly one", entries)
	}
	if entry := entries[0]; entry.LoggerName != "OrdersHandler" || entry.Message != want || entry.Stack != "" || len(entry.Context) != 0 {
		t.Errorf("route error log = %+v", entry)
	}
	if entries := innerLogs.All(); len(entries) != 0 {
		t.Errorf("Fx logger received duplicate details: %+v", entries)
	}
}
