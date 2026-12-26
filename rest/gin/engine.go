package restgin

import (
	"github.com/gin-gonic/gin"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/config"
	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/logger"
	"github.com/go-mice/mice-framework/rest/gin/internal/adapter"
)

func NewEngine(
	appCfg *config.AppConfig,
	cfg *ServerConfig,
	log logger.Logger,
	handlers core.HTTPHandlers,
	checks core.HealthCheckers,
) (*gin.Engine, httpserver.Router, error) {
	return newEngine(appCfg, cfg, log, handlers, checks, nil)
}

func newEngine(
	appCfg *config.AppConfig,
	cfg *ServerConfig,
	log logger.Logger,
	handlers core.HTTPHandlers,
	checks core.HealthCheckers,
	middlewares core.HTTPMiddlewares,
) (*gin.Engine, httpserver.Router, error) {
	return adapter.NewEngine(appCfg, adapter.Config{
		Mode:           cfg.Mode,
		TrustedProxies: cfg.TrustedProxies,
		BasePath:       cfg.BasePath,
		IncludeAppName: cfg.IncludeAppName,
	}, log, handlers, checks, middlewares)
}
