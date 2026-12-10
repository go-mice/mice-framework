package echo

import "github.com/go-mice/core"

func Module() core.Option {
	return core.Module("echo", core.AsHTTPHandler(NewEchoHandler))
}
