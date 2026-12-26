package server

import (
	"net/http"

	"github.com/go-mice/mice-framework/core/module/logger"
)

// CombineMiddleware snapshots the middleware inherited by a new group.
func CombineMiddleware(parent, group []MiddlewareFunc) []MiddlewareFunc {
	combined := make([]MiddlewareFunc, 0, len(parent)+len(group))
	combined = append(combined, parent...)
	return append(combined, group...)
}

// Chain applies middleware in registration order.
func Chain(handler HandlerFunc, groups ...[]MiddlewareFunc) HandlerFunc {
	for i := len(groups) - 1; i >= 0; i-- {
		for j := len(groups[i]) - 1; j >= 0; j-- {
			handler = groups[i][j](handler)
		}
	}
	return handler
}

// Execute logs handler errors and writes a generic response only if uncommitted.
func Execute(ctx Context, handler HandlerFunc, written func() bool, path string, log logger.Logger) {
	if err := handler(ctx); err != nil {
		log.Error(ctx.Context(), "http handler returned error",
			logger.String("method", ctx.Request().Method), logger.String("path", path), logger.Error(err))
		if !written() {
			if writeErr := ctx.JSON(http.StatusInternalServerError, ErrorResponse(ctx.RequestID())); writeErr != nil {
				log.Error(ctx.Context(), "http error response failed", logger.Error(writeErr))
			}
		}
	}
}

// ErrorResponse is shared by handler-error and panic responses.
func ErrorResponse(requestID string) map[string]string {
	return map[string]string{"error": http.StatusText(http.StatusInternalServerError), "request_id": requestID}
}
