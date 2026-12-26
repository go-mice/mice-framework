package config

import "time"

type AppConfig struct {
	Name    string         `mapstructure:"name" validate:"required"`
	Env     string         `mapstructure:"env" validate:"omitempty"`
	Version string         `mapstructure:"version" validate:"omitempty"`
	Log     LogSettings    `mapstructure:"log" validate:"required"`
	Banner  BannerSettings `mapstructure:"banner"`
	Fx      FxSettings     `mapstructure:"fx"`
}

func (AppConfig) DefaultProperties() map[string]any {
	return defaultAppProperties()
}

type LogSettings struct {
	Level     string              `mapstructure:"level" validate:"required,oneof=debug info warn error dpanic panic fatal"`
	Format    string              `mapstructure:"format" validate:"required,oneof=json console"`
	Color     *bool               `mapstructure:"color"`
	Date      LogDateSettings     `mapstructure:"date"`
	Masking   LogMaskingSettings  `mapstructure:"masking"`
	Blacklist []LogBlacklistEntry `mapstructure:"blacklist" validate:"dive"`
}

type LogMaskingSettings struct {
	Enabled *bool `mapstructure:"enabled"`
}

type LogBlacklistEntry struct {
	ID     string `mapstructure:"id" validate:"required"`
	Strict bool   `mapstructure:"strict"`
}

type LogDateSettings struct {
	Format string `mapstructure:"format"`
}

type BannerSettings struct {
	Enabled bool `mapstructure:"enabled"`
}

type FxSettings struct {
	Verbose bool `mapstructure:"verbose"`
}

type Options struct {
	ConfigDir    string
	BaseFileName string
	Profile      string
	EnvPrefix    string
	LoadTimeout  time.Duration
	// LookupEnv overrides lookup of APP_PROFILE only. Other configuration
	// environment variables are read by Viper from the process environment.
	LookupEnv func(string) (string, bool)
}

func (o Options) withDefaults() Options {
	if o.ConfigDir == "" {
		o.ConfigDir = "configs"
	}
	if o.BaseFileName == "" {
		o.BaseFileName = "application"
	}
	if o.LoadTimeout <= 0 {
		o.LoadTimeout = 10 * time.Second
	}
	return o
}

func defaultAppProperties() map[string]any {
	return map[string]any{
		"name":            "go-mice-app",
		"env":             "local",
		"version":         "0.1.0",
		"log.level":       "info",
		"log.format":      "console",
		"log.date.format": "2006-01-02T15:04:05.000Z0700",
		"banner.enabled":  true,
		"fx.verbose":      false,
	}
}
