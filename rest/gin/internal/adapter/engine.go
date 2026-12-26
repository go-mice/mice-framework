package adapter

import (
	"fmt"

	"github.com/gin-gonic/gin"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/config"
	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/logger"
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
	log logger.Logger,
	handlers core.HTTPHandlers,
	checks core.HealthCheckers,
	middlewares core.HTTPMiddlewares,
) (*gin.Engine, httpserver.Router, error) {
	gin.SetMode(cfg.Mode)

	proxies, err := httpserver.ParseTrustedProxies(cfg.TrustedProxies)
	if err != nil {
		return nil, nil, err
	}
	engine := gin.New()
	if err := engine.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		return nil, nil, fmt.Errorf("rest/gin: configure trusted proxies: %w", err)
	}
	engine.Use(
		requestObservabilityMiddleware(log, proxies),
		recoveryMiddleware(log),
	)

	registryLog := log.Named("auto-registry").WithoutCaller()
	registerHealthRoutes(engine, registryLog, checks)

	if err := httpserver.RegisterHandlers(handlers, cfg.BasePath, appCfg.Name, cfg.IncludeAppName, func(name, version string) httpserver.Router {
		handlerLog := httpserver.HandlerRouteLogger(log, name, version)
		handlerRouter := newGinRouter(engine, log, handlerLog)
		handlerRouter.Use(middlewares...)
		return handlerRouter
	}); err != nil {
		return nil, nil, err
	}

	router := newGinRouter(engine, log, log.Named("router").WithoutCaller())
	router.Use(middlewares...)
	return engine, router, nil
}
