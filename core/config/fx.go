package config

import (
	"context"

	"go.uber.org/fx"

	"github.com/go-mice/mice-framework/core/module/propertysource"
)

// LoaderParams gathers optional config.Options and all registered PropertySources from Fx.
type LoaderParams struct {
	fx.In

	Options *Options                        `optional:"true"`
	Sources []propertysource.PropertySource `group:"property_sources"`
}

// NewFxLoader constructs a *Loader inside an Uber Fx container.
func NewFxLoader(params LoaderParams) (*Loader, error) {
	var opts Options
	if params.Options != nil {
		opts = *params.Options
	}
	return NewLoader(context.Background(), opts, params.Sources)
}

// NewAppConfig binds and validates the core "app" configuration section fail-fast.
func NewAppConfig(loader *Loader) (*AppConfig, error) {
	cfg, err := BindTyped[AppConfig](loader, "app", defaultAppProperties())
	if err != nil {
		return nil, err
	}
	return &cfg, nil
}
