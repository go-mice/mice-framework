package echo

import (
	"net/http"

	"go.uber.org/zap"

	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/logger"
)

type EchoHandler struct {
	logger *zap.Logger
}

func NewEchoHandler(log *zap.Logger) *EchoHandler {
	return &EchoHandler{logger: log}
}

func (h *EchoHandler) Register(r httpserver.RouteRegistrar) httpserver.RouteRegistrar {
	return r.Version("v1").POST("echo", h.Handle)
}

func (h *EchoHandler) Handle(ctx httpserver.Context) error {
	reqLog := logger.FromContext(ctx.Context(), h.logger)

	var body struct {
		Text string `json:"text"`
	}

	if err := ctx.BindJSON(&body); err != nil || body.Text == "" {
		return ctx.JSON(http.StatusBadRequest, map[string]string{
			"error": "text is required",
		})
	}

	reqLog.Info("echoing payload", zap.Int("bytes", len(body.Text)))
	return ctx.JSON(http.StatusOK, map[string]any{
		"echo":       body.Text,
		"request_id": ctx.RequestID(),
	})
}

var _ httpserver.HTTPHandler = (*EchoHandler)(nil)
