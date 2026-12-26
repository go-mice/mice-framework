package dbsql_test

import (
	"context"
	stdsql "database/sql"
	"database/sql/driver"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/config"
	"github.com/go-mice/mice-framework/core/module/health"
	"github.com/go-mice/mice-framework/core/module/logger"
	dbsql "github.com/go-mice/mice-framework/db/sql"
)

type testRootConfig struct {
	App config.AppConfig `mapstructure:"app"`
	DB  struct {
		SQL dbsql.Config `mapstructure:"sql"`
	} `mapstructure:"db"`
}

type stubDriver struct {
	mu      sync.Mutex
	pingErr error
}

func (d *stubDriver) Open(string) (driver.Conn, error) {
	return &stubConn{drv: d}, nil
}

type stubConn struct {
	drv *stubDriver
}

func (c *stubConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("not implemented") }
func (c *stubConn) Close() error                        { return nil }
func (c *stubConn) Begin() (driver.Tx, error)           { return nil, errors.New("not implemented") }
func (c *stubConn) Ping(context.Context) error {
	c.drv.mu.Lock()
	defer c.drv.mu.Unlock()
	return c.drv.pingErr
}

var (
	registerOnce sync.Once
	sharedStub   = &stubDriver{}
)

func ensureStubDriver() {
	registerOnce.Do(func() {
		stdsql.Register("stubsql", sharedStub)
	})
}

func TestSQLModulePoolHealthAndShutdown(t *testing.T) {
	ensureStubDriver()
	sharedStub.mu.Lock()
	sharedStub.pingErr = nil
	sharedStub.mu.Unlock()

	cfgDir := t.TempDir()
	yaml := `
app:
  name: sql-test
  banner:
    enabled: false
  log:
    level: info
    format: json
db:
  sql:
    driver: stubsql
    dsn: memory://test
    max_open_conns: 10
    max_idle_conns: 2
    conn_max_lifetime: 5m
    ping_on_start: true
`
	if err := os.WriteFile(filepath.Join(cfgDir, "application.yaml"), []byte(yaml), 0o600); err != nil {
		t.Fatalf("write yaml: %v", err)
	}

	obsLog, observed := logger.NewObserver(logger.InfoLevel)

	var db *stdsql.DB
	var checks core.HealthCheckers

	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: cfgDir}),
		core.ProvideRootConfig[testRootConfig](),
		core.Decorate(func(logger.Logger) logger.Logger { return obsLog }),
		dbsql.Module(),
		core.Populate(&db, &checks),
	)
	if err := app.Err(); err != nil {
		t.Fatalf("core.New failed: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := app.Start(ctx); err != nil {
		t.Fatalf("app.Start failed: %v", err)
	}

	var sqlCheck health.HealthChecker
	for _, chk := range checks {
		if chk.Name() == "sql-db" {
			sqlCheck = chk
		}
	}
	if sqlCheck == nil {
		t.Fatal("expected sql-db healthcheck")
	}
	if err := sqlCheck.Check(ctx); err != nil {
		t.Fatalf("expected healthy sql-db, got %v", err)
	}

	sharedStub.mu.Lock()
	sharedStub.pingErr = errors.New("db unavailable")
	sharedStub.mu.Unlock()
	if err := sqlCheck.Check(ctx); err == nil {
		t.Fatal("expected unhealthy sql-db after ping error")
	}

	if err := app.Stop(ctx); err != nil {
		t.Fatalf("app.Stop failed: %v", err)
	}

	if err := db.PingContext(ctx); err == nil {
		t.Fatal("expected sql.DB to be closed after OnStop")
	}

	poolLogs := observed.FilterMessage("sql connection pool configured").All()
	if len(poolLogs) != 1 || poolLogs[0].LoggerName != "db-pool" {
		t.Fatalf("expected db-pool startup log, got %+v", poolLogs)
	}
}

func TestSQLConfigRequiresDSN(t *testing.T) {
	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: t.TempDir()}),
		core.ProvideRootConfig[testRootConfig](),
		dbsql.Module(),
	)
	if app.Err() == nil {
		t.Fatal("expected fail-fast validation error when db.sql.dsn is missing")
	}
}
