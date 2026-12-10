package streamskafka

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"time"

	"github.com/segmentio/kafka-go"
	"go.uber.org/zap"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/module/lifecycle"
	streamcontracts "github.com/go-mice/mice-framework/core/module/streams"
)

type Engine struct {
	cfg       *Config
	consumers []streamcontracts.StreamConsumer
	logger    *zap.Logger

	mu      sync.Mutex
	cancel  context.CancelFunc
	readers []*kafka.Reader
	wg      sync.WaitGroup
}

func NewEngine(lc lifecycle.Lifecycle, cfg *Config, log *zap.Logger, consumers core.StreamConsumers) *Engine {
	registryLog := log.Named("auto-registry").WithOptions(zap.WithCaller(false))
	streamLog := log.Named("stream-engine").WithOptions(zap.WithCaller(false))

	active := make([]streamcontracts.StreamConsumer, 0, len(consumers))
	for _, consumer := range consumers {
		if consumer == nil {
			continue
		}
		active = append(active, consumer)
		registryLog.Info("stream consumer registered",
			zap.String("engine", "kafka"),
			zap.String("consumer", resolveConsumerName(consumer)),
			zap.String("topic", consumer.Topic()),
			zap.String("group_id", cfg.GroupID),
		)
	}

	eng := &Engine{
		cfg:       cfg,
		consumers: active,
		logger:    streamLog,
	}

	lc.Append(lifecycle.Hook{
		OnStart: func(context.Context) error {
			return eng.start()
		},
		OnStop: func(ctx context.Context) error {
			return eng.stop(ctx)
		},
	})

	return eng
}

func (e *Engine) start() error {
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

	e.logger.Info("kafka stream engine started",
		zap.Strings("brokers", e.cfg.Brokers),
		zap.String("group_id", e.cfg.GroupID),
		zap.Int("consumers", len(e.consumers)),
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
			e.logger.Warn("kafka fetch failed",
				zap.String("consumer", name),
				zap.String("topic", consumer.Topic()),
				zap.Error(err),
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
			e.logger.Error("stream record processing failed",
				zap.String("consumer", name),
				zap.String("topic", rec.Topic),
				zap.Int("partition", rec.Partition),
				zap.Int64("offset", rec.Offset),
				zap.Error(err),
			)
			continue
		}

		if e.cfg.GroupID != "" {
			if err := reader.CommitMessages(ctx, msg); err != nil && ctx.Err() == nil {
				e.logger.Error("kafka commit failed",
					zap.String("consumer", name),
					zap.String("topic", rec.Topic),
					zap.Int64("offset", rec.Offset),
					zap.Error(err),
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
		zap.Int("consumers", len(readers)),
		zap.Duration("timeout", e.cfg.ShutdownTimeout),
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
