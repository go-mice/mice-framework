package core

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"

	"go.uber.org/fx"
	"go.uber.org/fx/fxevent"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/go-mice/mice-framework/core/config"
	"github.com/go-mice/mice-framework/core/module/health"
	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/lifecycle"
	"github.com/go-mice/mice-framework/core/module/logger"
	mqcontracts "github.com/go-mice/mice-framework/core/module/mq"
	streamcontracts "github.com/go-mice/mice-framework/core/module/streams"
)

type bootTiming struct {
	runStart     time.Time
	contextStart time.Time
}

type bootEventLogger struct {
	inner       fxevent.Logger
	runtimeLog  *zap.Logger
	startupLog  *zap.Logger
	routeLog    *zap.Logger
	timing      *bootTiming
	routeMu     sync.Mutex
	routeErrors map[string]struct{}
}

func (l *bootEventLogger) LogEvent(event fxevent.Event) {
	switch e := event.(type) {
	case *fxevent.Run:
		if routeErr := routeConfigError(e.Err); routeErr != nil {
			l.logRouteConfigError(routeErr)
			return
		}
	case *fxevent.Invoked:
		if routeErr := routeConfigError(e.Err); routeErr != nil {
			l.logRouteConfigError(routeErr)
			return
		}
	case *fxevent.OnStartExecuted:
		if routeErr := routeConfigError(e.Err); routeErr != nil {
			l.logRouteConfigError(routeErr)
			return
		}
		if opErr := addressInUse(e.Err); opErr != nil {
			message := "cannot start: port already in use; stop the other service or configure a different port"
			if addr, ok := opErr.Addr.(*net.TCPAddr); ok && addr != nil && addr.Port > 0 && addr.Port <= 65535 {
				message = fmt.Sprintf("cannot start: port %d is already in use; stop the other service or configure a different port", addr.Port)
			}
			l.startupLog.Error(message)
			return
		}
	case *fxevent.RollingBack:
		if routeConfigError(e.StartErr) != nil {
			return
		}
		if addressInUse(e.StartErr) != nil {
			return
		}
	case *fxevent.Started:
		if routeConfigError(e.Err) != nil {
			return
		}
		if addressInUse(e.Err) != nil {
			return
		}
	}
	l.inner.LogEvent(event)

	if e, ok := event.(*fxevent.Started); ok && e.Err == nil {
		l.runtimeLog.Info("context started",
			zap.Duration("context_time", time.Since(l.timing.contextStart).Round(time.Millisecond)),
			zap.Duration("total_time", time.Since(l.timing.runStart).Round(time.Millisecond)),
		)
	}
}

func routeConfigError(err error) *httpserver.RouteConfigError {
	var configErr *httpserver.RouteConfigError
	if errors.As(err, &configErr) {
		return configErr
	}
	return nil
}

func (l *bootEventLogger) logRouteConfigError(err *httpserver.RouteConfigError) {
	key := err.HandlerName + "\x00" + err.Version
	l.routeMu.Lock()
	defer l.routeMu.Unlock()
	if l.routeErrors == nil {
		l.routeErrors = make(map[string]struct{})
	}
	if _, exists := l.routeErrors[key]; exists {
		return
	}
	l.routeErrors[key] = struct{}{}
	l.routeLog.Named(err.HandlerName).Error(err.Error())
}

func addressInUse(err error) *net.OpError {
	var opErr *net.OpError
	if errors.Is(err, syscall.EADDRINUSE) && errors.As(err, &opErr) &&
		opErr.Op == "listen" && strings.HasPrefix(opErr.Net, "tcp") {
		return opErr
	}
	return nil
}

func coreModule() fx.Option {
	return fx.Options(
		fx.Module(
			"core",
			logger.Module,
			fx.Provide(
				newLifecycleAdapter,
				newShutdownerAdapter,
				config.NewFxLoader,
				config.NewAppConfig,
				collectHTTPHandlers,
				collectHTTPMiddlewares,
				collectHealthCheckers,
				collectStreamConsumers,
				collectQueueConsumers,
			),
			fx.Invoke(func(lc lifecycle.Lifecycle, cfg *config.AppConfig, log *zap.Logger, loader *config.Loader) {
				PrintBanner(os.Stdout, cfg, loader.Profile())
				coreLog := log.Named("mice-core").WithOptions(zap.WithCaller(false))
				coreLog.Info("core runtime initialized",
					zap.String("app", cfg.Name),
					zap.String("env", cfg.Env),
					zap.String("version", cfg.Version),
					zap.String("log_level", cfg.Log.Level),
				)
				RegisterShutdown(lc, coreLog, "core/runtime", func(context.Context) error {
					return nil
				})
			}),
		),
		fx.WithLogger(func(log *zap.Logger, cfg *config.AppConfig, timing *bootTiming) fxevent.Logger {
			zl := &fxevent.ZapLogger{Logger: log.Named("fx")}
			if cfg.Fx.Verbose {
				zl.UseLogLevel(zapcore.InfoLevel)
			} else {
				zl.UseLogLevel(zapcore.DebugLevel)
			}
			return &bootEventLogger{
				inner:      zl,
				runtimeLog: log.Named("runtime").WithOptions(zap.WithCaller(false)),
				startupLog: log.Named("runtime").WithOptions(
					zap.WithCaller(false), zap.AddStacktrace(zapcore.FatalLevel+1)),
				routeLog: log.WithOptions(zap.WithCaller(false), zap.AddStacktrace(zapcore.FatalLevel+1)),
				timing:   timing,
			}
		}),
	)
}

func collectHTTPHandlers(in struct {
	fx.In
	Items []httpserver.HTTPHandler `group:"http_handlers"`
}) HTTPHandlers {
	return HTTPHandlers(in.Items)
}

func collectHTTPMiddlewares(in struct {
	fx.In
	Items []httpserver.MiddlewareFunc `group:"http_middlewares"`
}) HTTPMiddlewares {
	return HTTPMiddlewares(in.Items)
}

func collectHealthCheckers(in struct {
	fx.In
	Items []health.HealthChecker `group:"health_checks"`
}) HealthCheckers {
	return HealthCheckers(in.Items)
}

func collectStreamConsumers(in struct {
	fx.In
	Items []streamcontracts.StreamConsumer `group:"stream_consumers"`
}) StreamConsumers {
	return StreamConsumers(in.Items)
}

func collectQueueConsumers(in struct {
	fx.In
	Items []mqcontracts.QueueConsumer `group:"queue_consumers"`
}) QueueConsumers {
	return QueueConsumers(in.Items)
}
