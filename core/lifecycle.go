package core

import (
	"context"
	"time"

	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/go-mice/mice-framework/core/module/lifecycle"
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

func BeginShutdown(log *zap.Logger, component string, fields ...zap.Field) func(error) {
	if log == nil {
		log = zap.NewNop()
	}
	cleanLog := log.WithOptions(zap.WithCaller(false))

	start := time.Now()
	startFields := make([]zap.Field, 0, len(fields)+1)
	startFields = append(startFields, zap.String("component", component))
	startFields = append(startFields, fields...)
	cleanLog.Info("shutting down", startFields...)

	return func(err error) {
		stopFields := []zap.Field{
			zap.String("component", component),
			zap.Duration("elapsed", time.Since(start)),
		}
		if err != nil {
			stopFields = append(stopFields, zap.Error(err))
			cleanLog.Error("shutdown failed", stopFields...)
			return
		}
		cleanLog.Info("stopped", stopFields...)
	}
}

func WrapStop(log *zap.Logger, component string, fn func(context.Context) error, fields ...zap.Field) func(context.Context) error {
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

func RegisterShutdown(lc lifecycle.Lifecycle, log *zap.Logger, component string, fn func(context.Context) error, fields ...zap.Field) {
	lc.Append(lifecycle.Hook{
		OnStop: WrapStop(log, component, fn, fields...),
	})
}
