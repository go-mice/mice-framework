package dbgorm

import (
	"gorm.io/gorm"

	"github.com/go-mice/core"
)

func Module() core.Option {
	return core.Module(
		"db-gorm",
		core.Provide(
			NewConfig,
			NewDB,
		),
		core.AsHealthChecker(NewHealthChecker),
		core.Invoke(func(*gorm.DB) {}),
	)
}
