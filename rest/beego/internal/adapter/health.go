package adapter

import (
	"net/http"

	"github.com/beego/beego/v2/server/web"
	beecontext "github.com/beego/beego/v2/server/web/context"

	"github.com/go-mice/mice-framework/core/module/health"
	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/logger"
)

func registerHealthRoutes(reg *web.ControllerRegister, registryLog logger.Logger, checks []health.HealthChecker) {
	reg.Get("/health/live", func(bc *beecontext.Context) {
		setRoute(bc.Request.Context(), "/health/live")
		if err := httpserver.WriteJSON(bc.ResponseWriter, http.StatusOK, map[string]string{
			"status": "UP",
		}); err != nil {
			registryLog.Error(bc.Request.Context(), "health response failed", logger.Error(err))
		}
	})
	httpserver.LogRouteRegistered(registryLog, http.MethodGet,
		logger.String("handler", "HealthLiveHandler"),
		logger.String("path", "/health/live"),
	)

	reg.Get("/health/ready", func(bc *beecontext.Context) {
		setRoute(bc.Request.Context(), "/health/ready")
		status, response := httpserver.Readiness(bc.Request.Context(), registryLog, checks)
		if err := httpserver.WriteJSON(bc.ResponseWriter, status, response); err != nil {
			registryLog.Error(bc.Request.Context(), "health response failed", logger.Error(err))
		}
	})
	httpserver.LogRouteRegistered(registryLog, http.MethodGet,
		logger.String("handler", "HealthReadyHandler"),
		logger.String("path", "/health/ready"),
	)
}
