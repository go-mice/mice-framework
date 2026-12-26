package adapter

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/go-mice/mice-framework/core/module/health"
	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/logger"
)

func registerHealthRoutes(engine *gin.Engine, registryLog logger.Logger, checks []health.HealthChecker) {
	engine.GET("/health/live", func(gc *gin.Context) {
		gc.JSON(http.StatusOK, gin.H{
			"status": "UP",
		})
	})
	httpserver.LogRouteRegistered(registryLog, http.MethodGet,
		logger.String("handler", "HealthLiveHandler"),
		logger.String("path", "/health/live"),
	)

	engine.GET("/health/ready", func(gc *gin.Context) {
		status, response := httpserver.Readiness(gc.Request.Context(), registryLog, checks)
		gc.JSON(status, response)
	})
	httpserver.LogRouteRegistered(registryLog, http.MethodGet,
		logger.String("handler", "HealthReadyHandler"),
		logger.String("path", "/health/ready"),
	)
}
