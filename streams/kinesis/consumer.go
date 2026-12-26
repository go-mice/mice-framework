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

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/module/lifecycle"
	"github.com/go-mice/mice-framework/core/module/logger"
	streamcontracts "github.com/go-mice/mice-framework/core/module/streams"
)

type Engine struct {
	cfg       *Config
	client    API
	consumers []streamcontracts.StreamConsumer
	logger    logger.Logger

	mu     sync.Mutex
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func NewEngine(lc lifecycle.Lifecycle, cfg *Config, client API, log logger.Logger, consumers core.StreamConsumers) *Engine {
	registryLog := log.Named("auto-registry").WithoutCaller()
	streamLog := log.Named("stream-engine").WithoutCaller()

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
		registryLog.Info(context.Background(), "stream consumer registered",
			logger.String("engine", "kinesis"),
			logger.String("consumer", resolveConsumerName(consumer)),
			logger.String("stream", streamName),
			logger.String("region", cfg.Region),
		)
	}

	eng := &Engine{
		cfg:       cfg,
		client:    client,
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
	for _, consumer := range e.consumers {
		e.wg.Add(1)
		go e.pollConsumer(runCtx, consumer)
	}
	e.mu.Unlock()

	e.logger.Info(ctx, "kinesis stream engine started",
		logger.String("region", e.cfg.Region),
		logger.String("stream", e.cfg.StreamName),
		logger.Int("consumers", len(e.consumers)),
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
				e.logger.Warn(ctx, "kinesis list shards failed",
					logger.String("consumer", consumerName),
					logger.String("stream", streamName),
					logger.Error(err),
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
				e.logger.Warn(ctx, "kinesis get records failed",
					logger.String("consumer", consumerName),
					logger.String("shard_id", shardID),
					logger.Error(err),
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
				e.logger.Error(ctx, "kinesis record processing failed",
					logger.String("consumer", consumerName),
					logger.String("stream", streamName),
					logger.String("shard_id", shardID),
					logger.Error(err),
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
		logger.String("stream", e.cfg.StreamName),
		logger.Duration("timeout", e.cfg.ShutdownTimeout),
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
