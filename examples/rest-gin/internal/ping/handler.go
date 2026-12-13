package ping

import (
	"net/http"

	"go.uber.org/zap"

	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/logger"
)

type PingHandler struct {
	service *Service
	logger  *zap.Logger
}

func NewPingHandler(service *Service, log *zap.Logger) *PingHandler {
	return &PingHandler{
		service: service,
		logger:  log,
	}
}

func (h *PingHandler) Register(r httpserver.RouteRegistrar) httpserver.RouteRegistrar {
	return r.Version("v1").GET("ping", h.Handle)
}

func (h *PingHandler) Handle(ctx httpserver.Context) error {
	reqLog := logger.FromContext(ctx.Context(), h.logger)
	reqLog.Info("handling ping request")

	response := h.service.Ping(ctx.Context())
	return ctx.JSON(http.StatusOK, map[string]any{
		"status": "pong", "app": response.App, "env": response.Env,
		"message": response.Message, "request_id": ctx.RequestID(),
	})
}

var _ httpserver.HTTPHandler = (*PingHandler)(nil)
