package main

import (
	"github.com/go-mice/mice-framework/core"
	appconfig "github.com/go-mice/mice-framework/examples/core-only/internal/config"
	"github.com/go-mice/mice-framework/examples/core-only/internal/task"
)

func main() {
	core.Run(
		core.ProvideRootConfig[appconfig.Config](),
		task.Module(),
	)
}
