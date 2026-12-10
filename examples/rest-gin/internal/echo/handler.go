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

func (h *EchoHandler) Version() string { return "v1" }
func (h *EchoHandler) Method() string  { return http.MethodPost }
func (h *EchoHandler) Path() string    { return "/echo" }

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
