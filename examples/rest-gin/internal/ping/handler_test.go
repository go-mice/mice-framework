package ping

import (
	"context"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/go-mice/mice-framework/core/config"
	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/logger"
)

type contextMethods interface{ httpserver.Context }

type testContext struct {
	contextMethods
	ctx context.Context
}

func (c testContext) Context() context.Context { return c.ctx }
func (testContext) RequestID() string          { return "req-1" }
func (testContext) JSON(int, any) error        { return nil }

func TestPingHandlerContextLoggerAndFallback(t *testing.T) {
	injectedCore, injected := observer.New(zap.DebugLevel)
	requestCore, request := observer.New(zap.DebugLevel)
	base := zap.New(injectedCore)
	handler := NewPingHandler(NewService(&config.AppConfig{}, GreetingConfig{}, base), base)

	if err := handler.Handle(testContext{ctx: context.Background()}); err != nil {
		t.Fatal(err)
	}
	if injected.FilterMessage("handling ping request").Len() != 1 || injected.FilterMessage("building ping response").Len() != 1 {
		t.Fatal("expected handler and service to use injected fallback logger")
	}

	ctx := logger.WithContext(context.Background(), zap.New(requestCore).With(zap.String("request_id", "req-1")))
	if err := handler.Handle(testContext{ctx: ctx}); err != nil {
		t.Fatal(err)
	}
	for _, message := range []string{"handling ping request", "building ping response"} {
		logs := request.FilterMessage(message).All()
		if len(logs) != 1 || logs[0].ContextMap()["request_id"] != "req-1" {
			t.Fatalf("unexpected %s logs: %+v", message, logs)
		}
	}
}
