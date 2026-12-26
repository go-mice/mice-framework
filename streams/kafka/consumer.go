package streamskafka

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"time"

	"github.com/segmentio/kafka-go"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/module/lifecycle"
	"github.com/go-mice/mice-framework/core/module/logger"
	streamcontracts "github.com/go-mice/mice-framework/core/module/streams"
)

type Engine struct {
	cfg       *Config
	consumers []streamcontracts.StreamConsumer
	logger    logger.Logger

	mu      sync.Mutex
	cancel  context.CancelFunc
	readers []*kafka.Reader
	wg      sync.WaitGroup
}

func NewEngine(lc lifecycle.Lifecycle, cfg *Config, log logger.Logger, consumers core.StreamConsumers) *Engine {
	registryLog := log.Named("auto-registry").WithoutCaller()
	streamLog := log.Named("stream-engine").WithoutCaller()

	active := make([]streamcontracts.StreamConsumer, 0, len(consumers))
	for _, consumer := range consumers {
		if consumer == nil {
			continue
		}
		active = append(active, consumer)
		registryLog.Info(context.Background(), "stream consumer registered",
			logger.String("engine", "kafka"),
			logger.String("consumer", resolveConsumerName(consumer)),
			logger.String("topic", consumer.Topic()),
			logger.String("group_id", cfg.GroupID),
		)
	}

	eng := &Engine{
		cfg:       cfg,
		consumers: active,
		logger:    streamLog,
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

func (e *Engine) start(ctx context.Context) error {
	if len(e.consumers) == 0 {
		return nil
	}

	runCtx, cancel := context.WithCancel(context.Background())

	e.mu.Lock()
	e.cancel = cancel
	e.readers = make([]*kafka.Reader, 0, len(e.consumers))
	for _, consumer := range e.consumers {
		reader := kafka.NewReader(kafka.ReaderConfig{
			Brokers: e.cfg.Brokers,
			GroupID: e.cfg.GroupID,
			Topic:   consumer.Topic(),
			Dialer: &kafka.Dialer{
				Timeout:  e.cfg.DialTimeout,
				ClientID: e.cfg.ClientID,
			},
			MinBytes: 1,
			MaxBytes: 10e6,
		})
		e.readers = append(e.readers, reader)

		e.wg.Add(1)
		go e.consumeLoop(runCtx, reader, consumer)
	}
	e.mu.Unlock()

	e.logger.Info(ctx, "kafka stream engine started",
		logger.Strings("brokers", e.cfg.Brokers),
		logger.String("group_id", e.cfg.GroupID),
		logger.Int("consumers", len(e.consumers)),
	)
	return nil
}

func (e *Engine) consumeLoop(ctx context.Context, reader *kafka.Reader, consumer streamcontracts.StreamConsumer) {
	defer e.wg.Done()
	name := resolveConsumerName(consumer)

	for {
		msg, err := reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, context.Canceled) {
				return
			}
			e.logger.Warn(ctx, "kafka fetch failed",
				logger.String("consumer", name),
				logger.String("topic", consumer.Topic()),
				logger.Error(err),
			)
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
				continue
			}
		}

		headers := make(map[string]string, len(msg.Headers))
		for _, h := range msg.Headers {
			headers[h.Key] = string(h.Value)
		}

		rec := streamcontracts.StreamRecord{
			Topic:     msg.Topic,
			Partition: msg.Partition,
			Offset:    msg.Offset,
			Key:       msg.Key,
			Value:     msg.Value,
			Headers:   headers,
			Timestamp: msg.Time,
		}

		if err := consumer.Consume(ctx, rec); err != nil {
			e.logger.Error(ctx, "stream record processing failed",
				logger.String("consumer", name),
				logger.String("topic", rec.Topic),
				logger.Int("partition", rec.Partition),
				logger.Int64("offset", rec.Offset),
				logger.Error(err),
			)
			continue
		}

		if e.cfg.GroupID != "" {
			if err := reader.CommitMessages(ctx, msg); err != nil && ctx.Err() == nil {
				e.logger.Error(ctx, "kafka commit failed",
					logger.String("consumer", name),
					logger.String("topic", rec.Topic),
					logger.Int64("offset", rec.Offset),
					logger.Error(err),
				)
			}
		}
	}
}

func (e *Engine) stop(ctx context.Context) error {
	e.mu.Lock()
	cancel := e.cancel
	readers := e.readers
	e.cancel = nil
	e.readers = nil
	e.mu.Unlock()

	if cancel == nil && len(readers) == 0 {
		return nil
	}

	done := core.BeginShutdown(e.logger, "streams-kafka/stream-engine",
		logger.Int("consumers", len(readers)),
		logger.Duration("timeout", e.cfg.ShutdownTimeout),
	)

	if cancel != nil {
		cancel()
	}

	var closeErr error
	for _, r := range readers {
		if err := r.Close(); err != nil && closeErr == nil {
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

func resolveConsumerName(consumer streamcontracts.StreamConsumer) string {
	if named, ok := consumer.(streamcontracts.NamedStreamConsumer); ok {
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
