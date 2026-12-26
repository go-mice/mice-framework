package core_test

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/config"
	"github.com/go-mice/mice-framework/core/module/lifecycle"
	"github.com/go-mice/mice-framework/core/module/logger"
	"github.com/go-mice/mice-framework/core/module/propertysource"
	"github.com/go-mice/mice-framework/core/version"
)

func TestAddressInUseReportsRollbackFailure(t *testing.T) {
	stopErr := errors.New("cleanup failed")
	listenErr := &net.OpError{Op: "listen", Net: "tcp", Err: syscall.EADDRINUSE}
	observedLogger, logs := logger.NewObserver(logger.DebugLevel)
	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: t.TempDir()}),
		core.ProvideRootConfig[testAppRootConfig](),
		core.Decorate(func(logger.Logger) logger.Logger { return observedLogger }),
		core.Module("started", core.OnLifecycle(lifecycle.Hook{
			OnStart: func(context.Context) error { return nil },
			OnStop:  func(context.Context) error { return stopErr },
		})),
		core.Module("failed", core.OnStart(func(context.Context) error { return listenErr })),
	)
	if err := app.Err(); err != nil {
		t.Fatal(err)
	}
	err := app.Start(context.Background())
	if !errors.Is(err, syscall.EADDRINUSE) || !errors.Is(err, stopErr) {
		t.Fatalf("start error = %v, want both listen and rollback errors", err)
	}
	if logs.FilterMessage("OnStop hook failed").Len() != 1 {
		t.Fatalf("rollback failure was not logged: %+v", logs.All())
	}
}

func TestAddressInUseMessage(t *testing.T) {
	for _, tc := range []struct {
		name string
		addr net.Addr
		want string
	}{
		{"ipv6", &net.TCPAddr{IP: net.ParseIP("2001:db8::1"), Port: 4321}, "cannot start: port 4321 is already in use; stop the other service or configure a different port"},
		{"missing address", nil, "cannot start: port already in use; stop the other service or configure a different port"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			observedLogger, logs := logger.NewObserver(logger.DebugLevel)
			app := core.New(
				core.WithConfigOptions(config.Options{ConfigDir: t.TempDir()}),
				core.ProvideRootConfig[testAppRootConfig](),
				core.Decorate(func(logger.Logger) logger.Logger { return observedLogger }),
				core.OnStart(func(context.Context) error {
					return &net.OpError{Op: "listen", Net: "tcp", Addr: tc.addr, Err: syscall.EADDRINUSE}
				}),
			)
			if err := app.Err(); err != nil {
				t.Fatal(err)
			}
			if err := app.Start(context.Background()); !errors.Is(err, syscall.EADDRINUSE) {
				t.Fatalf("unexpected start error: %v", err)
			}
			entries := logs.FilterLevelExact(logger.ErrorLevel).All()
			if len(entries) != 1 || entries[0].Message != tc.want || len(entries[0].Context) != 0 {
				t.Fatalf("unexpected error logs: %+v", entries)
			}
		})
	}
}

func TestOtherStartupErrorsRemainVisible(t *testing.T) {
	want := errors.New("startup failure")
	observedLogger, logs := logger.NewObserver(logger.DebugLevel)
	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: t.TempDir()}),
		core.ProvideRootConfig[testAppRootConfig](),
		core.Decorate(func(logger.Logger) logger.Logger { return observedLogger }),
		core.OnStart(func(context.Context) error { return want }),
	)
	if err := app.Err(); err != nil {
		t.Fatal(err)
	}
	if err := app.Start(context.Background()); !errors.Is(err, want) {
		t.Fatalf("start error = %v, want %v", err, want)
	}
	if logs.FilterMessage("OnStart hook failed").Len() != 1 ||
		logs.FilterMessage("start failed").Len() != 1 ||
		logs.FilterMessage("cannot start: port already in use; stop the other service or configure a different port").Len() != 0 {
		t.Fatalf("unexpected startup logs: %+v", logs.All())
	}
}

type testConfig struct {
	Greeting string `mapstructure:"greeting" validate:"required"`
}

type testRootConfig struct {
	App    config.AppConfig `mapstructure:"app"`
	Custom testConfig       `mapstructure:"custom"`
}

type testAppRootConfig struct {
	App config.AppConfig `mapstructure:"app"`
}

type mapPropertySource struct {
	values map[string]any
}

func (m *mapPropertySource) Name() string { return "test-map-source" }
func (m *mapPropertySource) Load(_ context.Context) (map[string]any, error) {
	return m.values, nil
}

