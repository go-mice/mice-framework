package core

import (
	"fmt"
	"testing"

	"go.uber.org/fx/fxevent"

	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/logger"
)

func TestBootEventLoggerReportsRouteConfigErrorOnce(t *testing.T) {
	const want = `cannot register OrdersHandler: invalid route version "v2-beta" (expected a numeric version like "v1", "v1.0", or "v1.0.1" without tags or wildcards)`
	routeErr := &httpserver.RouteConfigError{HandlerName: "OrdersHandler", Version: "v2-beta"}
	innerLog, innerLogs := logger.NewObserver(logger.DebugLevel)
	routeLog, routeLogs := logger.NewObserver(logger.DebugLevel)
	eventLogger := &bootEventLogger{
		inner:    logger.NewFxEventLogger(innerLog, true),
		routeLog: routeLog,
	}

	eventLogger.LogEvent(&fxevent.Run{Err: fmt.Errorf("fx provide failed: %w", routeErr)})
	eventLogger.LogEvent(&fxevent.Invoked{Err: fmt.Errorf("fx invoke failed: %w", routeErr)})

	entries := routeLogs.FilterLevelExact(logger.ErrorLevel).All()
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
