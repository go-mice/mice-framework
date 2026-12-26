package config_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-mice/mice-framework/core/config"
	"github.com/go-mice/mice-framework/core/module/propertysource"
)

type stubPropertySource struct {
	name     string
	priority int
	props    map[string]any
	err      error
}

type contextPropertySource struct {
	name string
	seen *context.Context
}

type rootFeatureConfig struct {
	Enabled bool   `mapstructure:"enabled"`
	Message string `mapstructure:"message" validate:"required"`
}

func (rootFeatureConfig) DefaultProperties() map[string]any {
	return map[string]any{
		"enabled": true,
		"message": "default message",
	}
}

type rootApplicationConfig struct {
	App     config.AppConfig  `mapstructure:"app"`
	Feature rootFeatureConfig `mapstructure:"feature"`
}

func TestRootConfigProvidesCanonicalSectionReferences(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(
		filepath.Join(dir, "application.yaml"),
		[]byte("app:\n  name: root-test\nfeature:\n  message: configured\n"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	loader, err := config.NewLoader(context.Background(), config.Options{ConfigDir: dir}, nil)
	if err != nil {
		t.Fatal(err)
	}
	root, err := config.BindRootTyped[rootApplicationConfig](loader)
	if err != nil {
		t.Fatal(err)
	}
	app, err := config.ResolveTyped[config.AppConfig](loader, "app")
	if err != nil {
		t.Fatal(err)
	}
	feature, err := config.ResolveTyped[rootFeatureConfig](loader, "feature")
	if err != nil {
		t.Fatal(err)
	}
	if app != &root.App || feature != &root.Feature {
		t.Fatal("resolved sections must reference the canonical root")
	}
	feature.Message = "mutated"
	if root.Feature.Message != "mutated" || !root.Feature.Enabled {
		t.Fatalf("unexpected root state: %+v", root.Feature)
	}
	if root.App.Env != "local" || root.App.Log.Level != "info" {
		t.Fatalf("nested framework defaults were not applied: %+v", root.App)
	}
}

func (s *contextPropertySource) Name() string { return s.name }
func (s *contextPropertySource) Load(ctx context.Context) (map[string]any, error) {
	*s.seen = ctx
	return nil, nil
}

func (s *stubPropertySource) Name() string  { return s.name }
func (s *stubPropertySource) Priority() int { return s.priority }
func (s *stubPropertySource) Load(_ context.Context) (map[string]any, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.props, nil
}

type serviceSettings struct {
	DefaultOnly     string        `mapstructure:"default_only" validate:"required"`
	BaseOnly        string        `mapstructure:"base_only" validate:"required"`
	ProfileOverride string        `mapstructure:"profile_override" validate:"required"`
	EnvOverride     string        `mapstructure:"env_override" validate:"required"`
	EnvOnly         string        `mapstructure:"env_only" validate:"required"`
	SourceOverride  string        `mapstructure:"source_override" validate:"required"`
	NestedOverride  string        `mapstructure:"nested_override" validate:"required"`
	Timeout         time.Duration `mapstructure:"timeout" validate:"gt=0"`
	Port            int           `mapstructure:"port" validate:"gte=1,lte=65535"`
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestLookupEnvOnlyOverridesProfileLookup(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "application-test.yaml"), "service:\n  value: profile\n")
	t.Setenv("SERVICE_VALUE", "process")
	loader, err := config.NewLoader(context.Background(), config.Options{
		ConfigDir: dir,
		LookupEnv: func(key string) (string, bool) {
			if key == "APP_PROFILE" {
				return "test", true
			}

			return "injected", true
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if loader.Profile() != "test" || loader.GetString("service.value") != "process" {
		t.Fatalf("profile=%q value=%q", loader.Profile(), loader.GetString("service.value"))
	}
}

func TestAppBlacklistYAML(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "application.yaml"), `
app:
  log:
    blacklist:
      - id: token
      - id: password
        strict: true
`)
	loader, err := config.NewLoader(context.Background(), config.Options{ConfigDir: dir}, nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.NewAppConfig(loader)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Log.Blacklist) != 2 || cfg.Log.Blacklist[0].ID != "token" || cfg.Log.Blacklist[0].Strict || cfg.Log.Blacklist[1].ID != "password" || !cfg.Log.Blacklist[1].Strict {
		t.Fatalf("unexpected blacklist: %+v", cfg.Log.Blacklist)
	}
}

func TestLoaderReportsStatErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "not-a-directory")
	writeFile(t, path, "file")
	_, err := config.NewLoader(context.Background(), config.Options{ConfigDir: path}, nil)
	if err == nil || !strings.Contains(err.Error(), "stat") {
		t.Fatalf("expected stat error, got %v", err)
	}
}

