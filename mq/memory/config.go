package mqmemory

import (
	"time"

	"github.com/go-mice/mice-framework/core/config"
)

type Config struct {
	BufferSize      int           `mapstructure:"buffer_size" validate:"gte=1"`
	Workers         int           `mapstructure:"workers" validate:"gte=1"`
	ShutdownTimeout time.Duration `mapstructure:"shutdown_timeout" validate:"gt=0"`
}

func defaultProperties() map[string]any {
	return map[string]any{
		"buffer_size":      256,
		"workers":          2,
		"shutdown_timeout": "5s",
	}
}

func NewConfig(loader *config.Loader) (*Config, error) {
	cfg, err := config.BindTyped[Config](loader, "mq.memory", defaultProperties())
	if err != nil {
		return nil, err
	}
	return &cfg, nil
}
