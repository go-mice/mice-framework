package task

import (
	"context"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/module/lifecycle"
	"github.com/go-mice/mice-framework/core/module/logger"
	appconfig "github.com/go-mice/mice-framework/examples/core-only/internal/config"
)

func runTask(lc lifecycle.Lifecycle, shutdowner lifecycle.Shutdowner, cfg *appconfig.Config, log logger.Logger) {
	taskLog := log.Named("core-task").WithoutCaller()

	lc.Append(lifecycle.Hook{
		OnStart: func(ctx context.Context) error {
			taskLog.Info(ctx, "startup task executed",
				logger.String("app", cfg.App.Name),
				logger.String("message", cfg.Greeting.Message),
			)
			go func() {
				if err := shutdowner.Shutdown(); err != nil {
					taskLog.Error(context.Background(), "shutdown request failed", logger.Error(err))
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
		core.Invoke(runTask),
	)
}