func TestLoaderRejectsDuplicateSourceOrder(t *testing.T) {
	sources := []propertysource.PropertySource{
		&stubPropertySource{name: "same", priority: 1},
		&stubPropertySource{name: "same", priority: 1},
	}
	_, err := config.NewLoader(context.Background(), config.Options{ConfigDir: t.TempDir()}, sources)
	if err == nil || !strings.Contains(err.Error(), `duplicate property source "same"`) {
		t.Fatalf("expected duplicate source error, got %v", err)
	}
}

func TestPropertySourceOrderAndNestedMaps(t *testing.T) {
	sources := []propertysource.PropertySource{
		&stubPropertySource{name: "z", props: map[string]any{"settings": map[any]any{"nested": map[string]any{"value": "last"}}}},
		nil,
		&stubPropertySource{name: "a", props: map[string]any{"settings.nested.value": "first"}},
	}
	loader, err := config.NewLoader(context.Background(), config.Options{ConfigDir: t.TempDir()}, sources)
	if err != nil {
		t.Fatal(err)
	}
	type nested struct {
		Nested struct {
			Value string `mapstructure:"value"`
		} `mapstructure:"nested"`
	}
	got, err := config.BindTyped[nested](loader, "settings")
	if err != nil {
		t.Fatal(err)
	}
	if got.Nested.Value != "last" || strings.Join(loader.PropertySources(), ",") != "a,z" {
		t.Fatalf("value=%q sources=%v", got.Nested.Value, loader.PropertySources())
	}
}

func TestPropertySourcesShareTimeoutContext(t *testing.T) {
	var first, second context.Context
	_, err := config.NewLoader(context.Background(), config.Options{ConfigDir: t.TempDir(), LoadTimeout: time.Minute}, []propertysource.PropertySource{
		&contextPropertySource{name: "a", seen: &first},
		&contextPropertySource{name: "b", seen: &second},
	})
	if err != nil {
		t.Fatal(err)
	}
	if first == nil || first != second {
		t.Fatal("property sources should receive the same load context")
	}
	if _, ok := first.Deadline(); !ok {
		t.Fatal("expected a load timeout")
	}
	if !errors.Is(first.Err(), context.Canceled) {
		t.Fatalf("load context was not canceled: %v", first.Err())
	}
}

