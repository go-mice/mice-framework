package dbgorm

import (
	"time"

	"github.com/go-mice/mice-framework/core/config"
)

type Config struct {
	Driver          string        `mapstructure:"driver" validate:"required,oneof=postgres sqlite"`
	DSN             string        `mapstructure:"dsn" validate:"required"`
	LogLevel        string        `mapstructure:"log_level" validate:"required,oneof=silent error warn info"`
	MaxOpenConns    int           `mapstructure:"max_open_conns" validate:"gte=1"`
	MaxIdleConns    int           `mapstructure:"max_idle_conns" validate:"gte=0"`
	ConnMaxLifetime time.Duration `mapstructure:"conn_max_lifetime" validate:"gt=0"`
	PingTimeout     time.Duration `mapstructure:"ping_timeout" validate:"gt=0"`
}

func defaultProperties() map[string]any {
	return map[string]any{
		"driver":            "postgres",
		"log_level":         "warn",
		"max_open_conns":    25,
		"max_idle_conns":    5,
		"conn_max_lifetime": "30m",
		"ping_timeout":      "5s",
	}
}

func NewConfig(loader *config.Loader) (*Config, error) {
	return config.ResolveTyped[Config](loader, "db.gorm", defaultProperties())
}

func (Config) DefaultProperties() map[string]any {
	return defaultProperties()
}
