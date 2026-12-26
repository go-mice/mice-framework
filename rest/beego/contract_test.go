package restbeego_test

import (
	"testing"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/module/http/server/contracttest"
	restbeego "github.com/go-mice/mice-framework/rest/beego"
)

func TestHTTPContract(t *testing.T) {
	contracttest.Run(t, core.Options(
		core.ProvideRootConfig[testRootConfig](),
		restbeego.Module(),
	))
}

func TestAddressInUse(t *testing.T) {
	contracttest.RunAddressInUse(t,
		core.Options(
			core.ProvideRootConfig[testRootConfig](),
			restbeego.Module(),
		),
	)
}
