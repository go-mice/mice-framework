package main

import (
	"github.com/go-mice/core"
	"github.com/go-mice/examples/rest-gin/internal/echo"
	"github.com/go-mice/examples/rest-gin/internal/ping"
	"github.com/go-mice/examples/rest-gin/internal/runtime"
	restgin "github.com/go-mice/rest/gin"
)

func main() {
	core.Run(
		restgin.Module(),
		runtime.Module(),
		ping.Module(),
		echo.Module(),
	)
}
