package restgin

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/go-mice/mice-framework/core/module/health"
	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
)

func registerHealthRoutes(engine *gin.Engine, registryLog *zap.Logger, checks []health.HealthChecker) {
	engine.GET("/health/live", func(gc *gin.Context) {
		gc.JSON(http.StatusOK, gin.H{
			"status": "UP",
		})
	})
	httpserver.LogRouteRegistered(registryLog, http.MethodGet,
		zap.String("handler", "HealthLiveHandler"),
		zap.String("path", "/health/live"),
	)

	engine.GET("/health/ready", func(gc *gin.Context) {
		status, response := httpserver.Readiness(gc.Request.Context(), registryLog, checks)
		gc.JSON(status, response)
	})
	httpserver.LogRouteRegistered(registryLog, http.MethodGet,
		zap.String("handler", "HealthReadyHandler"),
		zap.String("path", "/health/ready"),
	)
}