func TestCoreFxFailFastOnInvalidConfig(t *testing.T) {
	cfgDir := t.TempDir()
	yamlPath := filepath.Join(cfgDir, "application.yaml")
	if err := os.WriteFile(yamlPath, []byte("app:\n  name: demo\n  log:\n    level: invalid_level\n    format: json\n"), 0o600); err != nil {
		t.Fatalf("write yaml: %v", err)
	}

	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: cfgDir}),
		core.ProvideRootConfig[testAppRootConfig](),
	)
	if app.Err() == nil {
		t.Fatal("expected core.New to fail fast on invalid app.log.level, got nil error")
	}
}

func TestCoreFxPropertySourceAndRootConfig(t *testing.T) {
	cfgDir := t.TempDir()
	yamlPath := filepath.Join(cfgDir, "application.yaml")
	if err := os.WriteFile(yamlPath, []byte("app:\n  name: fx-demo\n  log:\n    level: info\n    format: json\ncustom:\n  greeting: from-yaml\n"), 0o600); err != nil {
		t.Fatalf("write yaml: %v", err)
	}

	t.Setenv("CUSTOM_GREETING", "from-env")

	var resolved *testRootConfig
	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: cfgDir}),
		core.AsPropertySource(func() propertysource.PropertySource {
			return &mapPropertySource{
				values: map[string]any{"custom.greeting": "from-property-source"},
			}
		}),
		core.ProvideRootConfig[testRootConfig](),
		core.Populate(&resolved),
	)
	if err := app.Err(); err != nil {
		t.Fatalf("core.New failed: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := app.Start(ctx); err != nil {
		t.Fatalf("app.Start failed: %v", err)
	}
	if err := app.Stop(ctx); err != nil {
		t.Fatalf("app.Stop failed: %v", err)
	}

	if resolved.Custom.Greeting != "from-property-source" {
		t.Fatalf("expected greeting %q, got %q", "from-property-source", resolved.Custom.Greeting)
	}
}

func TestBannerPrinting(t *testing.T) {
	cfg := &config.AppConfig{
		Name:    "hello-api",
		Env:     "dev",
		Version: "1.0.0",
		Log:     config.LogSettings{Level: "info", Format: "console"},
		Banner:  config.BannerSettings{Enabled: true},
	}

	var buf bytes.Buffer
	core.PrintBanner(&buf, cfg, "local")
	out := buf.String()
	if out == "" {
		t.Fatal("expected banner output in console mode when enabled")
	}
	if strings.Contains(out, "\t") {
		t.Fatal("banner output must not contain tabs")
	}
	for i, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		if len(line) > 120 {
			t.Fatalf("banner line %d exceeds 120 columns (%d): %q", i+1, len(line), line)
		}
	}
	if !strings.Contains(out, "go-mice") || !strings.Contains(out, "hello-api") {
		t.Fatalf("expected branding and app name in banner, got:\n%s", out)
	}

	buf.Reset()
	cfg.Banner.Enabled = false
	core.PrintBanner(&buf, cfg, "")
	if buf.Len() != 0 {
		t.Fatalf("expected no banner when disabled, got %q", buf.String())
	}

	buf.Reset()
	cfg.Banner.Enabled = true
	cfg.Log.Format = "json"
	core.PrintBanner(&buf, cfg, "")
	if buf.Len() != 0 {
		t.Fatalf("expected no banner when log format is json, got %q", buf.String())
	}
}

