package loader

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/spf13/viper"

	"github.com/go-mice/mice-framework/core/module/propertysource"
)

type Options struct {
	ConfigDir         string
	ConfigDirExplicit bool
	BaseFileName      string
	Profile           string
	EnvPrefix         string
	LoadTimeout       time.Duration
	LookupEnv         func(string) (string, bool)
}

type Result struct {
	Viper   *viper.Viper
	Profile string
	Sources []string
}

func New(ctx context.Context, opts Options, sources []propertysource.PropertySource) (Result, error) {
	dir, err := configDir(opts.ConfigDir, opts.BaseFileName, opts.ConfigDirExplicit)
	if err != nil {
		return Result{}, err
	}
	profile := resolveProfile(opts.Profile, opts.LookupEnv)
	v := newViper(opts.EnvPrefix)
	if err := loadYAML(v, dir, opts.BaseFileName, profile); err != nil {
		return Result{}, err
	}
	if err := bindYAMLEnv(v); err != nil {
		return Result{}, err
	}
	applied, err := loadPropertySources(ctx, v, opts.LoadTimeout, sources)
	if err != nil {
		return Result{}, err
	}
	return Result{Viper: v, Profile: profile, Sources: applied}, nil
}

func resolveProfile(profile string, lookupEnv func(string) (string, bool)) string {
	if profile = strings.TrimSpace(profile); profile != "" {
		return profile
	}
	if lookupEnv == nil {
		lookupEnv = os.LookupEnv
	}
	if value, ok := lookupEnv("APP_PROFILE"); ok {
		return strings.TrimSpace(value)
	}
	return ""
}
