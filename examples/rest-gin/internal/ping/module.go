package ping

import (
	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/module/logger"
	appconfig "github.com/go-mice/mice-framework/examples/rest-gin/internal/config"
)

func Module() core.Option {
	return core.Module("ping",
		core.ProvideConfig[appconfig.GreetingConfig]("greeting"),
		core.Provide(newConfiguredService),
		core.AsHTTPHandler(NewPingHandler),
	)
}

func newConfiguredService(cfg *appconfig.Config, _ *appconfig.GreetingConfig, log logger.Logger) (*Service, error) {
	return NewService(cfg, log)
}