func TestProfileLookupIgnoresMissingValue(t *testing.T) {
	loader, err := config.NewLoader(context.Background(), config.Options{
		ConfigDir: t.TempDir(),
		LookupEnv: func(string) (string, bool) { return "ignored", false },
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if loader.Profile() != "" {
		t.Fatalf("unexpected profile %q", loader.Profile())
	}
}

func TestProfileYMLAndEnvOnlyNestedFields(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "application.yml"), "feature:\n  value: base\n")
	writeFile(t, filepath.Join(dir, "application-test.yml"), "feature:\n  value: profile\n")
	t.Setenv("MICE_FEATURE_NESTED_VALUE", "from-env")
	type Embedded struct {
		Value string `mapstructure:"value"`
	}
	type feature struct {
		Embedded `mapstructure:",squash"`
		Nested   *struct {
			Value string `mapstructure:"value"`
		} `mapstructure:"nested"`
	}
	loader, err := config.NewLoader(context.Background(), config.Options{ConfigDir: dir, Profile: "test", EnvPrefix: "MICE"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := config.BindTyped[feature](loader, "feature")
	if err != nil {
		t.Fatal(err)
	}
	if got.Nested == nil || got.Nested.Value != "from-env" || got.Value != "profile" {
		t.Fatalf("unexpected feature: %+v", got)
	}
}

func TestLoaderHierarchyStrictPrecedence(t *testing.T) {
	cfgDir := t.TempDir()

	writeFile(t, filepath.Join(cfgDir, "application.yaml"), `
app:
  name: base-app
  env: dev
  log:
    level: info
    format: console

service:
  base_only: from-base-yaml
  profile_override: from-base-yaml
  env_override: from-base-yaml
  source_override: from-base-yaml
  nested_override: from-base-yaml
  timeout: 5s
  port: 8080
`)

	writeFile(t, filepath.Join(cfgDir, "application-prod.yaml"), `
app:
  env: prod
  log:
    level: warn
    format: json

service:
  profile_override: from-prod-yaml
  env_override: from-prod-yaml
  source_override: from-prod-yaml
  nested_override: from-prod-yaml
  timeout: 12s
`)

	// Layer 1b trigger via APP_PROFILE and Layer 2 overrides via ENV.
	t.Setenv("APP_PROFILE", "prod")
	t.Setenv("SERVICE_ENV_OVERRIDE", "from-env")
	t.Setenv("SERVICE_ENV_ONLY", "only-in-env")
	t.Setenv("SERVICE_SOURCE_OVERRIDE", "from-env-should-be-overridden")
	t.Setenv("SERVICE_NESTED_OVERRIDE", "from-env-nested-should-be-overridden")
	t.Setenv("SERVICE_PORT", "9090")

	// Layer 3 overrides via pluggable PropertySources (testing both flat and nested maps + priority).
	lowSource := &stubPropertySource{
		name:     "low-priority-source",
		priority: 1,
		props: map[string]any{
			"service.source_override": "from-low-source",
			"service": map[string]any{
				"nested_override": "from-nested-source",
			},
		},
	}
	highSource := &stubPropertySource{
		name:     "high-priority-source",
		priority: 10,
		props: map[string]any{
			"service.source_override": "from-high-source",
		},
	}

	loader, err := config.NewLoader(
		context.Background(),
		config.Options{ConfigDir: cfgDir},
		[]propertysource.PropertySource{highSource, lowSource}, // intentionally unsorted
	)
	if err != nil {
		t.Fatalf("NewLoader failed: %v", err)
	}

	if got := loader.Profile(); got != "prod" {
		t.Fatalf("expected active profile %q, got %q", "prod", got)
	}

	appCfg, err := config.NewAppConfig(loader)
	if err != nil {
		t.Fatalf("NewAppConfig failed: %v", err)
	}
	if appCfg.Name != "base-app" || appCfg.Env != "prod" || appCfg.Log.Level != "warn" || appCfg.Log.Format != "json" {
		t.Fatalf("unexpected AppConfig: %+v", appCfg)
	}

	svcCfg, err := config.BindTyped[serviceSettings](loader, "service", map[string]any{
		"default_only":     "from-default",
		"base_only":        "from-default",
		"profile_override": "from-default",
	})
	if err != nil {
		t.Fatalf("BindTyped failed: %v", err)
	}

	checks := []struct {
		field string
		got   any
		want  any
	}{
		{"DefaultOnly", svcCfg.DefaultOnly, "from-default"},
		{"BaseOnly", svcCfg.BaseOnly, "from-base-yaml"},
		{"ProfileOverride", svcCfg.ProfileOverride, "from-prod-yaml"},
		{"EnvOverride", svcCfg.EnvOverride, "from-env"},
		{"EnvOnly", svcCfg.EnvOnly, "only-in-env"},
		{"SourceOverride", svcCfg.SourceOverride, "from-high-source"},
		{"NestedOverride", svcCfg.NestedOverride, "from-nested-source"},
		{"Timeout", svcCfg.Timeout, 12 * time.Second},
		{"Port", svcCfg.Port, 9090},
	}
	for _, tc := range checks {
		if tc.got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.field, tc.got, tc.want)
		}
	}
}

