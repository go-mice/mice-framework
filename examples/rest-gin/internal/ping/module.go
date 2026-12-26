package ping

import "github.com/go-mice/mice-framework/core"

func Module() core.Option {
	return core.Module("ping",
		core.Provide(NewService),
		core.AsHTTPHandler(NewPingHandler),
	)
}
