package config

import (
	"context"
	"fmt"

	"go.uber.org/fx"

	"github.com/go-mice/mice-framework/core/module/propertysource"
)

// LoaderParams gathers optional config.Options and all registered PropertySources from Fx.
type LoaderParams struct {
	fx.In

	Options          *Options                        `optional:"true"`
	Sources          []propertysource.PropertySource `group:"property_sources"`
	Root             *RootBinding
	RequiredSections []RequiredSection `group:"required_config_sections"`
}

// NewFxLoader constructs a *Loader inside an Uber Fx container.
func NewFxLoader(params LoaderParams) (*Loader, error) {
	var opts Options
	if params.Options != nil {
		opts = *params.Options
	}
	loader, err := NewLoader(context.Background(), opts, params.Sources)
	if err != nil {
		return nil, err
	}
	_, bindErr := params.Root.bind(loader)
	requirementsErr := loader.ValidateRequiredSections(params.RequiredSections)
	if err := combineErrors(bindErr, requirementsErr); err != nil {
		return nil, fmt.Errorf("config: bind root %s: %w", params.Root.typ, err)
	}
	return loader, nil
}

// NewAppConfig binds and validates the core "app" configuration section fail-fast.
func NewAppConfig(loader *Loader) (*AppConfig, error) {
	return ResolveTyped[AppConfig](loader, "app", defaultAppProperties())
}
