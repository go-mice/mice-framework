package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/config"
	"github.com/go-mice/mice-framework/core/module/lifecycle"
	"github.com/go-mice/mice-framework/core/module/logger"
	appconfig "github.com/go-mice/mice-framework/examples/core-only/internal/config"
	"github.com/go-mice/mice-framework/examples/core-only/internal/task"
)

type shutdownSpy struct{ called chan struct{} }

func (s *shutdownSpy) Shutdown() error {
	close(s.called)
	return nil
}

func TestTaskModuleLifecycle(t *testing.T) {
	dir := t.TempDir()
	data := "app:\n  name: task-test\n  banner:\n    enabled: false\ngreeting:\n  message: hello\n"
	if err := os.WriteFile(filepath.Join(dir, "application.yaml"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	observedLogger, logs := logger.NewObserver(logger.InfoLevel)
	spy := &shutdownSpy{called: make(chan struct{})}
	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: dir}),
		core.ProvideRootConfig[appconfig.Config](),
		core.Decorate(func(logger.Logger) logger.Logger { return observedLogger }),
		core.Decorate(func(lifecycle.Shutdowner) lifecycle.Shutdowner { return spy }),
		task.Module(),
	)
	if err := app.Err(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-spy.called:
	case <-ctx.Done():
		t.Fatal("task did not request shutdown")
	}
	if err := app.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	entries := logs.FilterMessage("startup task executed").All()
	if len(entries) != 1 || entries[0].ContextMap()["message"] != "hello" {
		t.Fatalf("unexpected task log: %+v", entries)
	}
	stopped := logs.FilterMessage("stopped").FilterField("component", "core-only/task")
	if stopped.Len() != 1 {
		t.Fatalf("task stop not logged: %+v", logs.All())
	}
}
