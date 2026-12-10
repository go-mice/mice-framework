package ping

import "github.com/go-mice/core"

func Module() core.Option {
	return core.Module("ping",
		core.ProvideConfig[GreetingConfig]("greeting"),
		core.Provide(NewService),
		core.AsHTTPHandler(NewPingHandler),
	)
}
