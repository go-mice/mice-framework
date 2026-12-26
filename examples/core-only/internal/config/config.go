package config

import coreconfig "github.com/go-mice/mice-framework/core/config"

type Config struct {
	App      coreconfig.AppConfig `mapstructure:"app" validate:"required"`
	Greeting GreetingConfig       `mapstructure:"greeting" validate:"required"`
}

type GreetingConfig struct {
	Message string `mapstructure:"message" validate:"required"`
}
