package core

import (
	"context"
	"time"

	"go.uber.org/fx"

	"github.com/go-mice/mice-framework/core/module/lifecycle"
	"github.com/go-mice/mice-framework/core/module/logger"
)

type fxLifecycleAdapter struct {
	lc fx.Lifecycle
}

func newLifecycleAdapter(lc fx.Lifecycle) lifecycle.Lifecycle {
	return &fxLifecycleAdapter{lc: lc}
}

func (a *fxLifecycleAdapter) Append(hook lifecycle.Hook) {
	a.lc.Append(fx.Hook{
		OnStart: hook.OnStart,
		OnStop:  hook.OnStop,
	})
}

type fxShutdownerAdapter struct {
	shutdowner fx.Shutdowner
}

func newShutdownerAdapter(s fx.Shutdowner) lifecycle.Shutdowner {
	return &fxShutdownerAdapter{shutdowner: s}
}

func (a *fxShutdownerAdapter) Shutdown() error {
	return a.shutdowner.Shutdown()
}

func BeginShutdown(log logger.Logger, component string, fields ...logger.Field) func(error) {
	if log == nil {
		log = logger.Nop()
	}
	cleanLog := log.WithoutCaller()

	start := time.Now()
	startFields := make([]logger.Field, 0, len(fields)+1)
	startFields = append(startFields, logger.String("component", component))
	startFields = append(startFields, fields...)
	cleanLog.Info(context.Background(), "shutting down", startFields...)

	return func(err error) {
		stopFields := []logger.Field{
			logger.String("component", component),
			logger.Duration("elapsed", time.Since(start)),
		}
		if err != nil {
			stopFields = append(stopFields, logger.Error(err))
			cleanLog.Error(context.Background(), "shutdown failed", stopFields...)
			return
		}
		cleanLog.Info(context.Background(), "stopped", stopFields...)
	}
}

func WrapStop(log logger.Logger, component string, fn func(context.Context) error, fields ...logger.Field) func(context.Context) error {
	return func(ctx context.Context) error {
		done := BeginShutdown(log, component, fields...)
		var err error
		if fn != nil {
			err = fn(ctx)
		}
		done(err)
		return err
	}
}

func RegisterShutdown(lc lifecycle.Lifecycle, log logger.Logger, component string, fn func(context.Context) error, fields ...logger.Field) {
	lc.Append(lifecycle.Hook{
		OnStop: WrapStop(log, component, fn, fields...),
	})
}
