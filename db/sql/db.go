package dbsql

import (
	"context"
	stdsql "database/sql"
	"fmt"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/module/lifecycle"
	"github.com/go-mice/mice-framework/core/module/logger"
)

func NewDB(lc lifecycle.Lifecycle, cfg *Config, log logger.Logger) (*stdsql.DB, error) {
	db, err := stdsql.Open(cfg.Driver, cfg.DSN)
	if err != nil {
		return nil, fmt.Errorf("db/sql: open %q: %w", cfg.Driver, err)
	}

	db.SetMaxOpenConns(cfg.MaxOpenConns)
	db.SetMaxIdleConns(cfg.MaxIdleConns)
	db.SetConnMaxLifetime(cfg.ConnMaxLifetime)

	poolLog := log.Named("db-pool").WithoutCaller()
	poolLog.Info(context.Background(), "sql connection pool configured",
		logger.String("driver", cfg.Driver),
		logger.Int("max_open_conns", cfg.MaxOpenConns),
		logger.Int("max_idle_conns", cfg.MaxIdleConns),
		logger.Duration("conn_max_lifetime", cfg.ConnMaxLifetime),
	)

	lc.Append(lifecycle.Hook{
		OnStart: func(ctx context.Context) error {
			if !cfg.PingOnStart {
				return nil
			}
			pingCtx, cancel := context.WithTimeout(ctx, cfg.PingTimeout)
			defer cancel()
			if err := db.PingContext(pingCtx); err != nil {
				return fmt.Errorf("db/sql: initial ping failed: %w", err)
			}
			poolLog.Info(ctx, "sql connection verified", logger.String("driver", cfg.Driver))
			return nil
		},
		OnStop: core.WrapStop(poolLog, "db-sql/db-pool", func(context.Context) error {
			return db.Close()
		}, logger.String("driver", cfg.Driver)),
	})

	return db, nil
}
