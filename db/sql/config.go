package dbsql

import (
	"time"

	"github.com/go-mice/mice-framework/core/config"
)

type Config struct {
	Driver          string        `mapstructure:"driver" validate:"required"`
	DSN             string        `mapstructure:"dsn" validate:"required"`
	MaxOpenConns    int           `mapstructure:"max_open_conns" validate:"gte=1"`
	MaxIdleConns    int           `mapstructure:"max_idle_conns" validate:"gte=0"`
	ConnMaxLifetime time.Duration `mapstructure:"conn_max_lifetime" validate:"gt=0"`
	PingTimeout     time.Duration `mapstructure:"ping_timeout" validate:"gt=0"`
	PingOnStart     bool          `mapstructure:"ping_on_start"`
}

func defaultProperties() map[string]any {
	return map[string]any{
		"driver":            "pgx",
		"max_open_conns":    25,
		"max_idle_conns":    5,
		"conn_max_lifetime": "30m",
		"ping_timeout":      "5s",
		"ping_on_start":     false,
	}
}

func NewConfig(loader *config.Loader) (*Config, error) {
	return config.ResolveTyped[Config](loader, "db.sql", defaultProperties())
}

func (Config) DefaultProperties() map[string]any {
	return defaultProperties()
}
