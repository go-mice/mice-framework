package restgin

import "github.com/go-mice/mice-framework/core"

func Module() core.Option {
	return core.Module(
		"rest-gin",
		core.Provide(
			NewServerConfig,
			newEngine,
			NewServer,
		),
		core.Invoke(func(*Server) {}),
	)
}
