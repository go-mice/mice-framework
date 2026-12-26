package dbgorm

import (
	"context"
	"fmt"
	"strings"

	"github.com/glebarez/sqlite"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/module/lifecycle"
	"github.com/go-mice/mice-framework/core/module/logger"
)

func NewDB(lc lifecycle.Lifecycle, cfg *Config, log logger.Logger) (*gorm.DB, error) {
	dialector, err := resolveDialector(cfg)
	if err != nil {
		return nil, err
	}

	db, err := gorm.Open(dialector, &gorm.Config{
		Logger: gormlogger.Default.LogMode(parseLogLevel(cfg.LogLevel)),
	})
	if err != nil {
		return nil, fmt.Errorf("db/gorm: open %q: %w", cfg.Driver, err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("db/gorm: unwrap sql.DB: %w", err)
	}

	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetConnMaxLifetime(cfg.ConnMaxLifetime)

	poolLog := log.Named("db-pool").WithoutCaller()
	poolLog.Info(context.Background(), "gorm connection pool configured",
		logger.String("driver", cfg.Driver),
		logger.String("log_level", cfg.LogLevel),
		logger.Int("max_open_conns", cfg.MaxOpenConns),
		logger.Int("max_idle_conns", cfg.MaxIdleConns),
	)

	core.RegisterShutdown(lc, poolLog, "db-gorm/db-pool", func(context.Context) error {
		return sqlDB.Close()
	}, logger.String("driver", cfg.Driver))

	return db, nil
}

func resolveDialector(cfg *Config) (gorm.Dialector, error) {
	switch strings.ToLower(strings.TrimSpace(cfg.Driver)) {
	case "postgres":
		return postgres.Open(cfg.DSN), nil
	case "sqlite":
		return sqlite.Open(cfg.DSN), nil
	default:
		return nil, fmt.Errorf("db/gorm: unsupported driver %q", cfg.Driver)
	}
}

func parseLogLevel(level string) gormlogger.LogLevel {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "silent":
		return gormlogger.Silent
	case "error":
		return gormlogger.Error
	case "info":
		return gormlogger.Info
	default:
		return gormlogger.Warn
	}
}
