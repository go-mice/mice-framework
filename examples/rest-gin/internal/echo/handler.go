package echo

import (
	"net/http"

	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/logger"
)

type EchoHandler struct {
	logger logger.Logger
}

func NewEchoHandler(log logger.Logger) *EchoHandler {
	return &EchoHandler{logger: log}
}

func (h *EchoHandler) Register(r httpserver.RouteRegistrar) httpserver.RouteRegistrar {
	return r.Version("v1").POST("echo", h.Handle)
}

func (h *EchoHandler) Handle(ctx httpserver.Context) error {
	var body struct {
		Text string `json:"text"`
	}

	if err := ctx.BindJSON(&body); err != nil || body.Text == "" {
		return ctx.JSON(http.StatusBadRequest, map[string]string{
			"error": "text is required",
		})
	}

	h.logger.Info(ctx.Context(), "echoing payload", logger.Int("bytes", len(body.Text)))
	return ctx.JSON(http.StatusOK, map[string]any{
		"echo":       body.Text,
		"request_id": ctx.RequestID(),
	})
}

var _ httpserver.HTTPHandler = (*EchoHandler)(nil)
