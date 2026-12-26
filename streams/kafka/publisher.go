package streamskafka

import (
	"context"
	"errors"
	"time"

	"github.com/segmentio/kafka-go"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/module/lifecycle"
	"github.com/go-mice/mice-framework/core/module/logger"
	streamcontracts "github.com/go-mice/mice-framework/core/module/streams"
)

type Publisher struct {
	writer *kafka.Writer
}

func NewPublisher(lc lifecycle.Lifecycle, cfg *Config, log logger.Logger) *Publisher {
	writer := &kafka.Writer{
		Addr:                   kafka.TCP(cfg.Brokers...),
		Balancer:               &kafka.LeastBytes{},
		AllowAutoTopicCreation: true,
		BatchTimeout:           10 * time.Millisecond,
		Transport: &kafka.Transport{
			ClientID:    cfg.ClientID,
			DialTimeout: cfg.DialTimeout,
		},
	}

	streamLog := log.Named("stream-engine").WithoutCaller()
	core.RegisterShutdown(lc, streamLog, "streams-kafka/publisher", func(context.Context) error {
		return writer.Close()
	})

	return &Publisher{writer: writer}
}

func (p *Publisher) Publish(ctx context.Context, record streamcontracts.StreamRecord) error {
	if record.Topic == "" {
		return errors.New("streams/kafka: record topic is required")
	}

	headers := make([]kafka.Header, 0, len(record.Headers))
	for k, v := range record.Headers {
		headers = append(headers, kafka.Header{Key: k, Value: []byte(v)})
	}

	ts := record.Timestamp
	if ts.IsZero() {
		ts = time.Now().UTC()
	}

	return p.writer.WriteMessages(ctx, kafka.Message{
		Topic:   record.Topic,
		Key:     record.Key,
		Value:   record.Value,
		Headers: headers,
		Time:    ts,
	})
}

var _ streamcontracts.StreamPublisher = (*Publisher)(nil)
