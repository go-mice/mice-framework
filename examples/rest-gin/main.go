package main

import (
	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/examples/rest-gin/internal/echo"
	"github.com/go-mice/mice-framework/examples/rest-gin/internal/ping"
	restgin "github.com/go-mice/mice-framework/rest/gin"
)

func main() {
	core.Run(
		restgin.Module(),
		ping.Module(),
		echo.Module(),
	)
}
