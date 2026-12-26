package config

import (
	coreconfig "github.com/go-mice/mice-framework/core/config"
	restbeego "github.com/go-mice/mice-framework/rest/beego"
)

type Config struct {
	App      coreconfig.AppConfig   `mapstructure:"app" validate:"required"`
	Server   restbeego.ServerConfig `mapstructure:"server" validate:"required"`
	Greeting GreetingConfig         `mapstructure:"greeting" validate:"required"`
}

type GreetingConfig struct {
	Message string `mapstructure:"message" validate:"required"`
}
