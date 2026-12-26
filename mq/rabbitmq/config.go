package mqrabbitmq

import (
	"time"

	"github.com/go-mice/mice-framework/core/config"
)

type Config struct {
	URL             string        `mapstructure:"url" validate:"required"`
	Exchange        string        `mapstructure:"exchange" validate:"omitempty"`
	PrefetchCount   int           `mapstructure:"prefetch_count" validate:"gte=1"`
	RequeueOnError  bool          `mapstructure:"requeue_on_error"`
	DialTimeout     time.Duration `mapstructure:"dial_timeout" validate:"gt=0"`
	ShutdownTimeout time.Duration `mapstructure:"shutdown_timeout" validate:"gt=0"`
}

func defaultProperties() map[string]any {
	return map[string]any{
		"exchange":         "",
		"prefetch_count":   10,
		"requeue_on_error": false,
		"dial_timeout":     "5s",
		"shutdown_timeout": "10s",
	}
}

func NewConfig(loader *config.Loader) (*Config, error) {
	return config.ResolveTyped[Config](loader, "mq.rabbitmq", defaultProperties())
}

func (Config) DefaultProperties() map[string]any {
	return defaultProperties()
}
