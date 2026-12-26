package streamskinesis

import (
	"time"

	"github.com/go-mice/mice-framework/core/config"
)

type Config struct {
	Region          string        `mapstructure:"region" validate:"required"`
	StreamName      string        `mapstructure:"stream_name" validate:"required"`
	Endpoint        string        `mapstructure:"endpoint" validate:"omitempty"`
	PollInterval    time.Duration `mapstructure:"poll_interval" validate:"gt=0"`
	ShutdownTimeout time.Duration `mapstructure:"shutdown_timeout" validate:"gt=0"`
}

func defaultProperties() map[string]any {
	return map[string]any{
		"poll_interval":    "1s",
		"shutdown_timeout": "10s",
	}
}

func NewConfig(loader *config.Loader) (*Config, error) {
	return config.ResolveTyped[Config](loader, "streams.kinesis", defaultProperties())
}

func (Config) DefaultProperties() map[string]any {
	return defaultProperties()
}
