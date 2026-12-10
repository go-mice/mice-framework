package ping

import (
	"net/http"

	"go.uber.org/zap"

	"github.com/go-mice/mice-framework/core/config"
	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/logger"
)

type GreetingConfig struct {
	Message string `mapstructure:"message" validate:"required"`
}

type PingHandler struct {
	service *Service
	logger  *zap.Logger
}

func NewService(appCfg *config.AppConfig, greetingCfg GreetingConfig, log *zap.Logger) *Service {
	return &Service{app: appCfg.Name, env: appCfg.Env, message: greetingCfg.Message, logger: log}
}

func NewPingHandler(service *Service, log *zap.Logger) *PingHandler {
	return &PingHandler{
		service: service,
		logger:  log,
	}
}

func (h *PingHandler) Version() string { return "v1" }
func (h *PingHandler) Method() string  { return http.MethodGet }
func (h *PingHandler) Path() string    { return "/ping" }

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
