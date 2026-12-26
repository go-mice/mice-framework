package streamskafka_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/config"
	"github.com/go-mice/mice-framework/core/module/health"
	"github.com/go-mice/mice-framework/core/module/logger"
	streamcontracts "github.com/go-mice/mice-framework/core/module/streams"
	streamskafka "github.com/go-mice/mice-framework/streams/kafka"
)

type testRootConfig struct {
	App     config.AppConfig `mapstructure:"app"`
	Streams struct {
		Kafka streamskafka.Config `mapstructure:"kafka"`
	} `mapstructure:"streams"`
}

type ordersConsumer struct{}

func (c *ordersConsumer) Topic() string { return "orders.created" }
func (c *ordersConsumer) Consume(context.Context, streamcontracts.StreamRecord) error {
	return nil
}

func TestKafkaModuleWiringAutoRegistryHealthAndShutdown(t *testing.T) {
	cfgDir := t.TempDir()
	yaml := `
app:
  name: kafka-test
  banner:
    enabled: false
  log:
    level: info
    format: json
streams:
  kafka:
    brokers:
      - 127.0.0.1:19092
    group_id: orders-workers
    client_id: orders-svc
    dial_timeout: 200ms
    shutdown_timeout: 2s
`
	if err := os.WriteFile(filepath.Join(cfgDir, "application.yaml"), []byte(yaml), 0o600); err != nil {
		t.Fatalf("write yaml: %v", err)
	}

	obsLog, observed := logger.NewObserver(logger.InfoLevel)

	var pub streamcontracts.StreamPublisher
	var checks core.HealthCheckers

	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: cfgDir}),
		core.ProvideRootConfig[testRootConfig](),
		core.Decorate(func(logger.Logger) logger.Logger { return obsLog }),
		streamskafka.Module(),
		core.AsStreamConsumer(func() *ordersConsumer { return &ordersConsumer{} }),
		core.Populate(&pub, &checks),
	)
	if err := app.Err(); err != nil {
		t.Fatalf("core.New failed: %v", err)
	}
	if pub == nil {
		t.Fatal("expected StreamPublisher to be injected")
	}

	regLogs := observed.FilterMessage("stream consumer registered").All()
	if len(regLogs) != 1 {
		t.Fatalf("expected 1 auto-registry log, got %d", len(regLogs))
	}
	if regLogs[0].LoggerName != "auto-registry" {
		t.Errorf("expected logger 'auto-registry', got %q", regLogs[0].LoggerName)
	}
	if regLogs[0].ContextMap()["topic"] != "orders.created" {
		t.Errorf("expected topic 'orders.created', got %v", regLogs[0].ContextMap()["topic"])
	}

	var kafkaCheck health.HealthChecker
	for _, chk := range checks {
		if chk.Name() == "kafka" {
			kafkaCheck = chk
		}
	}
	if kafkaCheck == nil {
		t.Fatal("expected kafka HealthChecker to be registered")
	}

	checkCtx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	if err := kafkaCheck.Check(checkCtx); err == nil {
		t.Fatal("expected health check error for unreachable broker")
	}

	startCtx, startCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer startCancel()
	if err := app.Start(startCtx); err != nil {
		t.Fatalf("app.Start failed: %v", err)
	}

	stopCtx, stopCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer stopCancel()
	if err := app.Stop(stopCtx); err != nil {
		t.Fatalf("app.Stop failed: %v", err)
	}

	if observed.FilterMessage("shutting down").Len() < 2 {
		t.Fatalf("expected structured shutdown logs, got %d", observed.FilterMessage("shutting down").Len())
	}
}

func TestKafkaConfigRequiresBrokers(t *testing.T) {
	cfgDir := t.TempDir()
	yaml := `
app:
  name: kafka-invalid
  banner:
    enabled: false
  log:
    level: info
    format: json
`
	if err := os.WriteFile(filepath.Join(cfgDir, "application.yaml"), []byte(yaml), 0o600); err != nil {
		t.Fatalf("write yaml: %v", err)
	}

	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: cfgDir}),
		core.ProvideRootConfig[testRootConfig](),
		streamskafka.Module(),
	)
	if app.Err() == nil {
		t.Fatal("expected fail-fast config validation error when streams.kafka.brokers is missing")
	}
}
