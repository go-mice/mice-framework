package mq

import (
	"context"
	"time"
)

type QueueMessage struct {
	ID        string
	Queue     string
	Body      []byte
	Headers   map[string]string
	Timestamp time.Time
}

type QueuePublisher interface {
	Publish(ctx context.Context, msg QueueMessage) error
}

type QueueConsumer interface {
	Queue() string
	Consume(ctx context.Context, msg QueueMessage) error
}

type NamedQueueConsumer interface {
	QueueConsumer
	ConsumerName() string
}
