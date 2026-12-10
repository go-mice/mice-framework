package greeting

import (
	"net/http"
	"strings"

	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
)

type GreetingHandler struct {
	service *Service
}

func NewGreetingHandler(service *Service) *GreetingHandler {
	return &GreetingHandler{service: service}
}

func (h *GreetingHandler) Version() string { return "v1" }
func (h *GreetingHandler) Method() string  { return http.MethodPost }
func (h *GreetingHandler) Path() string    { return "/greet" }
func (h *GreetingHandler) Handle(ctx httpserver.Context) error {
	var request struct {
		Name string `json:"name" binding:"required"`
	}
	if err := ctx.BindJSON(&request); err != nil || strings.TrimSpace(request.Name) == "" {
		return ctx.JSON(http.StatusBadRequest, map[string]string{"error": "name is required"})
	}
	return ctx.JSON(http.StatusOK, map[string]string{
		"message":    h.service.Greet(strings.TrimSpace(request.Name)),
		"request_id": ctx.RequestID(),
	})
}
