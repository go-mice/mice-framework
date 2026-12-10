package task

import (
	"context"

	"go.uber.org/zap"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/config"
	"github.com/go-mice/mice-framework/core/module/lifecycle"
)

type GreetingConfig struct {
	Message string `mapstructure:"message" validate:"required"`
}

func runTask(lc lifecycle.Lifecycle, shutdowner lifecycle.Shutdowner, cfg *config.AppConfig, greeting GreetingConfig, log *zap.Logger) {
	taskLog := log.Named("core-task").WithOptions(zap.WithCaller(false))

	lc.Append(lifecycle.Hook{
		OnStart: func(context.Context) error {
			taskLog.Info("startup task executed",
				zap.String("app", cfg.Name),
				zap.String("message", greeting.Message),
			)
			go func() {
				if err := shutdowner.Shutdown(); err != nil {
					taskLog.Error("shutdown request failed", zap.Error(err))
				}
			}()
			return nil
		},
		OnStop: core.WrapStop(taskLog, "core-only/task", func(context.Context) error {
			return nil
		}),
	})
}

func Module() core.Option {
	return core.Module("startup-task",
		core.ProvideConfig[GreetingConfig]("greeting"),
		core.Invoke(runTask),
	)
}
