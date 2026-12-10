package core

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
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
	"github.com/go-mice/mice-framework/core/module/propertysource"
	streamcontracts "github.com/go-mice/mice-framework/core/module/streams"
)

type Option struct {
	fxOpt fx.Option
}

type App struct {
	inner *fx.App
}

func (a *App) Err() error {
	return a.inner.Err()
}

func (a *App) Start(ctx context.Context) error {
	return a.inner.Start(ctx)
}

func (a *App) Stop(ctx context.Context) error {
	return a.inner.Stop(ctx)
}

func (a *App) Run() {
	a.inner.Run()
}

type HTTPHandlers []httpserver.HTTPHandler
type HTTPMiddlewares []httpserver.MiddlewareFunc
type HealthCheckers []health.HealthChecker
type StreamConsumers []streamcontracts.StreamConsumer
type QueueConsumers []mqcontracts.QueueConsumer

type bootTiming struct {
	runStart     time.Time
	contextStart time.Time
}

type bootEventLogger struct {
	inner      fxevent.Logger
	runtimeLog *zap.Logger
	startupLog *zap.Logger
	timing     *bootTiming
}

func (l *bootEventLogger) LogEvent(event fxevent.Event) {
	switch e := event.(type) {
	case *fxevent.OnStartExecuted:
		if opErr := addressInUse(e.Err); opErr != nil {
			message := "cannot start: port already in use; stop the other service or configure a different port"
			if addr, ok := opErr.Addr.(*net.TCPAddr); ok && addr != nil && addr.Port > 0 && addr.Port <= 65535 {
				message = fmt.Sprintf("cannot start: port %d is already in use; stop the other service or configure a different port", addr.Port)
			}
			l.startupLog.Error(message)
			return
		}
	case *fxevent.RollingBack:
		if addressInUse(e.StartErr) != nil {
			return
		}
	case *fxevent.Started:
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
				timing: timing,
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

func New(opts ...Option) *App {
	return newApp(time.Time{}, opts...)
}

func Run(opts ...Option) {
	newApp(time.Now(), opts...).Run()
}

func newApp(runStart time.Time, opts ...Option) *App {
	contextStart := time.Now()
	if runStart.IsZero() {
		runStart = contextStart
	}

	fxOpts := make([]fx.Option, 0, len(opts)+2)
	fxOpts = append(fxOpts, fx.Supply(&bootTiming{
		runStart:     runStart,
		contextStart: contextStart,
	}))
	fxOpts = append(fxOpts, coreModule())
	for _, opt := range opts {
		if opt.fxOpt != nil {
			fxOpts = append(fxOpts, opt.fxOpt)
		}
	}
	return &App{inner: fx.New(fxOpts...)}
}

// Module groups providers, lifecycle hooks and other options into a named
// application module that can be passed to New or Run.
func Module(name string, opts ...Option) Option {
	fxOpts := unwrapOptions(opts)
	return Option{fxOpt: fx.Module(name, fxOpts...)}
}

func Options(opts ...Option) Option {
	fxOpts := unwrapOptions(opts)
	return Option{fxOpt: fx.Options(fxOpts...)}
}

func Provide(constructors ...any) Option {
	return Option{fxOpt: fx.Provide(constructors...)}
}

func ProvideAs[I any](constructor any) Option {
	return Option{
		fxOpt: fx.Provide(
			fx.Annotate(constructor, fx.As(new(I))),
		),
	}
}

func Supply(values ...any) Option {
	return Option{fxOpt: fx.Supply(values...)}
}

func Invoke(funcs ...any) Option {
	return Option{fxOpt: fx.Invoke(funcs...)}
}

func Decorate(decorators ...any) Option {
	return Option{fxOpt: fx.Decorate(decorators...)}
}

func Populate(targets ...any) Option {
	return Option{fxOpt: fx.Populate(targets...)}
}

func OnLifecycle(hook lifecycle.Hook) Option {
	return Invoke(func(lc lifecycle.Lifecycle) {
		lc.Append(hook)
	})
}

func OnStart(fn func(context.Context) error) Option {
	return OnLifecycle(lifecycle.Hook{OnStart: fn})
}

func OnStop(component string, fn func(context.Context) error, fields ...zap.Field) Option {
	return Invoke(func(lc lifecycle.Lifecycle, log *zap.Logger) {
		RegisterShutdown(lc, log, component, fn, fields...)
	})
}

// AsHandler is the compatibility alias for AsHTTPHandler.
func AsHandler(constructor any) Option {
	return AsHTTPHandler(constructor)
}

func AsHTTPHandler(constructor any) Option {
	return Option{
		fxOpt: fx.Provide(
			fx.Annotate(
				constructor,
				fx.As(new(httpserver.HTTPHandler)),
				fx.ResultTags(`group:"http_handlers"`),
			),
		),
	}
}

// AsHTTPMiddleware registers middleware applied to automatic and manual HTTP
// routes before registration. Health endpoints are excluded. Fx value groups
// are unordered; compose middleware in one constructor if order matters.
func AsHTTPMiddleware(constructor any) Option {
	return Option{fxOpt: fx.Provide(fx.Annotate(constructor, fx.ResultTags(`group:"http_middlewares"`)))}
}

func AsQueueConsumer(constructor any) Option {
	return Option{
		fxOpt: fx.Provide(
			fx.Annotate(
				constructor,
				fx.As(new(mqcontracts.QueueConsumer)),
				fx.ResultTags(`group:"queue_consumers"`),
			),
		),
	}
}

func AsStreamConsumer(constructor any) Option {
	return Option{
		fxOpt: fx.Provide(
			fx.Annotate(
				constructor,
				fx.As(new(streamcontracts.StreamConsumer)),
				fx.ResultTags(`group:"stream_consumers"`),
			),
		),
	}
}

var instanceNamePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

func instanceTag(kind, name string) (string, error) {
	if !instanceNamePattern.MatchString(name) {
		return "", fmt.Errorf("core: invalid instance name %q: use letters, digits, underscores or hyphens", name)
	}
	return kind + ":" + strconv.Quote(name), nil
}

// ProvideNamedAs registers a named interface value. Constructors requiring named
// inputs can instead be annotated directly and passed to Provide.
func ProvideNamedAs[I any](name string, constructor any) Option {
	tag, err := instanceTag("name", name)
	if err != nil {
		return Option{fxOpt: fx.Error(err)}
	}
	return Option{fxOpt: fx.Provide(fx.Annotate(constructor, fx.As(new(I)), fx.ResultTags(tag)))}
}

// AsQueueConsumerFor registers a consumer in the instance-specific Fx group
// "queue_consumers_<name>", rather than the default global group.
func AsQueueConsumerFor(name string, constructor any) Option {
	return asConsumerFor[mqcontracts.QueueConsumer]("queue_consumers_", name, constructor)
}

// AsStreamConsumerFor registers a consumer in the instance-specific Fx group
// "stream_consumers_<name>", rather than the default global group.
func AsStreamConsumerFor(name string, constructor any) Option {
	return asConsumerFor[streamcontracts.StreamConsumer]("stream_consumers_", name, constructor)
}

func asConsumerFor[I any](prefix, name string, constructor any) Option {
	if _, err := instanceTag("name", name); err != nil {
		return Option{fxOpt: fx.Error(err)}
	}
	tag := "group:" + strconv.Quote(prefix+name)
	return Option{fxOpt: fx.Provide(fx.Annotate(constructor, fx.As(new(I)), fx.ResultTags(tag)))}
}

func AsPropertySource(constructor any) Option {
	return Option{
		fxOpt: fx.Provide(
			fx.Annotate(
				constructor,
				fx.As(new(propertysource.PropertySource)),
				fx.ResultTags(`group:"property_sources"`),
			),
		),
	}
}

func AsHealthChecker(constructor any) Option {
	return Option{
		fxOpt: fx.Provide(
			fx.Annotate(
				constructor,
				fx.As(new(health.HealthChecker)),
				fx.ResultTags(`group:"health_checks"`),
			),
		),
	}
}

func ProvideConfig[T any](prefix string, defaults ...map[string]any) Option {
	return Option{
		fxOpt: fx.Options(
			fx.Provide(func(loader *config.Loader) (T, error) {
				return config.BindTyped[T](loader, prefix, defaults...)
			}),
			fx.Invoke(func(T) {}),
		),
	}
}

// ProvideNamedConfig binds a configuration prefix and provides it under an Fx
// name, allowing multiple values of the same configuration type.
func ProvideNamedConfig[T any](name, prefix string, defaults ...map[string]any) Option {
	tag, err := instanceTag("name", name)
	if err != nil {
		return Option{fxOpt: fx.Error(err)}
	}
	return Option{fxOpt: fx.Options(
		fx.Provide(fx.Annotate(func(loader *config.Loader) (T, error) {
			return config.BindTyped[T](loader, prefix, defaults...)
		}, fx.ResultTags(tag))),
		fx.Invoke(fx.Annotate(func(T) {}, fx.ParamTags(tag))),
	)}
}

func WithConfigOptions(opts config.Options) Option {
	return Option{fxOpt: fx.Supply(&opts)}
}

func unwrapOptions(opts []Option) []fx.Option {
	fxOpts := make([]fx.Option, 0, len(opts))
	for _, opt := range opts {
		if opt.fxOpt != nil {
			fxOpts = append(fxOpts, opt.fxOpt)
		}
	}
	return fxOpts
}
