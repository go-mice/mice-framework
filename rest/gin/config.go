package restgin

import (
	"net"
	"strconv"
	"time"

	"github.com/go-mice/mice-framework/core/config"
)

type ServerConfig struct {
	Host            string        `mapstructure:"host" validate:"required"`
	Port            int           `mapstructure:"port" validate:"gte=0,lte=65535"`
	Mode            string        `mapstructure:"mode" validate:"required,oneof=debug release test"`
	ReadTimeout     time.Duration `mapstructure:"read_timeout" validate:"gt=0"`
	WriteTimeout    time.Duration `mapstructure:"write_timeout" validate:"gt=0"`
	IdleTimeout     time.Duration `mapstructure:"idle_timeout" validate:"gt=0"`
	ShutdownTimeout time.Duration `mapstructure:"shutdown_timeout" validate:"gt=0"`
	// IncludeAppName adds the app.name segment to auto-registered routes:
	// true  -> /api/{version}/{app}/{path} (default)
	// false -> /api/{version}/{path}
	IncludeAppName bool     `mapstructure:"include_app_name"`
	BasePath       string   `mapstructure:"base_path"`
	TrustedProxies []string `mapstructure:"trusted_proxies"`
}

func (c ServerConfig) Addr() string {
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

func defaultServerProperties() map[string]any {
	return map[string]any{
		"host":             "0.0.0.0",
		"port":             8080,
		"mode":             "release",
		"read_timeout":     "10s",
		"write_timeout":    "15s",
		"idle_timeout":     "60s",
		"shutdown_timeout": "10s",
		"include_app_name": true,
		"base_path":        "/api",
	}
}

func NewServerConfig(loader *config.Loader) (*ServerConfig, error) {
	return config.ResolveTyped[ServerConfig](loader, "server", defaultServerProperties())
}

func (ServerConfig) DefaultProperties() map[string]any {
	return defaultServerProperties()
}
