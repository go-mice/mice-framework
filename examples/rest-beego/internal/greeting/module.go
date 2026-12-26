package greeting

import "github.com/go-mice/mice-framework/core"

func Module() core.Option {
	return core.Module("greeting",
		core.Provide(NewService),
		core.AsHTTPHandler(NewGreetingHandler),
	)
}
