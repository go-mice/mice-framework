package restbeego

import "github.com/go-mice/mice-framework/core"

func Module() core.Option {
	return core.Module(
		"rest-beego",
		core.Provide(
			NewServerConfig,
			newEngine,
			NewServer,
		),
		core.Invoke(func(*Server) {}),
	)
}
