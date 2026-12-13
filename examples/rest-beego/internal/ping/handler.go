package ping

import (
	"net/http"

	"go.uber.org/zap"

	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/logger"
)

type PingHandler struct{ logger *zap.Logger }

func newHandler(log *zap.Logger) *PingHandler { return &PingHandler{logger: log} }

func (h *PingHandler) Register(r httpserver.RouteRegistrar) httpserver.RouteRegistrar {
	return r.Version("v1").GET("ping", h.Handle)
}

func (h *PingHandler) Handle(ctx httpserver.Context) error {
	logger.FromContext(ctx.Context(), h.logger).Info("handling ping request")
	return ctx.JSON(http.StatusOK, map[string]string{
		"status":     "pong",
		"request_id": ctx.RequestID(),
	})
}

var _ httpserver.HTTPHandler = (*PingHandler)(nil)
