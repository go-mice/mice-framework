package dbgorm_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/config"
	"github.com/go-mice/mice-framework/core/module/health"
	"github.com/go-mice/mice-framework/core/module/logger"
	dbgorm "github.com/go-mice/mice-framework/db/gorm"
)

type testRootConfig struct {
	App config.AppConfig `mapstructure:"app"`
	DB  struct {
		Gorm dbgorm.Config `mapstructure:"gorm"`
	} `mapstructure:"db"`
}

type sampleItem struct {
	ID   uint   `gorm:"primaryKey"`
	Name string `gorm:"not null"`
}

func TestGormModuleSQLiteQueryHealthAndShutdown(t *testing.T) {
	cfgDir := t.TempDir()
	yaml := `
app:
  name: gorm-test
  banner:
    enabled: false
  log:
    level: info
    format: json
db:
  gorm:
    driver: sqlite
    dsn: "file::memory:?cache=shared"
    log_level: silent
    max_open_conns: 4
    max_idle_conns: 2
`
	if err := os.WriteFile(filepath.Join(cfgDir, "application.yaml"), []byte(yaml), 0o600); err != nil {
		t.Fatalf("write yaml: %v", err)
	}

	obsLog, observed := logger.NewObserver(logger.InfoLevel)

	var db *gorm.DB
	var checks core.HealthCheckers

	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: cfgDir}),
		core.ProvideRootConfig[testRootConfig](),
		core.Decorate(func(logger.Logger) logger.Logger { return obsLog }),
		dbgorm.Module(),
		core.Populate(&db, &checks),
	)
	if err := app.Err(); err != nil {
		t.Fatalf("core.New failed: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := app.Start(ctx); err != nil {
		t.Fatalf("app.Start failed: %v", err)
	}

	if err := db.AutoMigrate(&sampleItem{}); err != nil {
		t.Fatalf("AutoMigrate failed: %v", err)
	}
	if err := db.Create(&sampleItem{Name: "widget"}).Error; err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	var found sampleItem
	if err := db.First(&found, "name = ?", "widget").Error; err != nil {
		t.Fatalf("First failed: %v", err)
	}
	if found.Name != "widget" {
		t.Fatalf("unexpected item: %+v", found)
	}

	var gormCheck health.HealthChecker
	for _, chk := range checks {
		if chk.Name() == "gorm-db" {
			gormCheck = chk
		}
	}
	if gormCheck == nil {
		t.Fatal("expected gorm-db healthcheck")
	}
	if err := gormCheck.Check(ctx); err != nil {
		t.Fatalf("gorm-db healthcheck failed: %v", err)
	}

	if err := app.Stop(ctx); err != nil {
		t.Fatalf("app.Stop failed: %v", err)
	}

	if err := gormCheck.Check(ctx); err == nil {
		t.Fatal("expected gorm-db ping error after shutdown closed underlying sql.DB")
	}

	poolLogs := observed.FilterMessage("gorm connection pool configured").All()
	if len(poolLogs) != 1 || poolLogs[0].LoggerName != "db-pool" {
		t.Fatalf("expected db-pool log, got %+v", poolLogs)
	}
}

func TestGormConfigValidatesDriverAndDSN(t *testing.T) {
	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: t.TempDir()}),
		core.ProvideRootConfig[testRootConfig](),
		dbgorm.Module(),
	)
	if app.Err() == nil {
		t.Fatal("expected fail-fast validation error when db.gorm.dsn is missing")
	}
}
