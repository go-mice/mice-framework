package core

import (
	"fmt"
	"strings"
	"testing"

	"go.uber.org/fx/fxevent"

	"github.com/go-mice/mice-framework/core/config"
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

func TestBootEventLoggerReportsConfigurationErrorOnce(t *testing.T) {
	configErr := &config.Error{Problems: []string{"greeting is missing", "server.port must be at most 65535"}}
	innerLog, innerLogs := logger.NewObserver(logger.DebugLevel)
	startupLog, startupLogs := logger.NewObserver(logger.DebugLevel)
	eventLogger := &bootEventLogger{
		inner:      logger.NewFxEventLogger(innerLog, true),
		startupLog: startupLog,
		state:      &bootState{},
	}

	eventLogger.LogEvent(&fxevent.Provided{Err: fmt.Errorf("fx provide failed: %w", configErr)})
	eventLogger.LogEvent(&fxevent.Invoked{Err: fmt.Errorf("fx invoke failed: %w", configErr)})
	eventLogger.LogEvent(&fxevent.Started{Err: fmt.Errorf("fx start failed: %w", configErr)})

	entries := startupLogs.FilterLevelExact(logger.ErrorLevel).All()
	if len(entries) != 1 {
		t.Fatalf("configuration error logs = %+v, want exactly one", entries)
	}
	entry := entries[0]
	if !strings.Contains(entry.Message, "greeting is missing") ||
		!strings.Contains(entry.Message, "server.port must be at most 65535") {
		t.Fatalf("configuration error log = %+v", entry)
	}
	if entry.Stack != "" || len(entry.Context) != 0 {
		t.Errorf("configuration error includes internal details: %+v", entry)
	}
	if entries := innerLogs.All(); len(entries) != 0 {
		t.Errorf("Fx logger received duplicate details: %+v", entries)
	}
}
