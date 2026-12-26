package adapter

import (
	"net/http"

	"github.com/beego/beego/v2/server/web"
	"go.uber.org/zap"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/config"
	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
)

type Config struct {
	Mode           string
	TrustedProxies []string
	BasePath       string
	IncludeAppName bool
}

func NewEngine(
	appCfg *config.AppConfig,
	cfg Config,
	log *zap.Logger,
	handlers core.HTTPHandlers,
	checks core.HealthCheckers,
	middlewares core.HTTPMiddlewares,
) (http.Handler, httpserver.Router, error) {
	proxies, err := httpserver.ParseTrustedProxies(cfg.TrustedProxies)
	if err != nil {
		return nil, nil, err
	}
	webConfig := *web.BeeApp.Cfg
	webConfig.Log.AccessLogs = true
	switch cfg.Mode {
	case "debug", "dev":
		webConfig.RunMode = web.DEV
	case "release", "prod":
		webConfig.RunMode = web.PROD
	case "test":
		webConfig.RunMode = "test"
	}
	reg := web.NewControllerRegisterWithCfg(&webConfig)
	registryLog := log.Named("auto-registry").WithOptions(zap.WithCaller(false))

	registerHealthRoutes(reg, registryLog, checks)

	if err := httpserver.RegisterHandlers(handlers, cfg.BasePath, appCfg.Name, cfg.IncludeAppName, func(name, version string) httpserver.Router {
		handlerLog := httpserver.HandlerRouteLogger(log, name, version)
		handlerRouter := newBeegoRouter(reg, log, handlerLog)
		handlerRouter.Use(middlewares...)
		return handlerRouter
	}); err != nil {
		return nil, nil, err
	}

	router := newBeegoRouter(reg, log, log.Named("router").WithOptions(zap.WithCaller(false)))
	router.Use(middlewares...)
	return wrapHandler(reg, log, proxies), router, nil
}