func TestLoaderFailFastValidation(t *testing.T) {
	t.Run("invalid app log level fails fast", func(t *testing.T) {
		cfgDir := t.TempDir()
		writeFile(t, filepath.Join(cfgDir, "application.yaml"), `
app:
  name: broken-app
  log:
    level: verbose
    format: json
`)
		loader, err := config.NewLoader(context.Background(), config.Options{ConfigDir: cfgDir}, nil)
		if err != nil {
			t.Fatalf("NewLoader failed unexpectedly: %v", err)
		}

		_, err = config.NewAppConfig(loader)
		if err == nil {
			t.Fatal("expected validation error for invalid app.log.level, got nil")
		}
		if !strings.Contains(err.Error(), "app.log.level (string) must be one of") {
			t.Fatalf("expected validation error message, got: %v", err)
		}
	})

	t.Run("missing required field in custom struct fails fast", func(t *testing.T) {
		type dbConfig struct {
			DSN  string `mapstructure:"dsn" validate:"required"`
			Pool int    `mapstructure:"pool" validate:"gte=1,lte=100"`
		}

		cfgDir := t.TempDir()
		writeFile(t, filepath.Join(cfgDir, "application.yaml"), `
database:
  pool: 500
`)
		loader, err := config.NewLoader(context.Background(), config.Options{ConfigDir: cfgDir}, nil)
		if err != nil {
			t.Fatalf("NewLoader failed unexpectedly: %v", err)
		}

		_, err = config.BindTyped[dbConfig](loader, "database")
		if err == nil {
			t.Fatal("expected validation error for invalid dbConfig, got nil")
		}
		if !strings.Contains(err.Error(), "database.dsn (string) is required") ||
			!strings.Contains(err.Error(), "database.pool (integer) must be at most 100") {
			t.Fatalf("expected DSN and Pool validation failures, got: %v", err)
		}
	})

	t.Run("reports all validation failures together", func(t *testing.T) {
		type serviceConfig struct {
			Host string `mapstructure:"host" validate:"required"`
			Port int    `mapstructure:"port" validate:"gte=1,lte=65535"`
		}
		type rootConfig struct {
			One serviceConfig `mapstructure:"one" validate:"required"`
			Two serviceConfig `mapstructure:"two" validate:"required"`
		}

		cfgDir := t.TempDir()
		writeFile(t, filepath.Join(cfgDir, "application.yaml"), "one:\n  port: 70000\ntwo:\n  port: -1\n")
		loader, err := config.NewLoader(context.Background(), config.Options{ConfigDir: cfgDir}, nil)
		if err != nil {
			t.Fatalf("NewLoader failed unexpectedly: %v", err)
		}

		_, err = config.BindRootTyped[rootConfig](loader)
		if err == nil {
			t.Fatal("expected validation errors")
		}
		for _, want := range []string{
			"one.host (string) is required",
			"one.port (integer) must be at most 65535",
			"two.host (string) is required",
			"two.port (integer) must be at least 1",
		} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q does not contain %q", err, want)
			}
		}
	})

	t.Run("property source load failure fails fast", func(t *testing.T) {
		failingSrc := &stubPropertySource{
			name: "broken-remote-store",
			err:  errors.New("connection refused"),
		}
		_, err := config.NewLoader(
			context.Background(),
			config.Options{ConfigDir: t.TempDir()},
			[]propertysource.PropertySource{failingSrc},
		)
		if err == nil {
			t.Fatal("expected error from failing PropertySource, got nil")
		}
		if !strings.Contains(err.Error(), "broken-remote-store") {
			t.Fatalf("expected source name in error, got: %v", err)
		}
	})

	t.Run("malformed YAML fails fast", func(t *testing.T) {
		cfgDir := t.TempDir()
		writeFile(t, filepath.Join(cfgDir, "application.yaml"), "app:\n  name: [unterminated\n")

		_, err := config.NewLoader(context.Background(), config.Options{ConfigDir: cfgDir}, nil)
		if err == nil {
			t.Fatal("expected error for malformed YAML, got nil")
		}
	})
}
