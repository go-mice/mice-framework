package main

import (
	"github.com/go-mice/core"
	"github.com/go-mice/examples/rest-beego/internal/greeting"
	"github.com/go-mice/examples/rest-beego/internal/ping"
	restbeego "github.com/go-mice/rest/beego"
)

func main() {
	core.Run(
		restbeego.Module(),
		ping.Module(),
		greeting.Module(),
	)
}
