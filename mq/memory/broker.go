package mqmemory

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/module/lifecycle"
	mqcontracts "github.com/go-mice/mice-framework/core/module/mq"
)

type queueChannel struct {
	consumer mqcontracts.QueueConsumer
	ch       chan mqcontracts.QueueMessage
}

type Broker struct {
	cfg         *Config
	logger      *zap.Logger
	registryLog *zap.Logger

	mu      sync.RWMutex
	queues  map[string]*queueChannel
	closed  bool
	started bool
	runCtx  context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

func NewBroker(lc lifecycle.Lifecycle, cfg *Config, log *zap.Logger) *Broker {
	b := &Broker{
		cfg:         cfg,
		logger:      log.Named("mq-engine").WithOptions(zap.WithCaller(false)),
		registryLog: log.Named("auto-registry").WithOptions(zap.WithCaller(false)),
		queues:      make(map[string]*queueChannel),
	}

	lc.Append(lifecycle.Hook{
		OnStart: func(context.Context) error {
			return b.start()
		},
		OnStop: func(ctx context.Context) error {
			return b.stop(ctx)
		},
	})

	return b
}

func RegisterConsumers(b *Broker, consumers core.QueueConsumers) {
	b.mu.Lock()
	defer b.mu.Unlock()

	for _, consumer := range consumers {
		if consumer == nil || consumer.Queue() == "" {
			continue
		}
		b.queues[consumer.Queue()] = &queueChannel{
			consumer: consumer,
			ch:       make(chan mqcontracts.QueueMessage, b.cfg.BufferSize),
		}
		b.registryLog.Info("queue consumer registered",
			zap.String("engine", "memory"),
			zap.String("consumer", resolveConsumerName(consumer)),
			zap.String("queue", consumer.Queue()),
			zap.Int("workers", b.cfg.Workers),
		)
	}
}

func (b *Broker) start() error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.started {
		return nil
	}

	b.runCtx, b.cancel = context.WithCancel(context.Background())
	b.started = true
	b.closed = false

	for _, qc := range b.queues {
		for range b.cfg.Workers {
			b.wg.Add(1)
			go b.workerLoop(b.runCtx, qc)
		}
	}

	b.logger.Info("memory mq engine started",
		zap.Int("queues", len(b.queues)),
		zap.Int("workers", b.cfg.Workers),
	)
	return nil
}

func (b *Broker) workerLoop(ctx context.Context, qc *queueChannel) {
	defer b.wg.Done()
	name := resolveConsumerName(qc.consumer)

	for msg := range qc.ch {
		if err := qc.consumer.Consume(ctx, msg); err != nil {
			b.logger.Error("queue message nacked",
				zap.String("engine", "memory"),
				zap.String("consumer", name),
				zap.String("queue", msg.Queue),
				zap.String("message_id", msg.ID),
				zap.Error(err),
			)
		}
	}
}

func (b *Broker) Publish(ctx context.Context, msg mqcontracts.QueueMessage) error {
	if msg.Queue == "" {
		return errors.New("mq/memory: message queue is required")
	}
	if msg.ID == "" {
		msg.ID = newMessageID()
	}
	if msg.Timestamp.IsZero() {
		msg.Timestamp = time.Now().UTC()
	}

	b.mu.RLock()
	defer b.mu.RUnlock()

	if b.closed {
		return errors.New("mq/memory: broker is closed")
	}

	qc, ok := b.queues[msg.Queue]
	if !ok {
		return fmt.Errorf("mq/memory: no consumer registered for queue %q", msg.Queue)
	}

	select {
	case qc.ch <- msg:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (b *Broker) Healthy() bool {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return !b.closed
}

func (b *Broker) stop(ctx context.Context) error {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil
	}
	b.closed = true
	cancel := b.cancel
	for _, qc := range b.queues {
		close(qc.ch)
	}
	b.mu.Unlock()

	done := core.BeginShutdown(b.logger, "mq-memory/mq-engine",
		zap.Int("queues", len(b.queues)),
		zap.Duration("timeout", b.cfg.ShutdownTimeout),
	)

	waitDone := make(chan struct{})
	go func() {
		b.wg.Wait()
		close(waitDone)
	}()

	stopCtx, stopCancel := context.WithTimeout(ctx, b.cfg.ShutdownTimeout)
	defer stopCancel()

	select {
	case <-waitDone:
		if cancel != nil {
			cancel()
		}
		done(nil)
		return nil
	case <-stopCtx.Done():
		if cancel != nil {
			cancel()
		}
		done(stopCtx.Err())
		return stopCtx.Err()
	}
}

func newMessageID() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("msg-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

func resolveConsumerName(consumer mqcontracts.QueueConsumer) string {
	if named, ok := consumer.(mqcontracts.NamedQueueConsumer); ok {
		if name := named.ConsumerName(); name != "" {
			return name
		}
	}
	t := reflect.TypeOf(consumer)
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil {
		return "unknown"
	}
	if t.Name() != "" {
		return t.Name()
	}
	return t.String()
}

var _ mqcontracts.QueuePublisher = (*Broker)(nil)
