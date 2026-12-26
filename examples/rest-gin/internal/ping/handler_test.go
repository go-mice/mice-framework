package ping

import (
	"context"
	"testing"

	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/logger"
	appconfig "github.com/go-mice/mice-framework/examples/rest-gin/internal/config"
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
	base, injected := logger.NewObserver(logger.DebugLevel)
	requestLog, request := logger.NewObserver(logger.DebugLevel)
	service, err := NewService(&appconfig.Config{Greeting: &appconfig.GreetingConfig{}}, base)
	if err != nil {
		t.Fatal(err)
	}
	handler := NewPingHandler(service, base)

	if err := handler.Handle(testContext{ctx: context.Background()}); err != nil {
		t.Fatal(err)
	}
	if injected.FilterMessage("handling ping request").Len() != 1 || injected.FilterMessage("building ping response").Len() != 1 {
		t.Fatal("expected handler and service to use injected fallback logger")
	}

	ctx := logger.WithContext(context.Background(), requestLog.With(logger.String("request_id", "req-1")))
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
