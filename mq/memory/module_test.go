package mqmemory_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/config"
	mqcontracts "github.com/go-mice/mice-framework/core/module/mq"
	mqmemory "github.com/go-mice/mice-framework/mq/memory"
)

type testQueueConsumer struct {
	queue string
	ch    chan mqcontracts.QueueMessage
	err   error
}

func (c *testQueueConsumer) Queue() string { return c.queue }
func (c *testQueueConsumer) Consume(_ context.Context, msg mqcontracts.QueueMessage) error {
	if c.ch != nil {
		c.ch <- msg
	}
	return c.err
}

func TestMemoryMQPublishConsumeErrorAndDrain(t *testing.T) {
	obsCore, observed := observer.New(zap.InfoLevel)
	obsLog := zap.New(obsCore)

	received := make(chan mqcontracts.QueueMessage, 1)
	failed := make(chan mqcontracts.QueueMessage, 1)

	var pub mqcontracts.QueuePublisher
	var checks core.HealthCheckers

	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: t.TempDir()}),
		core.Decorate(func(*zap.Logger) *zap.Logger { return obsLog }),
		mqmemory.Module(),
		core.AsQueueConsumer(func() *testQueueConsumer {
			return &testQueueConsumer{queue: "emails", ch: received}
		}),
		core.AsQueueConsumer(func() mqcontracts.QueueConsumer {
			return &testQueueConsumer{queue: "dlq-test", ch: failed, err: errors.New("smtp down")}
		}),
		core.Populate(&pub, &checks),
	)
	if err := app.Err(); err != nil {
		t.Fatalf("core.New failed: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := app.Start(ctx); err != nil {
		t.Fatalf("app.Start failed: %v", err)
	}

	if err := pub.Publish(ctx, mqcontracts.QueueMessage{
		Queue:   "emails",
		Body:    []byte("welcome"),
		Headers: map[string]string{"trace_id": "t-1"},
	}); err != nil {
		t.Fatalf("Publish emails failed: %v", err)
	}

	select {
	case msg := <-received:
		if msg.ID == "" || string(msg.Body) != "welcome" || msg.Headers["trace_id"] != "t-1" {
			t.Fatalf("unexpected message: %+v", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for email message")
	}

	if err := pub.Publish(ctx, mqcontracts.QueueMessage{
		Queue: "dlq-test",
		Body:  []byte("fail-me"),
	}); err != nil {
		t.Fatalf("Publish dlq-test failed: %v", err)
	}

	select {
	case <-failed:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for failing consumer")
	}

	for _, chk := range checks {
		if chk.Name() == "memory-mq" {
			if err := chk.Check(ctx); err != nil {
				t.Fatalf("memory-mq healthcheck failed: %v", err)
			}
		}
	}

	if err := app.Stop(ctx); err != nil {
		t.Fatalf("app.Stop failed: %v", err)
	}

	if observed.FilterMessage("queue consumer registered").Len() != 2 {
		t.Fatalf("expected 2 auto-registry logs, got %d", observed.FilterMessage("queue consumer registered").Len())
	}
	if observed.FilterMessage("queue message nacked").Len() != 1 {
		t.Fatalf("expected 1 nack log, got %d", observed.FilterMessage("queue message nacked").Len())
	}
}
