package restbeego

import (
	"net/http"

	"github.com/beego/beego/v2/server/web"
	beecontext "github.com/beego/beego/v2/server/web/context"
	"go.uber.org/zap"

	"github.com/go-mice/mice-framework/core/module/health"
	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
)

func registerHealthRoutes(reg *web.ControllerRegister, registryLog *zap.Logger, checks []health.HealthChecker) {
	reg.Get("/health/live", func(bc *beecontext.Context) {
		setRoute(bc.Request.Context(), "/health/live")
		if err := httpserver.WriteJSON(bc.ResponseWriter, http.StatusOK, map[string]string{
			"status": "UP",
		}); err != nil {
			registryLog.Error("health response failed", zap.Error(err))
		}
	})
	httpserver.LogRouteRegistered(registryLog, http.MethodGet,
		zap.String("handler", "HealthLiveHandler"),
		zap.String("path", "/health/live"),
	)

	reg.Get("/health/ready", func(bc *beecontext.Context) {
		setRoute(bc.Request.Context(), "/health/ready")
		status, response := httpserver.Readiness(bc.Request.Context(), registryLog, checks)
		if err := httpserver.WriteJSON(bc.ResponseWriter, status, response); err != nil {
			registryLog.Error("health response failed", zap.Error(err))
		}
	})
	httpserver.LogRouteRegistered(registryLog, http.MethodGet,
		zap.String("handler", "HealthReadyHandler"),
		zap.String("path", "/health/ready"),
	)
}
