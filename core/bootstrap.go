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

	"github.com/go-mice/mice-framework/core/config"
	"github.com/go-mice/mice-framework/core/module/health"
	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/lifecycle"
	"github.com/go-mice/mice-framework/core/module/logger"
	mqcontracts "github.com/go-mice/mice-framework/core/module/mq"
	streamcontracts "github.com/go-mice/mice-framework/core/module/streams"
	"github.com/go-mice/mice-framework/core/version"
)

type bootTiming struct {
	runStart     time.Time
	contextStart time.Time
}

type bootEventLogger struct {
	inner       fxevent.Logger
	runtimeLog  logger.Logger
	startupLog  logger.Logger
	routeLog    logger.Logger
	timing      *bootTiming
	state       *bootState
	routeMu     sync.Mutex
	routeErrors map[string]struct{}
}

func (l *bootEventLogger) LogEvent(event fxevent.Event) {
	if configErr := configEventError(event); configErr != nil {
		l.logConfigurationError(configErr)
		return
	}
	l.markErrorLoggedIfPresent(event)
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
			l.startupLog.Error(context.Background(), message)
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
		l.runtimeLog.Info(context.Background(), "context started",
			logger.Duration("context_time", time.Since(l.timing.contextStart).Round(time.Millisecond)),
			logger.Duration("total_time", time.Since(l.timing.runStart).Round(time.Millisecond)),
			logger.String("mice_version", version.Version),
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

func configEventError(event fxevent.Event) *config.Error {
	var err error
	switch e := event.(type) {
	case *fxevent.Provided:
		err = e.Err
	case *fxevent.Invoked:
		err = e.Err
	case *fxevent.Run:
		err = e.Err
	case *fxevent.Started:
		err = e.Err
	default:
		return nil
	}
	var configErr *config.Error
	if errors.As(err, &configErr) {
		return configErr
	}
	return nil
}

func (l *bootEventLogger) logConfigurationError(err *config.Error) {
	l.routeMu.Lock()
	defer l.routeMu.Unlock()
	if l.state == nil {
		l.state = &bootState{}
	}
	l.state.mu.Lock()
	if l.state.errorLogged {
		l.state.mu.Unlock()
		return
	}
	l.state.errorLogged = true
	l.state.mu.Unlock()
	l.startupLog.Error(context.Background(), "cannot start due to "+err.Error())
}

func (l *bootEventLogger) markErrorLoggedIfPresent(event fxevent.Event) {
	var err error
	switch e := event.(type) {
	case *fxevent.Provided:
		err = e.Err
	case *fxevent.Invoked:
		err = e.Err
	case *fxevent.Run:
		err = e.Err
	case *fxevent.OnStartExecuted:
		err = e.Err
	case *fxevent.Started:
		err = e.Err
	}
	if err == nil {
		return
	}
	if l.state == nil {
		return
	}
	l.state.mu.Lock()
	l.state.errorLogged = true
	l.state.mu.Unlock()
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
	l.routeLog.Named(err.HandlerName).Error(context.Background(), err.Error())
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
			fx.Invoke(func(lc lifecycle.Lifecycle, cfg *config.AppConfig, log logger.Logger, loader *config.Loader) {
				PrintBanner(os.Stdout, cfg, loader.Profile())
				coreLog := log.Named("mice-core").WithoutCaller()
				coreLog.Info(context.Background(), "core runtime initialized",
					logger.String("app", cfg.Name),
					logger.String("env", cfg.Env),
					logger.String("version", cfg.Version),
					logger.String("log_level", cfg.Log.Level),
					logger.String("mice_version", version.Version),
				)
				RegisterShutdown(lc, coreLog, "core/runtime", func(context.Context) error {
					return nil
				})
			}),
		),
		fx.WithLogger(func(log logger.Logger, cfg *config.AppConfig, timing *bootTiming, state *bootState) fxevent.Logger {
			return &bootEventLogger{
				inner:      logger.NewFxEventLogger(log, cfg.Fx.Verbose),
				runtimeLog: log.Named("runtime").WithoutCaller(),
				startupLog: log.Named("runtime").WithoutCaller().WithoutStacktrace(),
				routeLog:   log.WithoutCaller().WithoutStacktrace(),
				timing:     timing,
				state:      state,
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
