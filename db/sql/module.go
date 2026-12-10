package dbsql

import (
	stdsql "database/sql"

	"github.com/go-mice/mice-framework/core"
	dbcontracts "github.com/go-mice/mice-framework/core/module/db"
)

func Module() core.Option {
	return core.Module(
		"db-sql",
		core.Provide(
			NewConfig,
			NewDB,
			func(db *stdsql.DB) dbcontracts.DBHealth { return db },
		),
		core.AsHealthChecker(NewHealthChecker),
		core.Invoke(func(*stdsql.DB) {}),
	)
}