func TestCoreRuntimeInitializedAndShutdownOrder(t *testing.T) {
	cfgDir := t.TempDir()
	yamlPath := filepath.Join(cfgDir, "application.yaml")
	content := "app:\n  name: order-demo\n  env: staging\n  version: 2.3.4\n  banner:\n    enabled: false\n  log:\n    level: info\n    format: json\n"
	if err := os.WriteFile(yamlPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write yaml: %v", err)
	}

	observedLogger, observedLogs := logger.NewObserver(logger.InfoLevel)

	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: cfgDir, Profile: "eu"}),
		core.ProvideRootConfig[testAppRootConfig](),
		core.Decorate(func(logger.Logger) logger.Logger { return observedLogger }),
		core.AsPropertySource(func() propertysource.PropertySource {
			return &mapPropertySource{values: map[string]any{}}
		}),
		core.OnStop("worker-pool", func(context.Context) error {
			return nil
		}),
	)
	if err := app.Err(); err != nil {
		t.Fatalf("core.New failed: %v", err)
	}

	initLogs := observedLogs.FilterMessage("core runtime initialized").All()
	if len(initLogs) != 1 {
		t.Fatalf("expected 1 'core runtime initialized' log, got %d", len(initLogs))
	}
	if initLogs[0].LoggerName != "mice-core" {
		t.Errorf("expected logger name 'mice-core', got %q", initLogs[0].LoggerName)
	}
	initCtx := initLogs[0].ContextMap()
	for k, want := range map[string]string{
		"app":          "order-demo",
		"env":          "staging",
		"version":      "2.3.4",
		"log_level":    "info",
		"mice_version": version.Version,
	} {
		if initCtx[k] != want {
			t.Errorf("core runtime initialized %s = %v, want %q", k, initCtx[k], want)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := app.Start(ctx); err != nil {
		t.Fatalf("app.Start failed: %v", err)
	}
	if err := app.Stop(ctx); err != nil {
		t.Fatalf("app.Stop failed: %v", err)
	}

	shutdownLogs := observedLogs.FilterMessage("shutting down").All()
	if len(shutdownLogs) != 2 {
		t.Fatalf("expected 2 'shutting down' logs, got %d", len(shutdownLogs))
	}
	if shutdownLogs[0].ContextMap()["component"] != "worker-pool" {
		t.Errorf("expected first shutdown component 'worker-pool', got %v", shutdownLogs[0].ContextMap()["component"])
	}
	if shutdownLogs[1].ContextMap()["component"] != "core/runtime" {
		t.Errorf("expected second shutdown component 'core/runtime', got %v", shutdownLogs[1].ContextMap()["component"])
	}

	stoppedLogs := observedLogs.FilterMessage("stopped").All()
	if len(stoppedLogs) != 2 {
		t.Fatalf("expected 2 'stopped' logs, got %d", len(stoppedLogs))
	}
	if stoppedLogs[0].ContextMap()["component"] != "worker-pool" {
		t.Errorf("expected first stopped component 'worker-pool', got %v", stoppedLogs[0].ContextMap()["component"])
	}
	if stoppedLogs[1].ContextMap()["component"] != "core/runtime" {
		t.Errorf("expected second stopped component 'core/runtime', got %v", stoppedLogs[1].ContextMap()["component"])
	}
}

func TestCoreFxVerboseEmitsFxLogs(t *testing.T) {
	cfgDir := t.TempDir()
	yamlPath := filepath.Join(cfgDir, "application.yaml")
	content := "app:\n  name: fx-verbose\n  banner:\n    enabled: false\n  fx:\n    verbose: true\n  log:\n    level: info\n    format: json\n"
	if err := os.WriteFile(yamlPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write yaml: %v", err)
	}

	observedLogger, observedLogs := logger.NewObserver(logger.InfoLevel)

	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: cfgDir}),
		core.ProvideRootConfig[testAppRootConfig](),
		core.Decorate(func(logger.Logger) logger.Logger { return observedLogger }),
	)
	if err := app.Err(); err != nil {
		t.Fatalf("core.New failed: %v", err)
	}

	foundFx := false
	for _, entry := range observedLogs.All() {
		if entry.LoggerName == "fx" {
			foundFx = true
			break
		}
	}
	if !foundFx {
		t.Fatal("expected fx logger entries when app.fx.verbose is true")
	}
}

func TestContextStartedTimingLogsWithoutPerHookDuplicates(t *testing.T) {
	cfgDir := t.TempDir()
	yamlPath := filepath.Join(cfgDir, "application.yaml")
	content := "app:\n  name: timing-demo\n  banner:\n    enabled: false\n  log:\n    level: info\n    format: json\n"
	if err := os.WriteFile(yamlPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write yaml: %v", err)
	}

	observedLogger, observedLogs := logger.NewObserver(logger.InfoLevel)

	started := false
	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: cfgDir}),
		core.ProvideRootConfig[testAppRootConfig](),
		core.Decorate(func(logger.Logger) logger.Logger { return observedLogger }),
		core.OnStart(func(context.Context) error {
			started = true
			return nil
		}),
	)
	if err := app.Err(); err != nil {
		t.Fatalf("core.New failed: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := app.Start(ctx); err != nil {
		t.Fatalf("app.Start failed: %v", err)
	}
	defer func() {
		_ = app.Stop(ctx)
	}()

	if !started {
		t.Fatal("expected core.OnStart hook to execute")
	}
	if hookLogs := observedLogs.FilterMessage("onStart hook completed").All(); len(hookLogs) != 0 {
		t.Fatalf("expected no 'onStart hook completed' logs, got %d", len(hookLogs))
	}

	startedLogs := observedLogs.FilterMessage("context started").All()
	if len(startedLogs) != 1 {
		t.Fatalf("expected 1 'context started' log, got %d", len(startedLogs))
	}
	if startedLogs[0].LoggerName != "runtime" {
		t.Errorf("expected logger name 'runtime', got %q", startedLogs[0].LoggerName)
	}
	startedCtx := startedLogs[0].ContextMap()
	if startedCtx["mice_version"] != version.Version {
		t.Errorf("context started mice_version = %v, want %q", startedCtx["mice_version"], version.Version)
	}
	if _, ok := startedCtx["context_time"]; !ok {
		t.Error("expected 'context_time' field in context started log")
	}
	if _, ok := startedCtx["total_time"]; !ok {
		t.Error("expected 'total_time' field in context started log")
	}
}
