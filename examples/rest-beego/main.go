package main

import (
	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/examples/rest-beego/internal/greeting"
	"github.com/go-mice/mice-framework/examples/rest-beego/internal/ping"
	restbeego "github.com/go-mice/mice-framework/rest/beego"
)

func main() {
	core.Run(
		restbeego.Module(),
		ping.Module(),
		greeting.Module(),
	)
}
