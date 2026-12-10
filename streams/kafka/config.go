package streamskafka

import (
	"time"

	"github.com/go-mice/mice-framework/core/config"
)

type Config struct {
	Brokers         []string      `mapstructure:"brokers" validate:"required,min=1,dive,required"`
	GroupID         string        `mapstructure:"group_id" validate:"omitempty"`
	ClientID        string        `mapstructure:"client_id" validate:"required"`
	DialTimeout     time.Duration `mapstructure:"dial_timeout" validate:"gt=0"`
	ShutdownTimeout time.Duration `mapstructure:"shutdown_timeout" validate:"gt=0"`
}

func defaultProperties() map[string]any {
	return map[string]any{
		"client_id":        "go-mice-kafka",
		"dial_timeout":     "5s",
		"shutdown_timeout": "10s",
	}
}

func NewConfig(loader *config.Loader) (*Config, error) {
	cfg, err := config.BindTyped[Config](loader, "streams.kafka", defaultProperties())
	if err != nil {
		return nil, err
	}
	return &cfg, nil
}
