package dbsql

import (
	"context"
	stdsql "database/sql"
	"fmt"

	_ "github.com/jackc/pgx/v5/stdlib"
	"go.uber.org/zap"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/module/lifecycle"
)

func NewDB(lc lifecycle.Lifecycle, cfg *Config, log *zap.Logger) (*stdsql.DB, error) {
	db, err := stdsql.Open(cfg.Driver, cfg.DSN)
	if err != nil {
		return nil, fmt.Errorf("db/sql: open %q: %w", cfg.Driver, err)
	}

	db.SetMaxOpenConns(cfg.MaxOpenConns)
	db.SetMaxIdleConns(cfg.MaxIdleConns)
	db.SetConnMaxLifetime(cfg.ConnMaxLifetime)

	poolLog := log.Named("db-pool").WithOptions(zap.WithCaller(false))
	poolLog.Info("sql connection pool configured",
		zap.String("driver", cfg.Driver),
		zap.Int("max_open_conns", cfg.MaxOpenConns),
		zap.Int("max_idle_conns", cfg.MaxIdleConns),
		zap.Duration("conn_max_lifetime", cfg.ConnMaxLifetime),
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
			poolLog.Info("sql connection verified", zap.String("driver", cfg.Driver))
			return nil
		},
		OnStop: core.WrapStop(poolLog, "db-sql/db-pool", func(context.Context) error {
			return db.Close()
		}, zap.String("driver", cfg.Driver)),
	})

	return db, nil
}
