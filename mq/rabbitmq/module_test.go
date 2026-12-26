package mqrabbitmq_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/config"
	"github.com/go-mice/mice-framework/core/module/health"
	"github.com/go-mice/mice-framework/core/module/logger"
	mqcontracts "github.com/go-mice/mice-framework/core/module/mq"
	mqrabbitmq "github.com/go-mice/mice-framework/mq/rabbitmq"
)

type testRootConfig struct {
	App config.AppConfig `mapstructure:"app"`
	MQ  struct {
		RabbitMQ mqrabbitmq.Config `mapstructure:"rabbitmq"`
	} `mapstructure:"mq"`
}

type stubAcknowledger struct {
	acked   bool
	nacked  bool
	requeue bool
}

func (a *stubAcknowledger) Ack(uint64, bool) error {
	a.acked = true
	return nil
}

func (a *stubAcknowledger) Nack(_ uint64, _ bool, requeue bool) error {
	a.nacked = true
	a.requeue = requeue
	return nil
}

func (a *stubAcknowledger) Reject(uint64, bool) error {
	return nil
}

type stubQueueConsumer struct {
	queue string
	err   error
	got   mqcontracts.QueueMessage
}

func (c *stubQueueConsumer) Queue() string { return c.queue }
func (c *stubQueueConsumer) Consume(_ context.Context, msg mqcontracts.QueueMessage) error {
	c.got = msg
	return c.err
}

func TestRabbitMQHandleDeliveryAckAndNack(t *testing.T) {
	obsLog, observed := logger.NewObserver(logger.InfoLevel)

	okAck := &stubAcknowledger{}
	okConsumer := &stubQueueConsumer{queue: "jobs"}
	mqrabbitmq.HandleDelivery(context.Background(), okConsumer, amqp.Delivery{
		MessageId:    "m-1",
		Body:         []byte("payload"),
		Headers:      amqp.Table{"x-origin": "api"},
		Acknowledger: okAck,
	}, false, obsLog)

	if !okAck.acked || okAck.nacked {
		t.Fatalf("expected ack on nil error, got ack=%v nack=%v", okAck.acked, okAck.nacked)
	}
	if okConsumer.got.ID != "m-1" || okConsumer.got.Headers["x-origin"] != "api" {
		t.Fatalf("unexpected decoded message: %+v", okConsumer.got)
	}

	failAck := &stubAcknowledger{}
	failConsumer := &stubQueueConsumer{queue: "jobs", err: errors.New("boom")}
	mqrabbitmq.HandleDelivery(context.Background(), failConsumer, amqp.Delivery{
		MessageId:    "m-2",
		Body:         []byte("bad"),
		Acknowledger: failAck,
	}, true, obsLog)

	if !failAck.nacked || !failAck.requeue || failAck.acked {
		t.Fatalf("expected nack(requeue=true), got ack=%v nack=%v requeue=%v", failAck.acked, failAck.nacked, failAck.requeue)
	}
	if observed.FilterMessage("queue message nacked").Len() != 1 {
		t.Fatalf("expected 1 nack log, got %d", observed.FilterMessage("queue message nacked").Len())
	}
}

func TestRabbitMQModuleWiringAndHealthCheck(t *testing.T) {
	cfgDir := t.TempDir()
	yaml := `
app:
  name: rabbit-test
  banner:
    enabled: false
  log:
    level: info
    format: json
mq:
  rabbitmq:
    url: amqp://guest:guest@127.0.0.1:15672/
    prefetch_count: 4
    requeue_on_error: true
    dial_timeout: 200ms
`
	if err := os.WriteFile(filepath.Join(cfgDir, "application.yaml"), []byte(yaml), 0o600); err != nil {
		t.Fatalf("write yaml: %v", err)
	}

	obsLog, observed := logger.NewObserver(logger.InfoLevel)

	var pub mqcontracts.QueuePublisher
	var checks core.HealthCheckers

	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: cfgDir}),
		core.ProvideRootConfig[testRootConfig](),
		core.Decorate(func(logger.Logger) logger.Logger { return obsLog }),
		mqrabbitmq.Module(),
		core.AsQueueConsumer(func() *stubQueueConsumer { return &stubQueueConsumer{queue: "invoices"} }),
		core.Populate(&pub, &checks),
	)
	if err := app.Err(); err != nil {
		t.Fatalf("core.New failed: %v", err)
	}
	if pub == nil {
		t.Fatal("expected QueuePublisher to be injected")
	}
	if observed.FilterMessage("queue consumer registered").Len() != 1 {
		t.Fatalf("expected 1 auto-registry log, got %d", observed.FilterMessage("queue consumer registered").Len())
	}

	var rabbitCheck health.HealthChecker
	for _, chk := range checks {
		if chk.Name() == "rabbitmq" {
			rabbitCheck = chk
		}
	}
	if rabbitCheck == nil {
		t.Fatal("expected rabbitmq HealthChecker to be registered")
	}
	if err := rabbitCheck.Check(context.Background()); err == nil {
		t.Fatal("expected healthcheck error before connection is started")
	}
}

func TestRabbitMQConfigRequiresURL(t *testing.T) {
	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: t.TempDir()}),
		core.ProvideRootConfig[testRootConfig](),
		mqrabbitmq.Module(),
	)
	if app.Err() == nil {
		t.Fatal("expected fail-fast validation error when mq.rabbitmq.url is missing")
	}
}
