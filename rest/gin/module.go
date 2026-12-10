package restgin

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/config"
	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/lifecycle"
)

func NewEngine(
	appCfg *config.AppConfig,
	cfg *ServerConfig,
	log *zap.Logger,
	handlers core.HTTPHandlers,
	checks core.HealthCheckers,
) (*gin.Engine, httpserver.Router, error) {
	return newEngine(appCfg, cfg, log, handlers, checks, nil)
}

func newEngine(
	appCfg *config.AppConfig,
	cfg *ServerConfig,
	log *zap.Logger,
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

	registryLog := log.Named("auto-registry").WithOptions(zap.WithCaller(false))
	registerHealthRoutes(engine, registryLog, checks)

	for _, handler := range handlers {
		if handler == nil {
			continue
		}
		handlerName := httpserver.HandlerName(handler)
		version := strings.Trim(strings.TrimSpace(handler.Version()), "/")
		method, fullPath, err := httpserver.HandlerRoute(handler, cfg.BasePath, appCfg.Name, cfg.IncludeAppName)
		if err != nil {
			return nil, nil, fmt.Errorf("rest/gin: handler %q: %w", handlerName, err)
		}
		handlerLog := httpserver.HandlerRouteLogger(log, handlerName, version)
		handlerRouter := newGinRouter(engine, log, handlerLog)
		handlerRouter.Use(middlewares...)
		handlerRouter.Handle(method, fullPath, handler.Handle)
	}

	router := newGinRouter(engine, log, log.Named("router").WithOptions(zap.WithCaller(false)))
	router.Use(middlewares...)
	return engine, router, nil
}

type Server struct {
	cfg        *ServerConfig
	engine     *gin.Engine
	httpServer *http.Server
	logger     *zap.Logger

	mu        sync.RWMutex
	boundAddr string
}

func NewServer(lc lifecycle.Lifecycle, cfg *ServerConfig, engine *gin.Engine, log *zap.Logger) *Server {
	httpSrv := httpserver.NewServer(cfg.Addr(), engine, cfg.ReadTimeout, cfg.WriteTimeout, cfg.IdleTimeout)

	srv := &Server{
		cfg:        cfg,
		engine:     engine,
		httpServer: httpSrv,
		logger:     log,
		boundAddr:  cfg.Addr(),
	}

	serverLog := log.Named("http-server").WithOptions(zap.WithCaller(false))

	lc.Append(lifecycle.Hook{
		OnStart: func(ctx context.Context) error {
			var lcListen net.ListenConfig
			ln, err := lcListen.Listen(ctx, "tcp", cfg.Addr())
			if err != nil {
				return fmt.Errorf("rest/gin: listen on %s: %w", cfg.Addr(), err)
			}

			srv.mu.Lock()
			srv.boundAddr = ln.Addr().String()
			srv.mu.Unlock()

			serverLog.Info("http server listening",
				zap.String("addr", ln.Addr().String()),
				zap.String("mode", cfg.Mode),
			)

			go func() {
				if serveErr := httpSrv.Serve(ln); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
					serverLog.Error("http server exited unexpectedly", zap.Error(serveErr))
				}
			}()
			return nil
		},
		OnStop: func(ctx context.Context) error {
			shutdownCtx, cancel := context.WithTimeout(ctx, cfg.ShutdownTimeout)
			defer cancel()

			done := core.BeginShutdown(serverLog, "rest-gin/http-server",
				zap.String("addr", srv.Addr()),
				zap.Duration("timeout", cfg.ShutdownTimeout),
			)
			if err := httpSrv.Shutdown(shutdownCtx); err != nil {
				err = fmt.Errorf("rest/gin: graceful shutdown: %w", err)
				done(err)
				return err
			}
			done(nil)
			return nil
		},
	})

	return srv
}

func (s *Server) Handler() http.Handler {
	return s.engine
}

func (s *Server) Addr() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.boundAddr
}

func Module() core.Option {
	return core.Module(
		"rest-gin",
		core.Provide(
			NewServerConfig,
			newEngine,
			NewServer,
		),
		core.Invoke(func(*Server) {}),
	)
}
