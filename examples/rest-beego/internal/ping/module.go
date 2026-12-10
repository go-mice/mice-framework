package ping

import (
	"net/http"

	"go.uber.org/zap"

	"github.com/go-mice/mice-framework/core"
	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/logger"
)

type PingHandler struct{ logger *zap.Logger }

func newHandler(log *zap.Logger) *PingHandler { return &PingHandler{logger: log} }

func (h *PingHandler) Version() string { return "v1" }
func (h *PingHandler) Method() string  { return http.MethodGet }
func (h *PingHandler) Path() string    { return "/ping" }
func (h *PingHandler) Handle(ctx httpserver.Context) error {
	logger.FromContext(ctx.Context(), h.logger).Info("handling ping request")
	return ctx.JSON(http.StatusOK, map[string]string{
		"status":     "pong",
		"request_id": ctx.RequestID(),
	})
}

func Module() core.Option {
	return core.Module("ping", core.AsHTTPHandler(newHandler))
}
