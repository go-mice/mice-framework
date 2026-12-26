package config

import (
	coreconfig "github.com/go-mice/mice-framework/core/config"
	restgin "github.com/go-mice/mice-framework/rest/gin"
)

type Config struct {
	App      coreconfig.AppConfig `mapstructure:"app" validate:"required"`
	Server   restgin.ServerConfig `mapstructure:"server" validate:"required"`
	Greeting *GreetingConfig      `mapstructure:"greeting"`
}

type GreetingConfig struct {
	Message string `mapstructure:"message" validate:"required"`
}
