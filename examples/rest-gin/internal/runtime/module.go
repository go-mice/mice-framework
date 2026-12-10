package runtime

import (
	"context"

	"github.com/go-mice/mice-framework/core"
)

type healthChecker struct{}

func (healthChecker) Name() string                { return "runtime" }
func (healthChecker) Check(context.Context) error { return nil }

func Module() core.Option {
	return core.Module("runtime-health", core.AsHealthChecker(func() *healthChecker {
		return &healthChecker{}
	}))
}
