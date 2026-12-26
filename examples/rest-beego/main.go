package main

import (
	"github.com/go-mice/mice-framework/core"
	appconfig "github.com/go-mice/mice-framework/examples/rest-beego/internal/config"
	"github.com/go-mice/mice-framework/examples/rest-beego/internal/greeting"
	"github.com/go-mice/mice-framework/examples/rest-beego/internal/ping"
	restbeego "github.com/go-mice/mice-framework/rest/beego"
)

func main() {
	core.Run(
		core.ProvideRootConfig[appconfig.Config](),
		restbeego.Module(),
		ping.Module(),
		greeting.Module(),
	)
}
