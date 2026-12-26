package mqrabbitmq

import (
	"context"
	"errors"
	"fmt"
	"net"
	"reflect"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/module/lifecycle"
	"github.com/go-mice/mice-framework/core/module/logger"
	mqcontracts "github.com/go-mice/mice-framework/core/module/mq"
)

type Engine struct {
	cfg         *Config
	consumers   []mqcontracts.QueueConsumer
	logger      logger.Logger
	registryLog logger.Logger

	mu       sync.Mutex
	conn     *amqp.Connection
	pubCh    *amqp.Channel
	channels []*amqp.Channel
	cancel   context.CancelFunc
	wg       sync.WaitGroup
}

func NewEngine(lc lifecycle.Lifecycle, cfg *Config, log logger.Logger) *Engine {
	eng := &Engine{
		cfg:         cfg,
		logger:      log.Named("mq-engine").WithoutCaller(),
		registryLog: log.Named("auto-registry").WithoutCaller(),
	}

	lc.Append(lifecycle.Hook{
		OnStart: func(ctx context.Context) error {
			return eng.start(ctx)
		},
		OnStop: func(ctx context.Context) error {
			return eng.stop(ctx)
		},
	})

	return eng
}

func RegisterConsumers(e *Engine, consumers core.QueueConsumers) {
	e.mu.Lock()
	defer e.mu.Unlock()

	for _, consumer := range consumers {
		if consumer == nil || consumer.Queue() == "" {
			continue
		}
		e.consumers = append(e.consumers, consumer)
		e.registryLog.Info(context.Background(), "queue consumer registered",
			logger.String("engine", "rabbitmq"),
			logger.String("consumer", resolveConsumerName(consumer)),
			logger.String("queue", consumer.Queue()),
			logger.Int("prefetch", e.cfg.PrefetchCount),
		)
	}
}

func (e *Engine) start(ctx context.Context) error {
	conn, err := amqp.DialConfig(e.cfg.URL, amqp.Config{
		Dial: func(network, addr string) (net.Conn, error) {
			d := net.Dialer{Timeout: e.cfg.DialTimeout}
			return d.DialContext(ctx, network, addr)
		},
	})
	if err != nil {
		return fmt.Errorf("mq/rabbitmq: dial: %w", err)
	}

	pubCh, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("mq/rabbitmq: open publish channel: %w", err)
	}

	runCtx, cancel := context.WithCancel(context.Background())

	e.mu.Lock()
	e.conn = conn
	e.pubCh = pubCh
	e.cancel = cancel
	e.channels = make([]*amqp.Channel, 0, len(e.consumers))
	e.mu.Unlock()

	for _, consumer := range e.consumers {
		ch, err := conn.Channel()
		if err != nil {
			_ = e.stop(ctx)
			return fmt.Errorf("mq/rabbitmq: open consumer channel for %q: %w", consumer.Queue(), err)
		}
		if err := ch.Qos(e.cfg.PrefetchCount, 0, false); err != nil {
			_ = ch.Close()
			_ = e.stop(ctx)
			return fmt.Errorf("mq/rabbitmq: set qos for %q: %w", consumer.Queue(), err)
		}
		if _, err := ch.QueueDeclare(consumer.Queue(), true, false, false, false, nil); err != nil {
			_ = ch.Close()
			_ = e.stop(ctx)
			return fmt.Errorf("mq/rabbitmq: declare queue %q: %w", consumer.Queue(), err)
		}

		deliveries, err := ch.Consume(consumer.Queue(), "", false, false, false, false, nil)
		if err != nil {
			_ = ch.Close()
			_ = e.stop(ctx)
			return fmt.Errorf("mq/rabbitmq: consume queue %q: %w", consumer.Queue(), err)
		}

		e.mu.Lock()
		e.channels = append(e.channels, ch)
		e.mu.Unlock()

		e.wg.Add(1)
		go e.consumeLoop(runCtx, consumer, deliveries)
	}

	e.logger.Info(ctx, "rabbitmq mq engine started",
		logger.Int("consumers", len(e.consumers)),
		logger.Int("prefetch", e.cfg.PrefetchCount),
	)
	return nil
}

