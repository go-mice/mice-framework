package restgin_test

import (
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/module/http/server/contracttest"
	restgin "github.com/go-mice/mice-framework/rest/gin"
)

func TestHTTPContract(t *testing.T) {
	contracttest.Run(t, core.Options(
		core.ProvideRootConfig[testRootConfig](),
		restgin.Module(),
		core.Provide(func(engine *gin.Engine) http.Handler { return engine }),
	))
}

func TestAddressInUse(t *testing.T) {
	contracttest.RunAddressInUse(t,
		core.Options(
			core.ProvideRootConfig[testRootConfig](),
			restgin.Module(),
		),
	)
}
