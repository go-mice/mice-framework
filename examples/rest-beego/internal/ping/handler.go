package ping

import (
	"net/http"

	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/logger"
)

type PingHandler struct{ logger logger.Logger }

func newHandler(log logger.Logger) *PingHandler { return &PingHandler{logger: log} }

func (h *PingHandler) Register(r httpserver.RouteRegistrar) httpserver.RouteRegistrar {
	return r.Version("v1").GET("ping", h.Handle)
}

func (h *PingHandler) Handle(ctx httpserver.Context) error {
	h.logger.Info(ctx.Context(), "handling ping request")
	return ctx.JSON(http.StatusOK, map[string]string{
		"status":     "pong",
		"request_id": ctx.RequestID(),
	})
}

var _ httpserver.HTTPHandler = (*PingHandler)(nil)
