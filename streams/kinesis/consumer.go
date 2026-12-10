package streamskinesis

import (
	"context"
	"reflect"
	"strconv"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/kinesis"
	"github.com/aws/aws-sdk-go-v2/service/kinesis/types"
	"go.uber.org/zap"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/module/lifecycle"
	streamcontracts "github.com/go-mice/mice-framework/core/module/streams"
)

type Engine struct {
	cfg       *Config
	client    API
	consumers []streamcontracts.StreamConsumer
	logger    *zap.Logger

	mu     sync.Mutex
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func NewEngine(lc lifecycle.Lifecycle, cfg *Config, client API, log *zap.Logger, consumers core.StreamConsumers) *Engine {
	registryLog := log.Named("auto-registry").WithOptions(zap.WithCaller(false))
	streamLog := log.Named("stream-engine").WithOptions(zap.WithCaller(false))

	active := make([]streamcontracts.StreamConsumer, 0, len(consumers))
	for _, consumer := range consumers {
		if consumer == nil {
			continue
		}
		active = append(active, consumer)
		streamName := consumer.Topic()
		if streamName == "" {
			streamName = cfg.StreamName
		}
		registryLog.Info("stream consumer registered",
			zap.String("engine", "kinesis"),
			zap.String("consumer", resolveConsumerName(consumer)),
			zap.String("stream", streamName),
			zap.String("region", cfg.Region),
		)
	}

	eng := &Engine{
		cfg:       cfg,
		client:    client,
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
	for _, consumer := range e.consumers {
		e.wg.Add(1)
		go e.pollConsumer(runCtx, consumer)
	}
	e.mu.Unlock()

	e.logger.Info("kinesis stream engine started",
		zap.String("region", e.cfg.Region),
		zap.String("stream", e.cfg.StreamName),
		zap.Int("consumers", len(e.consumers)),
	)
	return nil
}

func (e *Engine) pollConsumer(ctx context.Context, consumer streamcontracts.StreamConsumer) {
	defer e.wg.Done()

	streamName := consumer.Topic()
	if streamName == "" {
		streamName = e.cfg.StreamName
	}
	name := resolveConsumerName(consumer)
	iterators := make(map[string]string)

	ticker := time.NewTicker(e.cfg.PollInterval)
	defer ticker.Stop()

	for {
		e.pollOnce(ctx, streamName, name, consumer, iterators)

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (e *Engine) pollOnce(
	ctx context.Context,
	streamName string,
	consumerName string,
	consumer streamcontracts.StreamConsumer,
	iterators map[string]string,
) {
	if len(iterators) == 0 {
		shardsOut, err := e.client.ListShards(ctx, &kinesis.ListShardsInput{
			StreamName: aws.String(streamName),
		})
		if err != nil {
			if ctx.Err() == nil {
				e.logger.Warn("kinesis list shards failed",
					zap.String("consumer", consumerName),
					zap.String("stream", streamName),
					zap.Error(err),
				)
			}
			return
		}
		for _, shard := range shardsOut.Shards {
			shardID := aws.ToString(shard.ShardId)
			itOut, err := e.client.GetShardIterator(ctx, &kinesis.GetShardIteratorInput{
				StreamName:        aws.String(streamName),
				ShardId:           aws.String(shardID),
				ShardIteratorType: types.ShardIteratorTypeLatest,
			})
			if err != nil {
				continue
			}
			if it := aws.ToString(itOut.ShardIterator); it != "" {
				iterators[shardID] = it
			}
		}
	}

	for shardID, iter := range iterators {
		if ctx.Err() != nil {
			return
		}
		out, err := e.client.GetRecords(ctx, &kinesis.GetRecordsInput{
			ShardIterator: aws.String(iter),
		})
		if err != nil {
			if ctx.Err() == nil {
				e.logger.Warn("kinesis get records failed",
					zap.String("consumer", consumerName),
					zap.String("shard_id", shardID),
					zap.Error(err),
				)
			}
			continue
		}

		for _, r := range out.Records {
			offset, _ := strconv.ParseInt(aws.ToString(r.SequenceNumber), 10, 64)
			rec := streamcontracts.StreamRecord{
				Topic:     streamName,
				Offset:    offset,
				Key:       []byte(aws.ToString(r.PartitionKey)),
				Value:     r.Data,
				Headers:   map[string]string{"shard_id": shardID},
				Timestamp: aws.ToTime(r.ApproximateArrivalTimestamp),
			}
			if err := consumer.Consume(ctx, rec); err != nil {
				e.logger.Error("kinesis record processing failed",
					zap.String("consumer", consumerName),
					zap.String("stream", streamName),
					zap.String("shard_id", shardID),
					zap.Error(err),
				)
			}
		}

		if next := aws.ToString(out.NextShardIterator); next != "" {
			iterators[shardID] = next
		} else {
			delete(iterators, shardID)
		}
	}
}

func (e *Engine) stop(ctx context.Context) error {
	e.mu.Lock()
	cancel := e.cancel
	e.cancel = nil
	e.mu.Unlock()

	if cancel == nil {
		return nil
	}

	done := core.BeginShutdown(e.logger, "streams-kinesis/stream-engine",
		zap.String("stream", e.cfg.StreamName),
		zap.Duration("timeout", e.cfg.ShutdownTimeout),
	)

	cancel()

	waitDone := make(chan struct{})
	go func() {
		e.wg.Wait()
		close(waitDone)
	}()

	stopCtx, stopCancel := context.WithTimeout(ctx, e.cfg.ShutdownTimeout)
	defer stopCancel()

	select {
	case <-waitDone:
		done(nil)
		return nil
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
