package streams

import (
	"context"
	"time"
)

type StreamRecord struct {
	Topic     string
	Partition int
	Offset    int64
	Key       []byte
	Value     []byte
	Headers   map[string]string
	Timestamp time.Time
}

type StreamPublisher interface {
	Publish(ctx context.Context, record StreamRecord) error
}

type StreamConsumer interface {
	Topic() string
	Consume(ctx context.Context, record StreamRecord) error
}

type NamedStreamConsumer interface {
	StreamConsumer
	ConsumerName() string
}
