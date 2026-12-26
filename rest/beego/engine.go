package restbeego

import (
	"net/http"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/config"
	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/logger"
	"github.com/go-mice/mice-framework/rest/beego/internal/adapter"
)

func NewEngine(
	appCfg *config.AppConfig,
	log logger.Logger,
	handlers core.HTTPHandlers,
	checks core.HealthCheckers,
) (http.Handler, httpserver.Router, error) {
	return newEngine(appCfg, &ServerConfig{IncludeAppName: true}, log, handlers, checks, nil)
}

func newEngine(
	appCfg *config.AppConfig,
	cfg *ServerConfig,
	log logger.Logger,
	handlers core.HTTPHandlers,
	checks core.HealthCheckers,
	middlewares core.HTTPMiddlewares,
) (http.Handler, httpserver.Router, error) {
	return adapter.NewEngine(appCfg, adapter.Config{
		Mode:           cfg.Mode,
		TrustedProxies: cfg.TrustedProxies,
		BasePath:       cfg.BasePath,
		IncludeAppName: cfg.IncludeAppName,
	}, log, handlers, checks, middlewares)
}
