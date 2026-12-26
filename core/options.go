package core

import (
	"context"
	"fmt"
	"reflect"
	"regexp"
	"strconv"

	"go.uber.org/fx"

	"github.com/go-mice/mice-framework/core/config"
	"github.com/go-mice/mice-framework/core/module/health"
	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/lifecycle"
	"github.com/go-mice/mice-framework/core/module/logger"
	mqcontracts "github.com/go-mice/mice-framework/core/module/mq"
	"github.com/go-mice/mice-framework/core/module/propertysource"
	streamcontracts "github.com/go-mice/mice-framework/core/module/streams"
)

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

func OnStop(component string, fn func(context.Context) error, fields ...logger.Field) Option {
	return Invoke(func(lc lifecycle.Lifecycle, log logger.Logger) {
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

// ProvideRootConfig binds and validates one application-owned configuration
// tree. Typed section providers resolve from this value instead of binding
// their prefixes independently.
func ProvideRootConfig[T any](defaults ...map[string]any) Option {
	return Option{
		fxOpt: fx.Options(
			fx.Supply(config.NewRootBinding[T](defaults...)),
			fx.Provide(func(loader *config.Loader) (*T, error) {
				return config.RootTyped[T](loader)
			}),
			fx.Invoke(func(*T) {}),
		),
	}
}

// ProvideConfig resolves a required section from the canonical root
// configuration. It fails application construction if the section is absent.
func ProvideConfig[T any](prefix string, defaults ...map[string]any) Option {
	return Option{
		fxOpt: fx.Options(
			fx.Provide(
				fx.Annotate(
					func() config.RequiredSection {
						return config.RequiredSection{Prefix: prefix, Type: reflect.TypeOf((*T)(nil)).Elem()}
					},
					fx.ResultTags(`group:"required_config_sections"`),
				),
			),
			fx.Provide(func(loader *config.Loader) (*T, error) {
				return config.ResolveTyped[T](loader, prefix, defaults...)
			}),
			fx.Invoke(func(*T) {}),
		),
	}
}

// ProvideNamedConfig exposes a named section from the canonical root.
func ProvideNamedConfig[T any](name, prefix string) Option {
	tag, err := instanceTag("name", name)
	if err != nil {
		return Option{fxOpt: fx.Error(err)}
	}
	return Option{fxOpt: fx.Options(
		fx.Provide(fx.Annotate(
			func() config.RequiredSection {
				return config.RequiredSection{Prefix: prefix, Type: reflect.TypeOf((*T)(nil)).Elem()}
			},
			fx.ResultTags(`group:"required_config_sections"`),
		)),
		fx.Provide(fx.Annotate(func(loader *config.Loader) (*T, error) {
			return config.ResolveTyped[T](loader, prefix)
		}, fx.ResultTags(tag))),
		fx.Invoke(fx.Annotate(func(*T) {}, fx.ParamTags(tag))),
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