func (e *Engine) consumeLoop(ctx context.Context, consumer mqcontracts.QueueConsumer, deliveries <-chan amqp.Delivery) {
	defer e.wg.Done()
	for {
		select {
		case <-ctx.Done():
			return
		case d, ok := <-deliveries:
			if !ok {
				return
			}
			HandleDelivery(ctx, consumer, d, e.cfg.RequeueOnError, e.logger)
		}
	}
}

func HandleDelivery(ctx context.Context, consumer mqcontracts.QueueConsumer, d amqp.Delivery, requeueOnError bool, log logger.Logger) {
	headers := make(map[string]string, len(d.Headers))
	for k, v := range d.Headers {
		headers[k] = fmt.Sprint(v)
	}

	msg := mqcontracts.QueueMessage{
		ID:        d.MessageId,
		Queue:     consumer.Queue(),
		Body:      d.Body,
		Headers:   headers,
		Timestamp: d.Timestamp,
	}

	if err := consumer.Consume(ctx, msg); err != nil {
		if log != nil {
			log.Error(ctx, "queue message nacked",
				logger.String("engine", "rabbitmq"),
				logger.String("consumer", resolveConsumerName(consumer)),
				logger.String("queue", msg.Queue),
				logger.String("message_id", msg.ID),
				logger.Bool("requeue", requeueOnError),
				logger.Error(err),
			)
		}
		_ = d.Nack(false, requeueOnError)
		return
	}

	_ = d.Ack(false)
}

func (e *Engine) Publish(ctx context.Context, msg mqcontracts.QueueMessage) error {
	if msg.Queue == "" {
		return errors.New("mq/rabbitmq: message queue is required")
	}

	e.mu.Lock()
	ch := e.pubCh
	e.mu.Unlock()

	if ch == nil {
		return errors.New("mq/rabbitmq: engine is not connected")
	}

	headers := amqp.Table{}
	for k, v := range msg.Headers {
		headers[k] = v
	}

	ts := msg.Timestamp
	if ts.IsZero() {
		ts = time.Now().UTC()
	}

	return ch.PublishWithContext(ctx, e.cfg.Exchange, msg.Queue, false, false, amqp.Publishing{
		MessageId:    msg.ID,
		Timestamp:    ts,
		Headers:      headers,
		Body:         msg.Body,
		DeliveryMode: amqp.Persistent,
	})
}

func (e *Engine) isConnected() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.conn != nil && !e.conn.IsClosed()
}

func (e *Engine) stop(ctx context.Context) error {
	e.mu.Lock()
	cancel := e.cancel
	channels := e.channels
	pubCh := e.pubCh
	conn := e.conn
	e.cancel = nil
	e.channels = nil
	e.pubCh = nil
	e.conn = nil
	e.mu.Unlock()

	if cancel == nil && conn == nil {
		return nil
	}

	done := core.BeginShutdown(e.logger, "mq-rabbitmq/mq-engine",
		logger.Int("consumers", len(channels)),
		logger.Duration("timeout", e.cfg.ShutdownTimeout),
	)

	if cancel != nil {
		cancel()
	}

	var closeErr error
	for _, ch := range channels {
		if err := ch.Close(); err != nil && closeErr == nil {
			closeErr = err
		}
	}
	if pubCh != nil {
		if err := pubCh.Close(); err != nil && closeErr == nil {
			closeErr = err
		}
	}
	if conn != nil && !conn.IsClosed() {
		if err := conn.Close(); err != nil && closeErr == nil {
			closeErr = err
		}
	}

	waitDone := make(chan struct{})
	go func() {
		e.wg.Wait()
		close(waitDone)
	}()

	stopCtx, stopCancel := context.WithTimeout(ctx, e.cfg.ShutdownTimeout)
	defer stopCancel()

	select {
	case <-waitDone:
		done(closeErr)
		return closeErr
	case <-stopCtx.Done():
		done(stopCtx.Err())
		return stopCtx.Err()
	}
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

var _ mqcontracts.QueuePublisher = (*Engine)(nil)
