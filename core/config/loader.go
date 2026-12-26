package config

import (
	"context"
	"reflect"
	"strings"
	"sync"

	"github.com/go-playground/validator/v10"
	"github.com/spf13/viper"

	"github.com/go-mice/mice-framework/core/config/internal/loader"
	"github.com/go-mice/mice-framework/core/module/propertysource"
)

// Loader resolves configuration with strict hierarchical precedence (lowest to highest):
//  1. Built-in defaults
//  2. configs/application.yaml
//  3. configs/application-{profile}.yaml (when APP_PROFILE or Options.Profile is set)
//  4. Environment variables (mapping "_" to YAML hierarchy via Viper)
//  5. Pluggable propertysource.PropertySource implementations (highest precedence)
type Loader struct {
	mu       sync.Mutex
	v        *viper.Viper
	validate *validator.Validate
	profile  string
	sources  []string
	root     any
}

// RootBinding describes the application-owned configuration tree that should
// be loaded before framework configuration providers are constructed.
type RootBinding struct {
	typ  string
	bind func(*Loader) (any, error)
}

type RequiredSection struct {
	Prefix string
	Type   reflect.Type
}

// NewLoader builds a new configuration Loader applying the strict hierarchy:
// YAML -> profile YAML -> ENV -> PropertySource.
func NewLoader(ctx context.Context, opts Options, sources []propertysource.PropertySource) (*Loader, error) {
	explicitDir := opts.ConfigDir != ""
	opts = opts.withDefaults()
	result, err := loader.New(ctx, loader.Options{
		ConfigDir:         opts.ConfigDir,
		ConfigDirExplicit: explicitDir,
		BaseFileName:      opts.BaseFileName,
		Profile:           opts.Profile,
		EnvPrefix:         opts.EnvPrefix,
		LoadTimeout:       opts.LoadTimeout,
		LookupEnv:         opts.LookupEnv,
	}, sources)
	if err != nil {
		return nil, err
	}

	return &Loader{
		v:        result.Viper,
		validate: validator.New(validator.WithRequiredStructEnabled()),
		profile:  result.Profile,
		sources:  result.Sources,
	}, nil
}

// NewRootBinding creates an eager root configuration registration.
func NewRootBinding[T any](defaults ...map[string]any) *RootBinding {
	return &RootBinding{
		typ: reflect.TypeOf((*T)(nil)).Elem().String(),
		bind: func(loader *Loader) (any, error) {
			return BindRootTyped[T](loader, defaults...)
		},
	}
}

// Profile returns the active configuration profile (empty if none is active).
func (l *Loader) Profile() string {
	return l.profile
}

// PropertySources returns the names of external property sources loaded, in application order.
func (l *Loader) PropertySources() []string {
	out := make([]string, len(l.sources))
	copy(out, l.sources)
	return out
}

// Get returns the raw resolved value for a dot-delimited key using the full hierarchy.
func (l *Loader) Get(key string) any {
	l.mu.Lock()
	defer l.mu.Unlock()
	_ = l.v.BindEnv(strings.ToLower(key))
	return l.v.Get(strings.ToLower(key))
}

// GetString returns the resolved string value for a dot-delimited key.
func (l *Loader) GetString(key string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	_ = l.v.BindEnv(strings.ToLower(key))
	return l.v.GetString(strings.ToLower(key))
}
